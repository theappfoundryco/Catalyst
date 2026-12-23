package session

import (
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/theappfoundryco/catalyst/internal/ui"
)

// Snow falls behind the Home tab in winter. It only ever takes cells that are empty, with room around them, so it never
// touches a word, Kit or the chosen row. A flake is one braille dot: a cell holds four of them from top to bottom, so it
// drifts instead of jumping a whole line at a time.

const (
	cellsPerFlake = 46 // how much window each flake has to itself
	mostFlakes    = 240
)

// The far flakes are darker and slower. The greys can be seen on a dark or a light window, and never as loud as text.
var snowColours = []string{"\033[38;5;242m", "\033[38;5;247m", "\033[38;5;253m"}

// brailleDots is one dot at each place in a cell, by row and then column.
var brailleDots = [4][2]rune{{'⠁', '⠈'}, {'⠂', '⠐'}, {'⠄', '⠠'}, {'⡀', '⢀'}}

type cell struct{ x, y int }

// chance is a number from 0 to 1 that looks random and is always the same for the same flake.
func chance(flake, turn, what int) float64 {
	h := uint64(flake+1)*0x9E3779B97F4A7C15 ^ uint64(turn+1)*0xC2B2AE3D27D4EB4F ^ uint64(what+1)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) / (1 << 53)
}

// flakes is where the snow is, that many seconds in. It depends on nothing else, so a window that changes size or a
// frame that comes late cannot upset it.
func flakes(seconds float64, cols, rows int) map[cell]string {
	n := min(cols*rows/cellsPerFlake, mostFlakes)
	high := float64(rows * 4)
	out := make(map[cell]string, n)
	for i := 0; i < n; i++ {
		depth := i % len(snowColours)
		speed := 2.2 + 1.3*float64(depth) + chance(i, 0, 0) // dots a second: a line takes about a second
		fallen := chance(i, 0, 1)*high + speed*seconds
		turn := int(fallen / high) // each time round it comes down somewhere else
		sway := 1.5 * math.Sin(seconds*(0.3+0.4*chance(i, 0, 2))+6.3*chance(i, 0, 3))
		x := int(math.Floor(chance(i, turn, 4)*float64(cols*2) + sway))
		y := int(math.Mod(fallen, high))
		if x < 0 || x >= cols*2 {
			continue
		}
		out[cell{x / 2, y / 4}] = snowColours[depth] + string(brailleDots[y%4][x%2]) + "\033[0m"
	}
	return out
}

var colourCode = regexp.MustCompile(`^\x1b\[[0-9;]*m`)

// snowOn puts the flakes into the empty cells of a screen, which it fills down to rows lines.
func snowOn(lines []string, fall map[cell]string, cols, rows int) []string {
	at := make([][]cell, rows) // the flakes of each line, so a line without any is left as it is
	for c := range fall {
		if c.y < rows {
			at[c.y] = append(at[c.y], c)
		}
	}
	out := make([]string, max(rows, len(lines)))
	copy(out, lines)
	for y := range at {
		if len(at[y]) > 0 {
			out[y] = snowLine(out[y], y, fall, cols)
		}
	}
	return out
}

// snowLine is one line of it. A space inside a colour, such as the band of the chosen row, belongs to that colour.
func snowLine(line string, y int, fall map[cell]string, cols int) string {
	type piece struct {
		text  string
		col   int
		empty bool
	}
	var pieces []piece
	taken := make([]bool, cols)
	col, coloured := 0, false
	for len(line) > 0 {
		if code := colourCode.FindString(line); code != "" {
			coloured = code != "\033[0m" && code != "\033[m"
			pieces = append(pieces, piece{text: code})
			line = line[len(code):]
			continue
		}
		r, size := utf8.DecodeRuneInString(line)
		w := ui.RuneWidth(r)
		if line[:size] == Dot {
			w = 1
		}
		empty := r == ' ' && !coloured
		for i := col; i < col+w && i < cols && !empty; i++ {
			taken[i] = true
		}
		pieces = append(pieces, piece{line[:size], col, empty})
		col += w
		line = line[size:]
	}
	for ; col < cols-1; col++ { // the last column stays free: writing there makes some terminals wrap
		pieces = append(pieces, piece{" ", col, true})
	}
	clear := func(x int) bool {
		for i := max(0, x-2); i <= x+2 && i < cols; i++ {
			if taken[i] {
				return false
			}
		}
		return true
	}
	var b strings.Builder
	for _, p := range pieces {
		if f, ok := fall[cell{p.col, y}]; ok && p.empty && clear(p.col) {
			b.WriteString(f)
			continue
		}
		b.WriteString(p.text)
	}
	return strings.TrimRight(b.String(), " ")
}

// snowBank is the snow that has settled on the key bar, in place of its thin rule.
func snowBank(width int) string {
	var b strings.Builder
	for x := 0; x < width; x++ {
		lump := math.Sin(float64(x)*0.21+0.6) + 0.7*math.Sin(float64(x)*0.083+4)
		switch {
		case x < 2 || x >= width-2 || lump < 0.55:
			b.WriteRune('▁')
		case lump < 1.25:
			b.WriteRune('▂')
		default:
			b.WriteRune('▃')
		}
	}
	return "  " + snowColours[len(snowColours)-1] + b.String() + "\033[0m"
}
