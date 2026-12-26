package board

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

// filter picks projects by what Claude Code does in them.
type filter int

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

func (m model) count(f filter) int {
	n := 0
	for _, p := range m.everyone() {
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

func (m model) chips() []chip {
	format := [filters]string{" All %d ", " Open %d ", " Working %d ", " %d finished ", " %d needs you "}
	chips := make([]chip, filters)
	x := 0
	for f := range filters {
		text := fmt.Sprintf(format[f], m.count(f))
		chips[f] = chip{f, x, text}
		x += lipgloss.Width(text) + 1
	}
	return chips
}
