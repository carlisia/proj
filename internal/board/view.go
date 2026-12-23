package board

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	minColumnWidth = 24
	maxColumnWidth = 64
	columnGap      = 2
	maxTitleLines  = 2
	maxAskLines    = 5
	maxSaidLines   = 3
	maxStepLines   = 6 // of a session at work

	help = "hjkl select  HJKL move card  enter open  f fresh  n needs you  tab filter  q quit"

	noSession = "no session"
)

// Text has the terminal's own colors, so it follows its theme.
var (
	normal  = lipgloss.NewStyle()
	dim     = lipgloss.NewStyle().Faint(true)
	bold    = lipgloss.NewStyle().Bold(true)
	accent  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Cyan)
	failure = lipgloss.NewStyle().Foreground(lipgloss.Red)

	namePattern = regexp.MustCompile(`^(P-\d+)[\s-]*(.*)$`)

	// labelPattern matches a pane label that a Rex configuration put a position before,
	// such as "A2 - ".
	labelPattern = regexp.MustCompile(`^([A-Z]+\d+) - (.+)$`)
)

// hue is a color for text, and its likeness to mix into the background.
type hue struct {
	text color.Color
	fill color.RGBA
}

var (
	gray   = hue{lipgloss.BrightBlack, color.RGBA{0x7a, 0x82, 0x90, 0xff}}
	blue   = hue{lipgloss.Blue, color.RGBA{0x5b, 0x9c, 0xf5, 0xff}}
	cyan   = hue{lipgloss.Cyan, color.RGBA{0x4f, 0xb3, 0xd9, 0xff}}
	yellow = hue{lipgloss.Yellow, color.RGBA{0xe5, 0xb5, 0x3b, 0xff}}
	purple = hue{lipgloss.Magenta, color.RGBA{0xb0, 0x8a, 0xe0, 0xff}}
	green  = hue{lipgloss.Green, color.RGBA{0x5f, 0xc0, 0x8b, 0xff}}
	red    = hue{lipgloss.Red, color.RGBA{0xe0, 0x5f, 0x65, 0xff}}

	// columnHues go with columns.
	columnHues = []hue{purple, gray, cyan, blue, yellow, green}
)

// badges describes what Claude Code is doing in a project's open session.
var badges = map[string]struct {
	text string
	hue  hue
}{
	"working": {"* working", cyan},
	"blocked": {"! needs you", yellow},
	"error":   {"x failed", red},
	"done":    {"+ finished", green},
	"idle":    {"o open", gray},
	"":        {"o open", gray},
}

func (m model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "Projects"
	return v
}

func (m model) render() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if !m.loaded {
		return m.clip(m.footer("loading..."))
	}

	var views []string
	for _, l := range m.lanes() {
		views = append(views, m.renderLane(l))
	}
	header := ""
	if m.headerHeight() > 0 {
		header = m.header() + "\n"
	}
	body := lipgloss.NewStyle().Height(m.bodyHeight()).MaxHeight(m.bodyHeight()).
		Render(lipgloss.JoinHorizontal(lipgloss.Top, views...))
	name := ""
	if p := m.selected(); p != nil {
		name = p.Name
	}
	return header + body + "\n" + m.clip(m.footer(name))
}

// footer is a line for the selection or the latest message, and a line of keys.
func (m model) footer(name string) string {
	line := name
	if m.message != "" {
		line = m.message
	}
	if m.failed {
		line = failure.Render(line)
	}
	return line + "\n" + dim.Render(help)
}

func (m model) clip(text string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], m.width, "...")
	}
	return strings.Join(lines, "\n")
}

// lane is a column as it is on screen.
type lane struct{ column, x, width int }

// lanes lays out the columns from left to right. Empty ones fold to their heading, and the
// others share the rest, with twice as much for those that have an open session. A narrow
// terminal shows the ones around the selected column.
func (m model) lanes() []lane {
	share := func(c int) int {
		if len(m.cards[c]) == 0 {
			return 0
		}
		for _, p := range m.cards[c] {
			if _, isOpen := m.pane(p); isOpen {
				return 2
			}
		}
		return 1
	}
	least := func(c int) int {
		if len(m.cards[c]) == 0 {
			return lipgloss.Width(m.heading(c)) + 2
		}
		return minColumnWidth
	}
	from, to := m.column, m.column+1
	used := least(m.column)
	for grown := true; grown; {
		grown = false
		if to < len(columns) && used+least(to) <= m.width {
			used += least(to)
			to++
			grown = true
		}
		if from > m.leftmost() && used+least(from-1) <= m.width {
			from--
			used += least(from)
			grown = true
		}
	}
	shares := 0
	for c := from; c < to; c++ {
		shares += share(c)
	}
	lanes := make([]lane, 0, to-from)
	x := 0
	for c := from; c < to; c++ {
		width := least(c)
		if share(c) > 0 {
			width = min(width+(m.width-used)*share(c)/shares, maxColumnWidth)
		}
		width = min(width, m.width)
		lanes = append(lanes, lane{c, x, width})
		x += width
	}
	return lanes
}

func (m model) heading(c int) string {
	title := strings.ToUpper(columns[c])
	switch c {
	case sessions:
		title = "SESSIONS"
	case unsorted:
		title = "UNSORTED"
	}
	style := bold.Foreground(columnHues[c].text)
	if len(m.cards[c]) == 0 {
		style = dim
	}
	if c == m.column {
		style = style.Underline(true)
	}
	return style.Render(title) + dim.Render(fmt.Sprintf(" %d", len(m.cards[c])))
}

func (m model) bodyHeight() int { return m.height - 2 - m.headerHeight() }

// visible renders the cards of a lane, and returns the range of them to show.
func (m model) visible(l lane) (cards []string, from, to int) {
	for _, p := range m.cards[l.column] {
		cards = append(cards, m.renderCard(p, l.width-columnGap, l.column == m.column && key(p) == m.picked))
	}
	picked := -1
	if l.column == m.column {
		picked = m.index()
	}
	// The heading, and a line above and below the cards for the counts of hidden ones.
	from, to = window(cards, m.first[l.column], picked, m.bodyHeight()-3)
	return cards, from, to
}

func (m model) renderLane(l lane) string {
	cards, from, to := m.visible(l)
	above, below := "", ""
	if from > 0 {
		above = dim.Render(fmt.Sprintf("  %d more above", from))
	}
	if to < len(cards) {
		below = dim.Render(fmt.Sprintf("  %d more below", len(cards)-to))
	}
	lines := append([]string{m.heading(l.column), above}, cards[from:to]...)
	return lipgloss.NewStyle().Width(l.width).Render(strings.Join(append(lines, below), "\n"))
}

// at returns the column and the card at a point of the screen, or -1 for either, and
// whether the point is on the card's button.
func (m model) at(x, y int) (column, card int, button bool) {
	y -= m.headerHeight()
	if !m.loaded || y < 0 || y >= m.bodyHeight() {
		return -1, -1, false
	}
	for _, l := range m.lanes() {
		if x < l.x || x >= l.x+l.width {
			continue
		}
		cards, from, to := m.visible(l)
		bottom := 2 // below the heading and the line under it
		for i := from; i < to && y >= bottom; i++ {
			bottom += lipgloss.Height(cards[i])
			if y < bottom {
				// The last line of a card is the gap to the next one.
				button = y == bottom-2 && x-l.x < cardEdge+lipgloss.Width(answerButton) &&
					m.passes(m.cards[l.column][i], blocked)
				return l.column, i, button
			}
		}
		return l.column, -1, false
	}
	return -1, -1, false
}

// settle keeps every column scrolled to where it is shown.
func (m *model) settle() {
	if !m.loaded || m.width == 0 {
		return
	}
	first := make([]int, len(columns))
	copy(first, m.first)
	for _, l := range m.lanes() {
		_, first[l.column], _ = m.visible(l)
	}
	m.first = first
}

// window returns the range of cards to show in a height. It starts at first, or as near to
// it as it takes to show the picked card, if any, and to leave no room unused below.
func window(cards []string, first, picked, height int) (from, to int) {
	if len(cards) == 0 {
		return 0, 0
	}
	from = min(first, len(cards)-1)
	if picked >= 0 {
		from = min(from, picked)
	}
	used := 0
	for to = from; to < len(cards); to++ {
		used += lipgloss.Height(cards[to])
		for used > height && from < picked && to <= picked {
			used -= lipgloss.Height(cards[from])
			from++
		}
		if used > height && to > from {
			return from, to
		}
	}
	for from > 0 && used+lipgloss.Height(cards[from-1]) <= height {
		from--
		used += lipgloss.Height(cards[from])
	}
	return from, to
}

// wrap breaks text into lines, and cuts it off after the most there may be.
func wrap(text string, width, most int) []string {
	lines := strings.Split(ansi.Wrap(text, width, ""), "\n")
	if len(lines) > most {
		lines = lines[:most]
		lines[most-1] = ansi.Truncate(lines[most-1]+"...", width, "...")
	}
	return lines
}
