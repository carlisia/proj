package board

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/claude"
)

const (
	headerLines    = 6
	groupLines     = 2 // more, for the titles of the groups of columns and a line under them
	chipRow        = 3
	minHeight      = 24 // of a terminal that has room for the header
	minMetersWidth = 90 // of a terminal that has room for the limits of the plan
	meterWidth     = 10

	// A limit with this many percent left, or fewer, has a color.
	low, veryLow = 25, 10

	// oldLimits is the age from which the limits show how old they are.
	oldLimits = 10 * time.Minute
)

func (m model) headerHeight() int {
	if m.height < minHeight {
		return 0
	}
	if m.leftmost() == sessions {
		return headerLines + groupLines
	}
	return headerLines
}

// header sums up the board: how many sessions are open, what is left of the plan, the filters,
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
	top, bottom := m.allowance()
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

// allowance shows what is left of the user's plan, a line for each window of time. One that
// is unknown, or has been reset since it was read, has an empty line.
func (m model) allowance() (fiveHour, week []span) {
	if m.width < minMetersWidth {
		return nil, nil
	}
	fiveHour, week = m.meter("5h", m.limits.FiveHour), m.meter("week", m.limits.Week)
	if old := time.Since(m.limits.At); old >= oldLimits {
		note := span{age(old) + " ago   ", dim}
		switch {
		case fiveHour != nil:
			fiveHour = append([]span{note}, fiveHour...)
		case week != nil:
			week = append([]span{note}, week...)
		}
	}
	return fiveHour, week
}

// meter shows a limit in a bar and in words. It has a color only when little is left.
func (m model) meter(name string, limit *claude.Limit) []span {
	if limit == nil || !limit.Resets.After(time.Now()) {
		return nil
	}
	bar, words := normal.Foreground(m.ink(gray)), normal
	switch {
	case limit.Left <= veryLow:
		bar = normal.Foreground(m.ink(red))
		words = bold.Foreground(m.ink(red))
	case limit.Left <= low:
		bar = normal.Foreground(m.ink(yellow))
		words = bold.Foreground(m.ink(yellow))
	}
	full := (limit.Left*meterWidth + 99) / 100
	return []span{
		{fmt.Sprintf("%-4s  ", name), dim},
		{strings.Repeat("\u2584", full), bar},
		{strings.Repeat("\u2584", meterWidth-full), normal.Foreground(m.ink(shades[0]))},
		{fmt.Sprintf("  %3d%% left", limit.Left), words},
		{fmt.Sprintf("  resets %-12s", clock(limit.Resets, time.Now())), dim},
	}
}

// clock is a time within a week from now, with its weekday unless that is today.
func clock(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("3:04 PM")
	}
	return t.Format("Mon 3:04 PM")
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
