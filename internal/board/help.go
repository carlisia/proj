package board

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// helpWidth is how wide the listing of the keys is, where the board is not narrower.
	helpWidth = 80

	// The columns of the listing: the title of the group, and the keys. What the keys do has
	// the rest. Where the listing is narrower than minHelpColumns, each is on a line of its own.
	helpTitleWidth = 11
	helpPressWidth = 18
	minHelpColumns = 58

	helpFrame   = 2 // the lines and columns that the frame takes, on both sides together
	helpHeading = 1 // the line above the keys
)

// helpBox is the frame of the listing.
var helpBox = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)

// helpPress takes a key while the listing of the keys is up. The board under it takes none,
// but stopKey quits it as it always does.
func (m model) helpPress(key string) (model, tea.Cmd) {
	switch key = keyName(key); key {
	case stopKey:
		return m, tea.Quit
	case helpKey, quitKey, escKey:
		m.helping = false
	case downKey:
		m.scrollHelp(1)
	case upKey:
		m.scrollHelp(-1)
	}
	return m, nil
}

// scrollHelp moves the lines of the listing, as far as there are more.
func (m *model) scrollHelp(by int) {
	_, most := m.helpRoom()
	m.helpTop = min(max(0, min(m.helpTop, most)+by), most)
}

// helpRoom returns how many lines of the listing show at once, and how far it scrolls. The
// last line of the board stays free for the help line.
func (m model) helpRoom() (room, most int) {
	lines := len(m.helpLines())
	room = min(lines, max(1, m.height-1-helpFrame-helpHeading))
	return room, lines - room
}

// helpInner is how wide the text of the listing is.
func (m model) helpInner() int {
	return max(1, min(m.width, helpWidth)-helpFrame-helpBox.GetHorizontalPadding())
}

// helpLines are the lines of the listing under its heading: every key, with what it does in the
// view that is up. One that does nothing there has what it does in the other view, with the
// name of that view beside it. A line drawn between two groups shows that a title is of all
// the keys under it.
func (m model) helpLines() []string {
	width := m.helpInner()
	var lines []string
	for i, group := range explained {
		if i > 0 {
			lines = append(lines, dim.Render(strings.Repeat(floor, width)))
		}
		title := group.title
		for _, e := range group.lines {
			if e.floating && m.opts.Hide == nil {
				continue
			}
			does, mark := e.text(m.view), ""
			if does == "" {
				does, mark = e.text(m.other()), viewWords[m.other()]
			}
			left := []span{{fmt.Sprintf("%-*s", helpTitleWidth, title), bold}, {fmt.Sprintf("%-*s", helpPressWidth, e.press()), normal}}
			right := []span{{mark, dim}}
			indent := helpTitleWidth + helpPressWidth
			room := width - indent
			if mark != "" {
				room -= len(mark) + 1
			}
			if width < minHelpColumns {
				if title != "" {
					lines = append(lines, row(width, nil, []span{{title, bold}}, nil))
				}
				lines = append(lines, row(width, nil, []span{{e.press(), normal}}, nil))
				if mark != "" {
					does = mark + ": " + does
				}
				left, right, indent = []span{{"  ", normal}}, nil, 2
				room = max(1, width-indent)
			}
			for _, text := range wrap(does, room, len(does)) {
				lines = append(lines, row(width, nil, append(left, span{text, normal}), right))
				left, right = []span{{strings.Repeat(" ", indent), normal}}, nil
			}
			title = ""
		}
	}
	return lines
}

// viewWords has the name of each view in the listing.
var viewWords = map[view]string{sessionsView: "sessions", projectsView: "projects"}

// withHelp puts the listing of the keys over the board while it is up. The board shows around
// it, and keeps its last line, which has the keys of the listing.
func (m model) withHelp(board string) string {
	if !m.helping {
		return board
	}
	lines := m.helpLines()
	room, most := m.helpRoom()
	from := min(m.helpTop, most)
	left := []span{{"Keys of the " + viewWords[m.view], bold}}
	if m.view == sessionsView {
		left = append(left, span{"   marked projects: for that view alone", dim})
	}
	var right []span
	if most > 0 {
		right = []span{{fmt.Sprintf(" %d-%d of %d", from+1, from+room, len(lines)), dim}}
	}
	// The scroll bar is in the padding at the right.
	shown, scroll := []string{row(m.helpInner(), nil, left, right) + " "}, barOf(room, len(lines), room, from)
	for i, line := range lines[from : from+room] {
		mark := " "
		if scroll.has(i) {
			mark = m.muted().Render(barMark)
		}
		shown = append(shown, line+mark)
	}
	box := helpBox.PaddingRight(0).MaxWidth(m.width).MaxHeight(max(1, m.height-1)).Render(strings.Join(shown, "\n"))
	x, y := max(0, (m.width-lipgloss.Width(box))/2), max(0, (m.height-1-lipgloss.Height(box))/2)
	return lipgloss.NewCompositor(lipgloss.NewLayer(board), lipgloss.NewLayer(box).X(x).Y(y)).Render()
}
