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

// Every mood wears the same hat in the same place, keeps its ears, face and props, and leaves the plain sprite alone.
func TestTheHatFitsEveryMood(t *testing.T) {
	covered := map[string]bool{} // what the hat may replace: empty space, and Kit's own blue between the ears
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
		if len(got) != 10 {
			t.Errorf("%s: %d rows, and the hat makes every mood 10", mood, len(got))
		}
		wool := 0
		for y, row := range got {
			for x := range row {
				old := byte('.')
				if i := y - (len(got) - len(plain)); i >= 0 {
					old = plain[i][x]
				}
				if row[x] != old {
					wool++
					covered[string(old)] = true
				}
			}
		}
		if want := len(strings.ReplaceAll(strings.Join(hat, ""), ".", "")); wool != want {
			t.Errorf("%s: %d pixels of hat, want %d", mood, wool, want)
		}
	}
	for c := range covered {
		if c != "." && c != "K" {
			t.Errorf("the hat covers %q", c)
		}
	}
}

// The nearest of the 256 colours keeps Kit's own: navy eyes, not teal, red wool, not pink, and blue fur, not purple.
func TestTheNearestColours(t *testing.T) {
	for c, want := range map[byte]int{'E': 234, 'A': 203, 'K': 75, 'D': 26, 'L': 223} {
		if got := to256(rgb(Palette[c])); got != want {
			t.Errorf("%q is %d, want %d", c, got, want)
		}
	}
}

// What the cells must keep: every pixel of the approved Kit in its place, whole eyes, and a tail that touches the body.
func TestCellsKeepKitWhole(t *testing.T) {
	for mood := range Sprites {
		for _, winter := range []bool{false, true} {
			plain := Pixels(mood, winter)
			before := strings.Join(plain, "\n")
			got := cells(plain)
			if strings.Join(plain, "\n") != before {
				t.Fatalf("%s: the sprite itself changed", mood)
			}
			if len(got)%2 != 0 || len(got) > 12 || !winter && len(got) > 10 {
				t.Errorf("%s: %d rows", mood, len(got))
			}
			up := len(got) - 1 - len(plain)
			for y, row := range plain {
				if got[y+up][:12] != row[:12] {
					t.Errorf("%s: Kit changed in row %d: %q, was %q", mood, y, got[y+up][:12], row[:12])
				}
			}
			for y := 0; y < len(got); y += 2 {
				for x := 0; x < 12; x++ {
					if (mood == Idle || mood == Wag || mood == Doctor) && (got[y][x] == 'E') != (got[y+1][x] == 'E') {
						t.Errorf("%s: an eye is split across cells", mood)
					}
				}
			}
			if strings.Contains(strings.Join(plain, ""), "D.D") || strings.HasPrefix(plain[len(plain)-1][11:], ".DD") {
				if body := got[len(got)-3]; body[11:13] != "KD" {
					t.Errorf("%s: the tail does not touch the body: %q", mood, body)
				}
			}
		}
	}
}
