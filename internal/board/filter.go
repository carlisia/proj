package board

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

// filter picks projects by what Claude Code does in them.
type filter int

// The filters, in the order of their chips from left to right. One that lets nothing through
// gives way to the nearest one before it that does.
const (
	everything filter = iota
	open
	working
	finished
	blocked
	filters // how many there are
)

// pane returns the pane where a project's session is open.
func (m model) pane(p project.Project) (pane rex.Pane, isOpen bool) {
	if p.Session == "" {
		return rex.Pane{}, false
	}
	pane, isOpen = m.panes[p.Session]
	return pane, isOpen
}

func (m model) passes(p project.Project, f filter) bool {
	pane, isOpen := m.pane(p)
	switch f {
	case open:
		return isOpen
	case working:
		return isOpen && pane.State == "working"
	case blocked:
		return isOpen && waits(pane.State)
	case finished:
		return isOpen && pane.State == "done"
	}
	return true
}

// count returns how many cards a filter lets through.
func (m model) count(f filter) int { return m.passing(m.all, f) }

// running returns how many open sessions a filter lets through, those of no project too.
func (m model) running(f filter) int { return m.passing(m.everyone(), f) }

func (m model) passing(cards []project.Project, f filter) int {
	n := 0
	for _, p := range cards {
		if m.passes(p, f) {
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

// nextFilter goes to the next filter, forward or back, that lets something through.
func (m *model) nextFilter(by filter) {
	f := m.filter
	for range filters {
		f = (f + by + filters) % filters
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
// A short header has one line for them, and a narrow terminal not the width for all. A chip
// that is not there has no text: first those that would let nothing through, and then, while
// the line is too long, the ones before those of what is unread and of what needs the user.
// The chip of all cards and that of the filter that is on are always there.
func (m model) chips() []chip {
	format := [filters]string{" All %d ", " Open %d ", " Working %d ", " %d unread ", " %d needs you "}
	var texts [filters]string
	for f := range filters {
		texts[f] = fmt.Sprintf(format[f], m.count(f))
	}
	if m.short() {
		width := func() int {
			n := -1
			for _, text := range texts {
				if text != "" {
					n += lipgloss.Width(text) + 1
				}
			}
			return n
		}
		for f := open; f < filters; f++ {
			if m.count(f) == 0 && f != m.filter {
				texts[f] = ""
			}
		}
		for f := open; f < blocked && width() > m.width; f++ {
			if f != m.filter {
				texts[f] = ""
			}
		}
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
