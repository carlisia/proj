package board

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/project"
)

const (
	minColumnWidth = 24
	maxColumnWidth = 64
	maxTitleLines  = 3
	maxSaidLines   = 2
	maxAsksLines   = 4

	help = "hjkl select  HJKL move card  enter open  f fresh  n needs you  q quit"
)

// The colors are the terminal's own, so the board follows its theme.
var (
	dim     = lipgloss.NewStyle().Faint(true)
	heading = lipgloss.NewStyle().Bold(true)
	accent  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Cyan)
	failure = lipgloss.NewStyle().Foreground(lipgloss.Red)

	question = lipgloss.NewStyle().Foreground(lipgloss.Yellow)

	cardStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.BrightBlack).Padding(0, 1)
	pickedStyle = cardStyle.Border(lipgloss.ThickBorder()).BorderForeground(lipgloss.Cyan)

	namePattern = regexp.MustCompile(`^(P-\d+)[\s-]*(.*)$`)
)

// badges describes what Claude Code is doing in a project's open session.
var badges = map[string]struct {
	text  string
	color lipgloss.Style
}{
	"working": {"* working", lipgloss.NewStyle().Foreground(lipgloss.Yellow)},
	"blocked": {"! needs you", lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red)},
	"error":   {"x failed", lipgloss.NewStyle().Foreground(lipgloss.Red)},
	"done":    {"+ finished", lipgloss.NewStyle().Foreground(lipgloss.Green)},
	"idle":    {"o open", lipgloss.NewStyle().Foreground(lipgloss.Green)},
	"":        {"o open", lipgloss.NewStyle().Foreground(lipgloss.Green)},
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
	body := lipgloss.NewStyle().Height(m.bodyHeight()).MaxHeight(m.bodyHeight()).
		Render(lipgloss.JoinHorizontal(lipgloss.Top, views...))
	name := ""
	if p := m.selected(); p != nil {
		name = p.Name
	}
	return body + "\n" + m.clip(m.footer(name))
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
// others share the rest. A narrow terminal shows the ones around the selected column.
func (m model) lanes() []lane {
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
		if from > 0 && used+least(from-1) <= m.width {
			from--
			used += least(from)
			grown = true
		}
	}
	full := 0
	for c := from; c < to; c++ {
		if len(m.cards[c]) > 0 {
			full++
		}
	}
	lanes := make([]lane, 0, to-from)
	x := 0
	for c := from; c < to; c++ {
		width := least(c)
		if len(m.cards[c]) > 0 {
			width = min(width+(m.width-used)/full, maxColumnWidth)
		}
		width = min(width, m.width)
		lanes = append(lanes, lane{c, x, width})
		x += width
	}
	return lanes
}

func (m model) heading(c int) string {
	title := "UNSORTED"
	if columns[c] != "" {
		title = strings.ToUpper(columns[c])
	}
	style := heading
	if c == m.column {
		style = accent
	}
	return style.Render(title) + dim.Render(fmt.Sprintf(" %d", len(m.cards[c])))
}

func (m model) bodyHeight() int { return m.height - 2 }

// visible renders the cards of a lane, and returns the range of them to show.
func (m model) visible(l lane) (cards []string, from, to int) {
	for _, p := range m.cards[l.column] {
		cards = append(cards, m.renderCard(p, l.width-1, l.column == m.column && p.Dir == m.picked))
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

// at returns the column and the card at a point of the screen, or -1 for either.
func (m model) at(x, y int) (column, card int) {
	if !m.loaded || y >= m.bodyHeight() {
		return -1, -1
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
				return l.column, i
			}
		}
		return l.column, -1
	}
	return -1, -1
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

func (m model) renderCard(p project.Project, width int, picked bool) string {
	number, title := "", p.Name
	if parts := namePattern.FindStringSubmatch(p.Name); parts != nil {
		number, title = parts[1], parts[2]
	}
	inner := width - cardStyle.GetHorizontalFrameSize()

	// Every piece of text in the selected card carries the tint, because a piece without a
	// background of its own would leave a hole in the fill.
	tinted := func(style lipgloss.Style) lipgloss.Style {
		if picked && m.tint != nil {
			return style.Background(m.tint)
		}
		return style
	}
	card, base, faint := cardStyle, lipgloss.NewStyle(), dim
	if picked {
		card, base, faint = tinted(pickedStyle), tinted(heading), tinted(lipgloss.NewStyle())
	}

	head := faint.Render(number)
	if pane, open := m.panes[p.Session]; open && p.Session != "" {
		if badge, known := badges[pane.State]; known {
			head += faint.Render("  ") + tinted(badge.color).Render(badge.text)
		}
	}
	if p.Status != "" && columnOf(p.Status) == 0 {
		head += faint.Render("  " + p.Status)
	}

	lines := []string{ansi.Truncate(head, inner, "...")}
	for _, line := range wrap(title, inner, maxTitleLines) {
		lines = append(lines, base.Render(line))
	}
	if pane, open := m.panes[p.Session]; open && p.Session != "" {
		if pane.State == "blocked" && pane.Message != "" {
			for _, line := range wrap(pane.Message, inner, maxAsksLines) {
				lines = append(lines, tinted(question).Render(line))
			}
		} else if said := m.said[p.Session]; said != "" {
			for _, line := range wrap(said, inner, maxSaidLines) {
				lines = append(lines, faint.Render(line))
			}
		}
	}
	return card.Width(width).Render(strings.Join(lines, "\n"))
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

// tintOf mixes a little of the accent into the terminal's background color.
func tintOf(background color.Color) color.Color {
	const share = 0.2
	accent := [3]float64{0x4f, 0xb3, 0xd9}
	r, g, b, _ := background.RGBA()
	mix := func(from uint32, to float64) uint8 {
		return uint8(float64(from>>8)*(1-share) + to*share)
	}
	return color.RGBA{R: mix(r, accent[0]), G: mix(g, accent[1]), B: mix(b, accent[2]), A: 0xff}
}
