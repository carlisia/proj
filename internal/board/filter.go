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
	working
	unread
	needsYou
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

// chip is a button of the header that sets a filter.
type chip struct {
	filter filter
	x      int
	text   string
}

// chips lays out the buttons of the filters, from left to right.
//
// A narrow terminal or a limit on the same line can leave too little room for all. A chip
// that is not there has no text: first those that would let nothing through, then what is
// open, working and unread, then all cards, and last what needs the user. The chip of the
// filter that is on stays, since nothing else on the board tells of it.
func (m model) chips() []chip {
	format := [filters]string{" All %d ", " Open %d ", " Working %d ", " %d unread ", " %d needs you "}
	var texts [filters]string
	for f := range filters {
		texts[f] = fmt.Sprintf(format[f], m.count(f))
	}
	width := func() int {
		n := -1
		for _, text := range texts {
			if text != "" {
				n += lipgloss.Width(text) + 1
			}
		}
		return n
	}
	drop := func(f filter) {
		if f != m.filter {
			texts[f] = ""
		}
	}
	room := m.chipRoom()
	// A short header, which has the category on the same line, never has the empty ones.
	for f := open; f < filters; f++ {
		if m.count(f) == 0 && (m.short() || f != needsYou && width() > room) {
			drop(f)
		}
	}
	for _, f := range []filter{open, working, unread, everything} {
		if width() > room {
			drop(f)
		}
	}
	if m.short() {
		room = m.width // the name of the category is cut before this one goes
	}
	if width() > room {
		drop(needsYou)
	}
	chips := make([]chip, filters)
	x := 0
	for f := range filters {
		chips[f] = chip{f, x, texts[f]}
		if texts[f] != "" {
			x += lipgloss.Width(texts[f]) + 1
		}
	}
	return chips
}
