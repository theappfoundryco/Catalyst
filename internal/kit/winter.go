package kit

import (
	"strings"
	"time"
)

// hat is Kit's winter hat: red ribbed wool, a cream fold and a bobble that flops to one side, with both ears left out.
// It is written once and worn over every mood. The third row lines up with the tips of the ears.
var hat = []string{
	".....HAHLL.....",
	"....AHAHALT....",
	"....AHAHA......",
	"...LTLTLTL.....",
}

const hatAboveEars = 2

// Winter says whether Kit wears the hat on this day: from 15 November to the end of February.
func Winter(t time.Time) bool {
	m := t.Month()
	return m == time.November && t.Day() >= 15 || m == time.December || m <= time.February
}

// Pixels returns the mood's grid, with the hat on in winter. An unknown mood is idle. The doctor keeps the nurse's cap.
func Pixels(mood string, winter bool) []string {
	rows, ok := Sprites[mood]
	if !ok {
		rows = Sprites[Idle]
	}
	if !winter || mood == Doctor {
		return rows
	}
	ears := 0
	for ears < len(rows) && !strings.HasPrefix(rows[ears], "..K.......K") {
		ears++
	}
	if ears == len(rows) { // a new mood that holds its head another way goes without
		return rows
	}
	out := make([]string, 0, len(rows)+hatAboveEars)
	for i := ears; i < hatAboveEars; i++ {
		out = append(out, strings.Repeat(".", len(rows[0])))
	}
	top := ears + len(out) - hatAboveEars
	out = append(out, rows...)
	// The hat sits where the forehead was, so the eyes move up under it. That also puts each eye in one character cell,
	// which draws it whole.
	if brow := top + hatAboveEars + 2; brow+2 < len(out) {
		moved := []string{out[brow+1], out[brow+2], out[brow]}
		for i, from := range moved {
			row := []byte(out[brow+i])
			copy(row[1:12], from[1:12]) // the head alone: the tail and what Kit holds stay
			out[brow+i] = string(row)
		}
	}
	for y, line := range hat {
		row := []byte(out[top+y])
		for x := range line {
			if line[x] != '.' {
				row[x] = line[x]
			}
		}
		out[top+y] = string(row)
	}
	return out
}
