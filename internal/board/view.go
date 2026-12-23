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
	maxTitleLines  = 3

	help = "h/l column  j/k card  H/L move card  enter open  f fresh  q quit"
)

// The colors are the terminal's own, so the board follows its theme.
var (
	dim     = lipgloss.NewStyle().Faint(true)
	heading = lipgloss.NewStyle().Bold(true)
	accent  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Cyan)
	failure = lipgloss.NewStyle().Foreground(lipgloss.Red)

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

	// A narrow terminal shows the columns around the selected one.
	shown := min(max(m.width/minColumnWidth, 1), len(columns))
	first := min(max(m.column-shown/2, 0), len(columns)-shown)
	width := m.width / shown
	bodyHeight := m.height - 2

	views := make([]string, shown)
	for i := range views {
		views[i] = m.renderColumn(first+i, width, bodyHeight)
	}
	body := lipgloss.NewStyle().Height(bodyHeight).MaxHeight(bodyHeight).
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

func (m model) renderColumn(c, width, height int) string {
	cards := m.cards[c]
	title := "UNSORTED"
	if columns[c] != "" {
		title = strings.ToUpper(columns[c])
	}
	style := heading
	if c == m.column {
		style = accent
	}
	head := style.Render(title) + dim.Render(fmt.Sprintf(" %d", len(cards)))

	rendered := make([]string, len(cards))
	for i, p := range cards {
		rendered[i] = m.renderCard(p, width-1, c == m.column && p.Dir == m.picked)
	}
	picked := 0
	if c == m.column {
		picked = m.index()
	}
	// The heading, and a line above and below the cards for the counts of hidden ones.
	from, to := window(rendered, picked, height-3)
	above, below := "", ""
	if from > 0 {
		above = dim.Render(fmt.Sprintf("  %d more above", from))
	}
	if to < len(cards) {
		below = dim.Render(fmt.Sprintf("  %d more below", len(cards)-to))
	}
	lines := append([]string{head, above}, rendered[from:to]...)
	return lipgloss.NewStyle().Width(width).Render(strings.Join(append(lines, below), "\n"))
}

// window returns the range of cards to show in a height so that the picked one is visible,
// starting as near the top as that allows.
func window(cards []string, picked, height int) (from, to int) {
	if len(cards) == 0 {
		return 0, 0
	}
	used := 0
	for i := 0; i <= picked; i++ {
		used += lipgloss.Height(cards[i])
	}
	for used > height && from < picked {
		used -= lipgloss.Height(cards[from])
		from++
	}
	to = picked + 1
	for to < len(cards) && used+lipgloss.Height(cards[to]) <= height {
		used += lipgloss.Height(cards[to])
		to++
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

	lines := strings.Split(ansi.Wrap(title, inner, ""), "\n")
	if len(lines) > maxTitleLines {
		lines = lines[:maxTitleLines]
		lines[maxTitleLines-1] = ansi.Truncate(lines[maxTitleLines-1]+"...", inner, "...")
	}
	for i := range lines {
		lines[i] = base.Render(lines[i])
	}
	text := ansi.Truncate(head, inner, "...") + "\n" + strings.Join(lines, "\n")
	return card.Width(width).Render(text)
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
