package board

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/claude"
)

const (
	headerLines  = 6
	groupLines   = 2 // more, for the titles of the groups of columns and a line under them
	chipRow      = 3
	minHeight    = 24 // of a terminal that has room for the header
	minBarsWidth = 90 // of a terminal that has room for the activity graph
)

// blocks fill a character from below, by eighths.
var blocks = []rune(" \u2581\u2582\u2583\u2584\u2585\u2586\u2587\u2588")

func (m model) headerHeight() int {
	if m.height < minHeight {
		return 0
	}
	if m.leftmost() == sessions {
		return headerLines + groupLines
	}
	return headerLines
}

// header sums up the board: how many sessions are open, what they did lately, the filters,
// and the share of each column.
func (m model) header() string {
	open := m.count(open)
	summary := fmt.Sprintf("%d sessions open", open)
	if open == 1 {
		summary = "1 session open"
	}
	left := []span{{summary, bold}}
	for _, state := range []string{"working", "blocked", commitReady, "error", "done"} {
		n := 0
		for _, p := range m.everyone() {
			if pane, isOpen := m.pane(p); isOpen && pane.State == state {
				n++
			}
		}
		if n > 0 {
			mark, name, _ := strings.Cut(badges[state].text, " ")
			left = append(left,
				span{"   " + mark, bold.Foreground(m.ink(badges[state].hue))},
				span{fmt.Sprintf(" %s %d", name, n), dim})
		}
	}
	top, bottom := m.graph()
	lines := []string{
		row(m.width, nil, []span{{"PROJECTS", dim}}, top),
		row(m.width, nil, left, bottom),
		"",
		m.filters(),
		m.shares(),
	}
	if m.grouped() {
		lines = append(lines, m.ruleLine(""), m.groupTitle(), m.ruleLine(""))
	} else {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// groupTitle names the two groups of columns on one line, above the headings of the columns:
// the sessions of no project, and the projects.
func (m model) groupTitle() string {
	shown := 0
	for _, cards := range m.cards[unsorted:] {
		shown += len(cards)
	}
	projects := bold.Render("PROJECTS") + dim.Render(fmt.Sprintf(" %d", shown))
	if m.lanes()[0].column != sessions {
		return projects
	}
	return m.ruleLine(m.heading(sessions)) + " " + projects
}

// ruleLine is a line of the header with the rule where it is in the columns below, so that
// the rule starts at the bar. The text goes left of the rule, and stands alone when the
// column of sessions has no column after it.
func (m model) ruleLine(text string) string {
	lanes := m.lanes()
	if len(lanes) < 2 || lanes[0].column != sessions {
		return text
	}
	at := lanes[1].x - columnGap
	text = ansi.Truncate(text, at-1, "")
	return text + strings.Repeat(" ", at-lipgloss.Width(text)) + dim.Render(rule)
}

// graph shows how much Claude did in the open sessions over claude.History, two lines
// high, a column for each minute.
func (m model) graph() (top, bottom []span) {
	if m.width < minBarsWidth {
		return nil, nil
	}
	minutes := int(claude.History / time.Minute)
	steps := make([]int, minutes)
	for _, p := range m.everyone() {
		if _, isOpen := m.pane(p); !isOpen {
			continue
		}
		for _, t := range m.did[p.Session].Times {
			if ago := int(time.Since(t) / time.Minute); ago >= 0 && ago < minutes {
				steps[minutes-1-ago]++
			}
		}
	}
	most := slices.Max(steps)
	if most == 0 {
		return nil, nil
	}
	var high, low strings.Builder
	for _, n := range steps {
		eighths := (n*16 + most - 1) / most
		high.WriteRune(blocks[max(0, eighths-8)])
		low.WriteRune(blocks[min(8, max(1, eighths))])
	}
	style := normal.Foreground(m.ink(cyan))
	label := fmt.Sprintf("last %d min  ", minutes)
	return []span{{high.String(), style}}, []span{{label, dim}, {low.String(), style}}
}

func (m model) filters() string {
	var spans []span
	for _, c := range m.chips() {
		style := dim.Background(m.mix(m.ink(gray), 0.2))
		calls := c.filter == blocked && m.count(blocked) > 0
		switch {
		case c.filter == m.filter && calls:
			style = bold.Foreground(m.ink(solid)).Background(m.ink(yellow))
		case c.filter == m.filter:
			style = bold.Reverse(true)
		case calls:
			style = bold.Foreground(m.ink(yellow)).Background(m.mix(m.ink(yellow), 0.3))
		}
		spans = append(spans, span{c.text, style}, span{" ", normal})
	}
	return row(m.width, nil, spans, nil)
}

// shares is the whole board in one bar. Done comes first, so that it reads as progress.
func (m model) shares() string {
	counts := make([]int, len(columns))
	for _, p := range m.all {
		counts[columnOf(p.Status)]++
	}
	var spans []span
	seen, drawn := 0, 0
	for c := len(columns) - 1; c >= unsorted; c-- {
		seen += counts[c]
		to := m.width * seen / max(1, len(m.all))
		spans = append(spans, span{strings.Repeat("\u2584", to-drawn), normal.Foreground(m.ink(shades[c-unsorted]))})
		drawn = to
	}
	return row(m.width, nil, spans, nil)
}
