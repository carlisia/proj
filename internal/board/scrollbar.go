package board

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// barMark is a row of a scroll bar: the part of its area that shows. The rest of the bar is empty.
// It is heavier than the rule, and than the stripe of a row that needs the user.
const barMark = "\u2503"

// bar is the scroll bar of an area of the board: which of its rows have the barMark, from one up to
// but not including the other. An area that shows all that it has gets none.
type bar struct{ from, to int }

// barOf returns the bar of an area of so many rows, over what has a number of lines in all, of which
// some show after the first ones. Its mark is as long as the share of them that shows, and a row at
// least. It is at an end of the area only where what shows is at that end.
func barOf(rows, all, shown, first int) bar {
	if shown >= all || rows <= 0 {
		return bar{}
	}
	size := max(1, rows*shown/all)
	from, last := (rows-size)*first/(all-shown), rows-size
	if last > 1 && first > 0 {
		from = max(1, from)
	}
	return bar{from, from + size}
}

// has reports whether a row of the area has the mark.
func (b bar) has(row int) bool { return row >= b.from && row < b.to }

// drawBar puts a bar over some lines of the board, of which its area starts at one, in a column. One
// past the last column of the board is left to the margin beside that: y is then the row of the
// board that has the first of the lines.
func (m model) drawBar(lines []string, b bar, start, column, y int) {
	switch {
	case b == bar{}:
	case column < m.width:
		for i := b.from; i < b.to; i++ {
			lines[start+i] = m.barred(lines[start+i], column, nil)
		}
	case m.drawn != nil:
		m.drawn.margin = bar{y + start + b.from, y + start + b.to}
	}
}

// barred puts the barMark in a column of a line, on a ground where the line has one there. The
// column is one that the line leaves empty.
func (m model) barred(line string, column int, ground color.Color) string {
	before := ansi.Truncate(line, column, "")
	before += strings.Repeat(" ", max(0, column-lipgloss.Width(before)))
	return before + over(ground)(m.muted()).Render(barMark) + ansi.TruncateLeft(line, column+1, "")
}
