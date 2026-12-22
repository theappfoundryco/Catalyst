package kit

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestEveryMoodDraws(t *testing.T) {
	for _, m := range []string{Idle, Doctor, Scan, Sweep, Happy, Party, Alarm, Sleep, Wag, Blink} {
		rows := Sprites[m]
		if len(rows) == 0 {
			t.Fatalf("%s has no sprite", m)
		}
		for _, r := range rows {
			if len(r) != len(rows[0]) {
				t.Errorf("%s: uneven rows", m)
			}
			for _, c := range []byte(r) {
				if _, ok := Palette[c]; !ok && c != '.' {
					t.Errorf("%s: no colour for %q", m, c)
				}
			}
		}
		for _, truecolor := range []bool{true, false} {
			for _, winter := range []bool{false, true} {
				for _, l := range Render(m, truecolor, winter) {
					if n := len([]rune(ansi.ReplaceAllString(l, ""))); n != Width(m) {
						t.Errorf("%s: %d columns, want %d", m, n, Width(m))
					}
				}
			}
		}
	}
}

func TestAnUnknownMoodStillDraws(t *testing.T) {
	if len(Render("nope", false, true)) == 0 {
		t.Fatal("nothing drawn")
	}
}

func TestTheHatIsForWinter(t *testing.T) {
	for day, want := range map[string]bool{
		"2026-11-01": false, "2026-11-14": false, "2026-11-15": true, "2026-11-30": true, "2026-12-01": true, "2026-10-20": false, "2026-12-31": true, "2027-01-15": true, "2027-02-28": true, "2028-02-29": true, "2027-03-01": false, "2027-07-01": false,
	} {
		d, err := time.Parse("2006-01-02", day)
		if err != nil {
			t.Fatal(err)
		}
		if Winter(d) != want {
			t.Errorf("%s: winter is %v", day, !want)
		}
	}
}

// Every mood wears the same hat in the same place, keeps its eyes, nose, cheeks, paws and props, and leaves the plain
// sprite alone.
func TestTheHatFitsEveryMood(t *testing.T) {
	for mood, plain := range Sprites {
		before := strings.Join(plain, "\n")
		got := Pixels(mood, true)
		if strings.Join(Sprites[mood], "\n") != before {
			t.Fatalf("%s: the plain sprite changed", mood)
		}
		if strings.Join(Pixels(mood, false), "\n") != before {
			t.Errorf("%s: a hat outside winter", mood)
		}
		if mood == Doctor {
			if strings.Join(got, "\n") != before {
				t.Error("the doctor lost the nurse's cap")
			}
			continue
		}
		if len(got) != len(plain)+hatAboveEars {
			t.Fatalf("%s: %d rows", mood, len(got))
		}
		for y, row := range got {
			for x := range row {
				old, want := byte('.'), byte('.')
				if y >= hatAboveEars {
					old = plain[y-hatAboveEars][x]
				}
				if y < len(hat) && x < len(hat[y]) {
					want = hat[y][x]
				}
				if want == '.' {
					want = old
				} else if old != '.' && old != 'K' {
					t.Errorf("%s: the hat covers %q", mood, old)
				}
				if row[x] != want {
					t.Errorf("%s: %q at %d, %d, want %q", mood, row[x], x, y, want)
				}
			}
		}
	}
}

// The nearest of the 256 colours keeps Kit's own: navy eyes, not teal, red wool, not pink, and blue fur, not purple.
func TestTheNearestColours(t *testing.T) {
	for c, want := range map[byte]int{'E': 234, 'A': 203, 'K': 75, 'J': 33, 'D': 26, 'L': 223} {
		if got := to256(rgb(Palette[c])); got != want {
			t.Errorf("%q is %d, want %d", c, got, want)
		}
	}
}

// Terminal leaves a hairline at the foot of a half filled cell. It shows as a loose line when the lower half is empty, so
// Kit's own body never ends in half a cell, an eye fills whole ones, and the tail touches the body.
func TestKitLeavesNoLooseLines(t *testing.T) {
	for mood := range Sprites {
		for _, winter := range []bool{false, true} {
			got, want := Pixels(mood, winter), 12
			if winter && mood != Doctor {
				want = 16
			}
			if len(got) != want {
				t.Fatalf("%s: %d rows, want %d", mood, len(got), want)
			}
			for y := 0; y < len(got); y += 2 {
				for x := 1; x < 14; x++ {
					if got[y][x] != '.' && got[y+1][x] == '.' {
						t.Errorf("%s: %q over nothing at %d, %d", mood, got[y][x], x, y)
					}
					if whole := mood == Idle || mood == Wag || mood == Doctor || mood == Alarm; whole && (got[y][x] == 'E') != (got[y+1][x] == 'E') {
						t.Errorf("%s: an eye is split across cells", mood)
					}
				}
			}
			for x, c := range []byte(got[len(got)-1]) { // paws are whole cells of one colour, so nothing shows under them
				if (c == 'J') != (got[len(got)-2][x] == 'J') {
					t.Errorf("%s: a paw is half a cell", mood)
				}
			}
			if foot := got[len(got)-3]; mood != Scan && mood != Sweep && foot[12:14] != "KD" {
				t.Errorf("%s: the tail does not touch the body: %q", mood, foot)
			}
		}
	}
}
