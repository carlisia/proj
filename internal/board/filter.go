package board

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/carlisia/rex-proj/internal/project"
)

// filter picks projects by what Claude Code does in them.
type filter int

// The filters, in the order of their chips from left to right. One that lets nothing through
// gives way to the nearest one before it that does.
const (
	everything filter = iota
	open
	needsYou
	unread
	working
	idle
	filters // how many there are
)

// passes reports whether a filter lets an open session through.
func (s session) passes(f filter) bool {
	switch f {
	case working:
		return s.state == stateWorking
	case needsYou:
		return s.state.needsYou()
	case unread:
		return s.state == stateUnread
	case idle:
		return s.state == stateIdle
	}
	return true
}

func (m model) passes(p project.Project, f filter) bool {
	s, isOpen := m.session(p)
	return f == everything || isOpen && s.passes(f)
}

// count returns how many cards here a filter lets through.
func (m model) count(f filter) int {
	n := 0
	for _, p := range m.all {
		if m.here(p) && m.passes(p, f) {
			n++
		}
	}
	return n
}

// countOpen returns how many open sessions a filter lets through, those of no project too.
func (m model) countOpen(f filter) int {
	n := 0
	for _, s := range m.sessions {
		if s.passes(f) {
			n++
		}
	}
	return n
}

// setFilter changes the filter. All projects come back with the card that was selected
// before, unless another one was selected meanwhile.
func (m *model) setFilter(f filter) {
	if m.filter == everything {
		m.home, m.landed = m.picked, ""
	}
	stayed := m.picked == m.landed
	m.filter = f
	m.finding, m.query = false, ""
	if f == everything && stayed {
		m.picked = m.home
	} else if p := m.selected(); p != nil && !m.passes(*p, f) {
		m.picked = ""
	}
	m.place(m.all)
	if stayed || m.landed == "" {
		m.landed = m.picked
	}
}

// nextFilter goes to the next filter that lets something through.
func (m *model) nextFilter() {
	f := m.filter
	for range filters {
		f = (f + 1) % filters
		if m.count(f) > 0 {
			break
		}
	}
	m.setFilter(f)
}

// chip is a button of the header that sets a filter. That of the one that is on is lit.
type chip struct {
	filter filter
	x      int
	text   string
}

// filterGroups has the group of the list that a filter lets through, whose mark and name are
// those of its chip. It has none for everything and open, which are of several groups.
var filterGroups = [filters]group{needsYou: groupNeedsYou, unread: groupUnread, working: groupWorking, idle: groupIdle}

// mark is what tells a filter by the color of a state. The ones of several states have none.
func (f filter) mark() string {
	if f <= open {
		return ""
	}
	return groups[filterGroups[f]].mark
}

// chips lays out the filters from left to right, from x on: each as its mark, its name and how
// many cards it lets through, or without the names of those that have a mark.
func (m model) chips(x int, names bool) []chip {
	chips := make([]chip, filters)
	for f := range filters {
		text := f.mark()
		switch {
		case f == everything:
			text = allLabel
		case f == open:
			text = "Open"
		case names:
			text += " " + groups[filterGroups[f]].name
		}
		chips[f] = chip{f, x, fmt.Sprintf("%s %d", text, m.count(f))}
		x = chips[f].end()
	}
	return chips
}

// end is where the next thing after a chip starts. A chip has a space on each side.
func (c chip) end() int { return c.x + lipgloss.Width(c.text) + 2 }
