package board

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// margin is how many columns stay empty at each side of the board, and how many rows above it and
// under it. The Rex app paints the padding around a pane in the background of the nearest cell, so
// a background at the edge of the terminal would run on to the border of the pane.
const margin = 1

// inMargins is the board as the terminal has it. The model knows nothing of the margins: its first
// cell is the first one that it draws in, and its size is what it can draw.
type inMargins struct {
	model
	above int // how many rows are empty above the board, and as many under it
}

func (b inMargins) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch at := msg.(type) {
	case tea.WindowSizeMsg:
		if at.Width > 2*margin {
			at.Width -= 2 * margin
		}
		// The rows are there once the board has its header without them, so they take no line from
		// a low terminal.
		b.above = 0
		if at.Height >= minHeight+2*margin {
			b.above = margin
		}
		at.Height -= 2 * b.above
		msg = at
	case tea.MouseClickMsg:
		at.X, at.Y = b.inside(at.X, at.Y)
		msg = at
	case tea.MouseMotionMsg:
		at.X, at.Y = b.inside(at.X, at.Y)
		msg = at
	case tea.MouseReleaseMsg:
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
	return max(0, min(x-margin, b.width-1)), max(0, min(y-b.above, b.height-1))
}

func (b inMargins) View() tea.View {
	v := b.model.View()
	left := strings.Repeat(" ", margin)
	v.Content = strings.Repeat("\n", b.above) + left + strings.ReplaceAll(v.Content, "\n", "\n"+left)
	return v
}
