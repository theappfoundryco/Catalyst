package session

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/theappfoundryco/catalyst/internal/kit"
	"github.com/theappfoundryco/catalyst/internal/ui"
)

func picker() *Picker {
	return &Picker{Items: []Item{
		{Name: "Doctor", Help: "find problems", Args: []string{"doctor"}},
		{Name: "Sweep", Help: "reclaim", Args: []string{"sweep"}},
		{Name: "More", Help: "the rest", Gap: true, Sub: []Item{{Name: "History", Args: []string{"log"}}}},
	}}
}

// Moving to a row and pressing Enter has to open that row. In 0.1.0 it did nothing unless something had been typed.
func TestEnterOpensWhatIsHighlightedWithNothingTyped(t *testing.T) {
	p := picker()
	if p.Key("down") != Keep {
		t.Fatal("moving is not a choice")
	}
	if p.Key("enter") != Open || p.Items[p.Cur].Args[0] != "sweep" {
		t.Fatal(p.Cur)
	}
}

func TestEnterOnTheFirstRowWithoutMoving(t *testing.T) {
	p := picker()
	if p.Key("enter") != Open || p.Items[p.Cur].Name != "Doctor" {
		t.Fatal(p.Cur)
	}
}

func TestArrowsGoRoundBothEnds(t *testing.T) {
	p := picker()
	p.Key("up")
	if p.Cur != 2 {
		t.Fatal(p.Cur)
	}
	p.Key("down")
	if p.Cur != 0 {
		t.Fatal(p.Cur)
	}
	p.Key("j")
	if p.Cur != 1 {
		t.Fatal(p.Cur)
	}
	p.Key("k")
	if p.Cur != 0 {
		t.Fatal(p.Cur)
	}
}

func TestLettersDoNothingBecauseThereIsNothingToType(t *testing.T) {
	p := picker()
	for _, k := range []string{"d", "o", "/", " ", "tab", "backspace", ""} {
		if p.Key(k) != Keep || p.Cur != 0 {
			t.Fatalf("%q", k)
		}
	}
}

func TestLeaving(t *testing.T) {
	p := picker()
	if p.Key("q") != Leave || p.Key("esc") != Back || p.Key("left") != Back || p.Key("ctrl-c") != Quit || p.Key("ctrl-d") != Quit {
		t.Fatal("keys")
	}
}

func header(long string) Header {
	return Header{Lines: []string{"Catalyst v1", long, "", "Health 90", long}}
}

func bigList(long string) []Item {
	var items []Item
	for i := 0; i < 14; i++ {
		items = append(items, Item{Name: "Item", Help: long, Gap: i%4 == 0})
	}
	return items
}

// A line wider than the window wraps, and a screen taller than it scrolls. Either one breaks every redraw after it.
func TestFrameFitsAtEverySize(t *testing.T) {
	long := strings.Repeat("words ", 40)
	for _, size := range [][2]int{{20, 6}, {30, 8}, {40, 10}, {60, 12}, {80, 24}, {100, 30}, {200, 60}, {80, 0}} {
		cols, rows := size[0], size[1]
		var b bytes.Buffer
		u := ui.Plain(&b, cols)
		u.Mascot = true
		p := &Picker{Items: bigList(long), Cur: 9}
		lines := frame(u, p, func(withKit bool) []string {
			return headerLines(u, header(long), kit.Idle, withKit && cols >= minForKit, cols)
		}, tabBar(u, []Tab{{Name: "Clean up"}, {Name: "Health"}, {Name: "Developer"}, {Name: "Catalyst"}}, 1, cols), u.KeyBar("↑↓", "move", "⏎", "open", "ctrl-c", "exit"), cols, rows)
		limit := rows - 1
		if rows == 0 {
			limit = 23
		}
		if len(lines) > limit {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if ui.Visible(l) > cols {
				t.Errorf("%v: %d columns: %q", size, ui.Visible(l), l)
			}
		}
		if !strings.Contains(strings.Join(lines, "\n"), "›") {
			t.Errorf("%v: the cursor's row scrolled out of view", size)
		}
	}
}

// The text beside Kit must not move when the mood changes, and no mood may be wider than the room it has.
func TestEveryMoodFitsTheSameSlot(t *testing.T) {
	u := ui.Plain(&bytes.Buffer{}, 100)
	for mood := range kit.Sprites {
		if w := kit.Width(mood); w > kitColumns {
			t.Fatalf("%s is %d wide, and the slot is %d", mood, w, kitColumns)
		}
		for _, winter := range []bool{false, true} {
			lines := headerLines(u, Header{Lines: []string{"name"}, Winter: winter}, mood, true, 100)
			want := kitRows
			if winter {
				want += 2
			}
			if len(lines) != want {
				t.Fatalf("%s: %d lines", mood, len(lines))
			}
			last := lines[want-1]
			if at := ui.Visible(last[:strings.Index(last, "name")]); at != 2+kitColumns+2 {
				t.Fatalf("%s: text starts at column %d", mood, at)
			}
		}
	}
}

func TestShortWindowDropsKitBeforeTheList(t *testing.T) {
	u := ui.Plain(&bytes.Buffer{}, 80)
	p := &Picker{Items: bigList("help")}
	kitUsed := false
	top := func(withKit bool) []string {
		kitUsed = withKit
		return headerLines(u, header("x"), kit.Idle, withKit, 80)
	}
	frame(u, p, top, nil, u.KeyBar("k", "keys"), 80, 16)
	if kitUsed {
		t.Fatal("kept Kit in a window too short for it")
	}
	frame(u, p, top, nil, u.KeyBar("k", "keys"), 80, 40)
	if !kitUsed {
		t.Fatal("dropped Kit with plenty of room")
	}
}

func TestDisabledRowsArePassedOver(t *testing.T) {
	p := &Picker{Items: []Item{{Name: "A"}, {Name: "Undo", Disabled: true}, {Name: "C"}}}
	p.Key("down")
	if p.Cur != 2 {
		t.Fatal(p.Cur)
	}
	p.Key("up")
	if p.Cur != 0 {
		t.Fatal(p.Cur)
	}
	p.Cur = 1
	if p.Key("enter") != Keep {
		t.Fatal("opened a disabled row")
	}
	p.Settle()
	if p.Cur != 2 {
		t.Fatal(p.Cur)
	}
	all := &Picker{Items: []Item{{Name: "A", Disabled: true}}}
	all.Key("down") // must not loop forever
	all.Settle()
}

func TestDetailSitsUnderItsRowAndFits(t *testing.T) {
	u := ui.Plain(&bytes.Buffer{}, 40)
	p := &Picker{Items: []Item{{Name: "Undo", Help: "reverse", Detail: strings.Repeat("moved things ", 10)}, {Name: "Disk"}}}
	rows, _ := p.rows(u, 40)
	if len(rows) != 3 || !strings.Contains(rows[1], "└") {
		t.Fatal(rows)
	}
	for _, r := range rows {
		if ui.Visible(r) > 40 {
			t.Fatalf("%d columns: %q", ui.Visible(r), r)
		}
	}
}

// A result taller than the window is scrolled from this copy, so it has to match what a person saw.
func TestScreenKeepsWhatWasShown(t *testing.T) {
	s := newScreen()
	s.Write([]byte("\n  ⠋ Checking\033[K\r  ⠙ Checking (1s)\033[K\r\033[K  ✓ Shell starts fast\n"))
	s.Write([]byte("  [ ] one\n  [ ] two\n\033[2A\r\033[J  Moved 2\n"))
	s.Write([]byte("  Do it? [y/N] "))
	s.Write([]byte("y\n"))
	s.Write([]byte("  \033[32m✓\033[0m Done \xe2"))
	s.Write([]byte("\x9c\x93\n\n\n"))
	got := strings.Join(s.Lines(), "|")
	want := "  ✓ Shell starts fast|  Moved 2|  Do it? [y/N] y|  \033[32m✓\033[0m Done ✓"
	if got != want {
		t.Fatalf("\ngot  %q\nwant %q", got, want)
	}
}

func TestCtrlCOnceWarnsTwiceLeaves(t *testing.T) {
	s := &runner{u: ui.Plain(&bytes.Buffer{}, 80)}
	if s.ctrlC() {
		t.Fatal("left on the first press")
	}
	if !strings.Contains(strings.Join(s.footer("⏎", "open"), ""), "again to exit") {
		t.Fatal("no warning after the first press")
	}
	if !s.ctrlC() {
		t.Fatal("stayed on the second press")
	}
	s.armed = s.armed.Add(-3 * twice)
	if s.ctrlC() {
		t.Fatal("a press long after the first counted as the second")
	}
}

func TestMarksFindTheirLinesAndNeverReachTheTerminal(t *testing.T) {
	s := newScreen()
	s.Write([]byte("\n\n  heading\n  \033[1;7770z✓ first\n  \033[2;7770z✓ second\n"))
	lines, marks := s.Page()
	if len(lines) != 3 || marks[1] != 1 || marks[2] != 2 {
		t.Fatalf("%q %v", lines, marks)
	}
	if strings.Contains(lines[1], "7770") {
		t.Fatalf("a mark was kept in the text: %q", lines[1])
	}
	var term strings.Builder
	tt := &tee{term: &term, copy: io.Discard}
	tt.Write([]byte("  \033[3;7770zrow\n"))
	if term.String() != "  row\n" {
		t.Fatalf("the terminal got %q", term.String())
	}
}

func TestRowsComeInTheOrderTheyArePrinted(t *testing.T) {
	p := &page{out: Outcome{Rows: []Row{{ID: 2}, {ID: 1}, {ID: 9}}}, marks: map[int]int{1: 4, 2: 7}}
	rs := p.rows()
	if len(rs) != 2 || rs[0].row.ID != 1 || rs[1].row.ID != 2 {
		t.Fatalf("%+v", rs) // row 9 was never printed, so it is not a row
	}
}

// The tab bar lights the current tab and underlines exactly it, and a narrow window shows only the current one.
func TestTabBar(t *testing.T) {
	u := ui.Plain(&bytes.Buffer{}, 80)
	tabs := []Tab{{Name: "Clean up"}, {Name: "Health"}, {Name: "Developer"}, {Name: "Catalyst"}}
	got := tabBar(u, tabs, 1, 80)
	if len(got) != 3 || !strings.Contains(got[0], "Health") {
		t.Fatalf("%q", got)
	}
	plain0, plain1 := got[0], got[1]
	at := strings.Index(plain0, "Health")
	if strings.Index(plain1, "─") != at || strings.Count(plain1, "─") != len("Health") {
		t.Fatalf("the line is not under the current tab:\n%s\n%s", plain0, plain1)
	}
	narrow := tabBar(u, tabs, 2, 30)
	if !strings.Contains(narrow[0], "Developer") || strings.Contains(narrow[0], "Health") {
		t.Fatalf("%q", narrow)
	}
	if tabBar(u, tabs[:1], 0, 80) != nil {
		t.Fatal("one tab needs no bar")
	}
}

// The wheel reaches the list as up and down, and every other mouse event is dropped, so a click never acts.
func TestWheelIsUpAndDown(t *testing.T) {
	got := ui.Keys([]byte("\x1b[<64;10;5M\x1b[<65;10;5M\x1b[<0;10;5M\x1b[<0;10;5m\x1b[Z"))
	if strings.Join(got, ",") != "up,down,shift-tab" {
		t.Fatal(got)
	}
}

// Home's summary lines are read, never chosen: the cursor passes over them, Enter on them does nothing, and a Home
// with only summary lines draws no cursor at all.
func TestSummaryLinesAreNeverChosen(t *testing.T) {
	u := ui.Plain(&bytes.Buffer{}, 80)
	info := []Item{{Name: "Space", Help: "142 GB free", Info: true, Disabled: true}, {Name: "Health", Help: "82", Info: true, Disabled: true}}
	p := &Picker{Items: info}
	p.Settle()
	if p.choosable() || p.Key("enter") != Keep {
		t.Fatal("a summary line could be chosen")
	}
	lines, _ := p.rows(u, 80)
	for _, l := range lines {
		if strings.Contains(l, "›") || strings.Contains(l, "▌") {
			t.Fatalf("a summary line drew a cursor: %q", l)
		}
	}
	p = &Picker{Items: append(info, Item{Name: "Kit", Help: "show it", Args: []string{"config"}, Gap: true})}
	p.Settle()
	if p.Cur != 2 || !p.choosable() {
		t.Fatalf("the cursor should start on the one row that can be chosen, at %d", p.Cur)
	}
	p.Key("down")
	if p.Cur != 2 {
		t.Fatal("the cursor moved onto a summary line")
	}
}

// A line beside Kit loses whole sentences when the window is narrow, never half a word.
func TestHeaderLinesDropWholeSentences(t *testing.T) {
	green, dim, off := "\x1b[32m", "\x1b[2m", "\x1b[0m"
	two := green + "Moved 12 folders, about 3.7 GB." + off + " " + dim + "Undo brings them back." + off
	for _, c := range []struct {
		in    string
		width int
		want  string
	}{
		{"All well. A few things to look at.", 40, "All well. A few things to look at."},
		{"All well. A few things to look at.", 33, "All well."},
		{two, 54, two},
		{two, 40, green + "Moved 12 folders, about 3.7 GB." + off},
		{"Catalyst 0.4.1, macOS 15.8.1", 20, "Catalyst 0.4.1, mac…"},
	} {
		if got := fitSentences(c.in, c.width); got != c.want {
			t.Errorf("%q in %d: %q, want %q", c.in, c.width, got, c.want)
		}
	}
}
