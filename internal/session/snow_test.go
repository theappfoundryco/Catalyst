package session

import (
	"bytes"
	"strings"
	"testing"

	"github.com/theappfoundryco/catalyst/internal/kit"
	"github.com/theappfoundryco/catalyst/internal/ui"
)

func isFlake(r rune) bool { return r > 0x2800 && r <= 0x28FF }

// everywhere is a flake in every cell, the hardest case.
func everywhere(cols, rows int) map[cell]string {
	all := map[cell]string{}
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			all[cell{x, y}] = snowColours[0] + "⠁\033[0m"
		}
	}
	return all
}

func TestSnowTakesOnlyEmptyCells(t *testing.T) {
	for _, size := range [][2]int{{60, 16}, {80, 24}, {200, 60}} {
		cols, rows := size[0], size[1]
		u := &ui.UI{Out: &bytes.Buffer{}, FixedW: cols, Color: true, Colors256: true, Mascot: true}
		p := &Picker{Items: []Item{{Name: "Space", Help: "名前 free", Info: true, Disabled: true}, {Name: "Kit", Help: "on the edge"}}}
		h := header("Your machine is fine.")
		h.Winter, h.Lines[3] = true, Dot+" Health 90"
		before := frame(u, p, func(bool) []string { return headerLines(u, h, kit.Idle, true, cols) }, nil, u.KeyBar("⏎", "open"), cols, rows)
		after := snowOn(before, everywhere(cols, rows-1), cols, rows-1)
		if len(after) != rows-1 {
			t.Fatalf("%v: %d lines", size, len(after))
		}
		fell := 0
		for y, line := range after {
			if ui.Visible(line) >= cols {
				t.Errorf("%v: line %d reaches the last column", size, y)
			}
			was := ""
			if y < len(before) {
				was = before[y]
			}
			fell += strings.Count(line, "⠁")
			// With the flakes taken out again, the line is what it was, colours and all.
			back := strings.TrimRight(strings.ReplaceAll(line, snowColours[0]+"⠁\033[0m", " "), " ")
			if back != strings.TrimRight(was, " ") {
				t.Errorf("%v: line %d changed\n%q\n%q", size, y, was, back)
			}
			if strings.Contains(was, "▌") && strings.Contains(strings.SplitN(line, "▌", 2)[1], "⠁ ") {
				t.Errorf("%v: snow in the chosen row", size)
			}
		}
		if fell == 0 {
			t.Errorf("%v: no snow at all", size)
		}
	}
	if got := snowLine("  one two", 0, everywhere(12, 1), 12); strings.ContainsFunc(got, isFlake) {
		t.Errorf("snow right beside a word: %q", got)
	}
}

func TestSnowFallsAndNeverRunsOut(t *testing.T) {
	const cols, rows = 80, 23
	first := flakes(0, cols, rows)
	for _, at := range []float64{0, 60, 3600, 86400} {
		now := flakes(at, cols, rows)
		if len(now) < cols*rows/cellsPerFlake*3/4 {
			t.Errorf("after %v seconds only %d flakes", at, len(now))
		}
		for c := range now {
			if c.x < 0 || c.x >= cols || c.y < 0 || c.y >= rows {
				t.Errorf("a flake outside the window: %v", c)
			}
		}
	}
	same := 0
	for c := range flakes(10, cols, rows) {
		if _, ok := first[c]; ok {
			same++
		}
	}
	if same > len(first)/2 {
		t.Error("the snow is standing still")
	}
	if len(flakes(5, 1000, 500)) > mostFlakes || len(flakes(5, 0, 0)) != 0 {
		t.Error("the size of the window")
	}
}

func TestTheBankIsAsWideAsTheRule(t *testing.T) {
	for _, w := range []int{10, 56, 66} {
		if got := ui.Visible(snowBank(w)); got != w+2 {
			t.Errorf("%d: %d", w, got)
		}
	}
}
