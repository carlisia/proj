package board

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// margin is how many columns stay empty at each side of the board, and how many rows under it. The
// Rex app paints the padding around a pane in the background of the nearest cell, so a background
// at the edge of the terminal would run on to the border of the pane. The first row needs no margin:
// all that the header has there is ink, with the upper half of a pill.
const margin = 1

// inMargins is the board as the terminal has it. The model knows nothing of the margins: its first
// cell is the first one that it draws in, and its size is what it can draw.
type inMargins struct {
	model
	below int // how many rows are empty under the board

	pressed struct{ x, y int } // the cell of the terminal that the button was pressed on
}

func (b inMargins) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch at := msg.(type) {
	case tea.WindowSizeMsg:
		if at.Width > 2*margin {
			at.Width -= 2 * margin
		}
		// A terminal that is hardly high enough for the header has the board in all of its rows.
		b.below = 0
		if at.Height >= minHeight+2*margin {
			b.below = margin
		}
		at.Height -= b.below
		msg = at
	case tea.MouseClickMsg:
		b.pressed.x, b.pressed.y = at.X, at.Y
		at.X, at.Y = b.inside(at.X, at.Y)
		msg = at
	case tea.MouseMotionMsg:
		if at.X != b.pressed.x || at.Y != b.pressed.y {
			b.strayed()
		}
		at.X, at.Y = b.inside(at.X, at.Y)
		msg = at
	case tea.MouseReleaseMsg:
		if at.X != b.pressed.x || at.Y != b.pressed.y {
			b.strayed()
		}
		at.X, at.Y = b.inside(at.X, at.Y)
		msg = at
	case tea.MouseWheelMsg:
		at.X, at.Y = b.inside(at.X, at.Y)
		msg = at
	}
	next, cmd := b.model.Update(msg)
	b.model = next.(model)
	return b, cmd
}

// inside returns the cell of the board for one of the terminal. A margin counts as what is beside
// it.
func (b inMargins) inside(x, y int) (int, int) {
	return max(0, min(x-margin, b.width-1)), max(0, min(y, b.height-1))
}

func (b inMargins) View() tea.View {
	v := b.model.View()
	left := strings.Repeat(" ", margin)
	lines := strings.Split(v.Content, "\n")
	for i, line := range lines {
		// A scroll bar has no background, so it can be in the margin.
		if b.drawn != nil && b.drawn.margin.has(i) {
			line = b.barred(line, b.width, nil)
		}
		lines[i] = left + line
	}
	v.Content = strings.Join(lines, "\n")
	return v
}
