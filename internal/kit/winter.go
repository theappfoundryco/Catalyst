package kit

import (
	"strings"
	"time"
)

// hat is Kit's winter hat, as on the desktop: red ribbed wool, a cream fold and a round bobble that flops to one side,
// with both ears left out. It is written once and worn over every mood but the doctor's.
var hat = []string{
	"..........LLL.....",
	"..........LLL.....",
	"......HAHLLLLL....",
	"......HAHLLLTT....",
	"....HAHAHAH.......",
	"....HAHAHAH.......",
	"....LTLTLTL.......",
	"....LTLTLTL.......",
}

const hatAboveEars = 4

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
	out := make([]string, 0, len(rows)+hatAboveEars)
	for i := 0; i < hatAboveEars; i++ {
		out = append(out, strings.Repeat(".", len(rows[0])))
	}
	out = append(out, rows...)
	for y, line := range hat {
		row := []byte(out[y])
		for x := range line {
			if line[x] != '.' {
				row[x] = line[x]
			}
		}
		out[y] = string(row)
	}
	return out
}
