package board

import (
	"fmt"
	"slices"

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
	if f == everything {
		return true
	}
	s, isOpen := m.session(p)
	return isOpen && s.passes(f)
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

// counts returns what count does for every filter, with one look at the session of each card.
func (m model) counts() (each [filters]int) {
	for _, p := range m.all {
		if !m.here(p) {
			continue
		}
		each[everything]++
		if s, isOpen := m.session(p); isOpen {
			for f := open; f < filters; f++ {
				if s.passes(f) {
					each[f]++
				}
			}
		}
	}
	return each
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

// chip is a button of the header. Over the projects it sets a filter, and that of the one that is
// on is lit. Over the sessions it goes to a group of the list, and that of the selected one is lit.
type chip struct {
	filter filter
	group  group
	mark   string // of its group; empty for a filter of several
	count  int
	lit    bool
	x      int
	text   string // with the room for a pill on each side
}

// filterGroups has the group of the list that a filter lets through, whose mark and name are
// those of its chip. It has none for everything and open, which are of several groups.
var filterGroups = [filters]group{needsYou: groupNeedsYou, unread: groupUnread, working: groupWorking, idle: groupIdle}

// chips has the chips of the view that is up, for layChips to put in their places.
func (m model) chips() []chip {
	if m.view == sessionsView {
		return m.groupChips()
	}
	var chips []chip
	for f, count := range m.counts() {
		c := chip{filter: filter(f), count: count, lit: filter(f) == m.filter}
		switch c.filter {
		case everything:
			c.text = allLabel
		case open:
			c.text = "Open"
		default:
			c.group = filterGroups[f]
			c.mark = groups[c.group].mark
		}
		chips = append(chips, c)
	}
	return chips
}

// layChips lays out chips from left to right, from x on: each as its mark, its name and how many
// cards or sessions it has, or without the names of those that have a mark.
func (m model) layChips(chips []chip, x int, names bool) []chip {
	chips = slices.Clone(chips)
	for i, c := range chips {
		if c.mark != "" {
			if c.text = c.mark; names {
				c.text += " " + groups[c.group].name
			}
		}
		c.x, c.text = x, m.pad(fmt.Sprintf("%s %d", c.text, c.count))
		x, chips[i] = c.end(), c
	}
	return chips
}

// end is where the next thing after a chip starts.
func (c chip) end() int { return c.x + lipgloss.Width(c.text) }
