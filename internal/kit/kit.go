// Package kit draws Kit, the Catalyst cat, with half-block characters: two pixels per character cell, so pixels come out square.
package kit

import (
	"fmt"
	"strconv"
	"strings"
)

// Moods are the moods a command may ask for. Wag and blink are animation frames of idle.
const (
	Idle   = "idle"
	Doctor = "doctor"
	Scan   = "scan"
	Sweep  = "sweep"
	Happy  = "happy"
	Party  = "party"
	Alarm  = "alarm"
	Sleep  = "sleep"
	Wag    = "wag"
	Blink  = "blink"
)

func rgb(hex string) (int, int, int) {
	r, _ := strconv.ParseInt(hex[1:3], 16, 32)
	g, _ := strconv.ParseInt(hex[3:5], 16, 32)
	b, _ := strconv.ParseInt(hex[5:7], 16, 32)
	return int(r), int(g), int(b)
}

// to256 is the nearest of the 256 colours. The steps of their cube are not even: the first is 95, not 51, so scaling
// by five turned the navy eyes teal and the red wool pink.
func to256(r, g, b int) int {
	levels := [6]int{0, 95, 135, 175, 215, 255}
	best, at := 1<<30, 0
	try := func(code, x, y, z int) {
		dr, dg, db := r-x, g-y, b-z
		if d := 3*dr*dr + 6*dg*dg + db*db; d <= best { // roughly how much the eye minds each. Kit's blue is halfway between two, and the later is the bluer
			best, at = d, code
		}
	}
	for i, x := range levels {
		for j, y := range levels {
			for k, z := range levels {
				try(16+36*i+6*j+k, x, y, z)
			}
		}
	}
	for i := 0; i < 24; i++ {
		v := 8 + 10*i
		try(232+i, v, v, v)
	}
	return at
}

func code(c byte, truecolor, background bool) string {
	r, g, b := rgb(Palette[c])
	layer := 38
	if background {
		layer = 48
	}
	if truecolor {
		return fmt.Sprintf("\033[%d;2;%d;%d;%dm", layer, r, g, b)
	}
	return fmt.Sprintf("\033[%d;5;%dm", layer, to256(r, g, b))
}

// standing gives Kit legs a whole character tall. Half a character of body over nothing left a line under Kit in
// Terminal, where the lower half block stops just short of the cell's edge.
func standing(rows []string) []string {
	n := len(rows)
	if n < 2 || !strings.HasPrefix(rows[n-1], "..DD.....DD.") || !strings.HasPrefix(rows[n-2], ".KKKKKKKKKKK") {
		return rows
	}
	out := append([]string{}, rows...)
	out[n-2] = rows[n-1][:12] + rows[n-2][12:]
	return out
}

// Render returns the mood as terminal lines, with the hat on in winter. An unknown mood draws idle.
func Render(mood string, truecolor, winter bool) []string {
	rows := standing(Pixels(mood, winter))
	width := len(rows[0])
	if len(rows)%2 == 1 { // the empty row goes on top, so feet stay on the baseline of the text beside Kit
		rows = append([]string{strings.Repeat(".", width)}, rows...)
	}
	lines := make([]string, 0, len(rows)/2)
	for y := 0; y+1 < len(rows); y += 2 {
		var b strings.Builder
		for x := 0; x < width; x++ {
			t, u := rows[y][x], rows[y+1][x]
			// Backgrounds fill a cell to its edges, and characters may not: Terminal draws ▀ a few pixels low, which left
			// lines through Kit, and lightens characters on the bare background. So paint with backgrounds where that is
			// possible, and with ▄, which sits right, where it is not.
			switch {
			case t == '.' && u == '.':
				b.WriteByte(' ')
			case t == u:
				b.WriteString(code(t, truecolor, true) + " \033[0m")
			case u == '.': // swapped: the colour is the background, and ▄ is a bite out of it
				b.WriteString(code(t, truecolor, false) + "\033[7m▄\033[0m")
			case t == '.':
				b.WriteString(code(u, truecolor, false) + "▄\033[0m")
			default:
				b.WriteString(code(u, truecolor, false) + code(t, truecolor, true) + "▄\033[0m")
			}
		}
		lines = append(lines, b.String())
	}
	return lines
}

// Width is how many terminal columns the mood takes.
func Width(mood string) int {
	rows, ok := Sprites[mood]
	if !ok {
		rows = Sprites[Idle]
	}
	return len(rows[0])
}
