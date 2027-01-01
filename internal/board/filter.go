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
	needsYou
	working
	unread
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

// count returns how many projects a filter lets through, those of every category.
func (m model) count(f filter) int { return m.counts()[f] }

// countHere returns how many projects of the category that is up a filter lets through.
func (m model) countHere(f filter) int {
	n := 0
	for _, p := range m.all {
		if m.here(p) && m.passes(p, f) {
			n++
		}
	}
	return n
}

// counts returns what count does for every filter, with one look at the session of each project.
func (m model) counts() (each [filters]int) {
	each[everything] = len(m.all)
	// As sessionAt finds them, and once for all projects: the header counts at each drawing.
	open := make(map[string]int, len(m.sessions))
	for i := len(m.sessions) - 1; i >= 0; i-- {
		open[key(m.sessions[i].target)] = i
	}
	for _, p := range m.all {
		if i, isOpen := open[key(p)]; isOpen {
			for f := needsYou; f < filters; f++ {
				if m.sessions[i].passes(f) {
					each[f]++
				}
			}
		}
	}
	return each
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

// filterBeside returns the filter after the one that is on (1) or before it (-1), of those that let
// something of the category through, and round by everything.
func (m model) filterBeside(by filter) filter {
	f := (m.filter + by + filters) % filters
	for f != everything && m.countHere(f) == 0 {
		f = (f + by + filters) % filters
	}
	return f
}

// chip is a count in the header, and a button of it. One of the projects sets a filter, and that of
// the one that is on is lit. One of the sessions goes to a group of the list, and that of the
// selected one is lit. Only the view that is up has a lit one, and each puts its own view up.
type chip struct {
	view   view
	filter filter
	group  group
	mark   string // of its group
	count  int
	lit    bool
	x      int
	text   string // with the room for a pill on each side
}

// filterGroups has the group of the list that a filter lets through, whose mark and name are
// those of its chip. It has none for everything, which is of several groups.
var filterGroups = [filters]group{needsYou: groupNeedsYou, unread: groupUnread, working: groupWorking, idle: groupIdle}

// filterChips has a chip for each filter but everything, which is what the projects show while
// none of these is lit.
func (m model) filterChips() []chip {
	var chips []chip
	counts := m.counts()
	lit, isLit := m.litGroup()
	for f := needsYou; f < filters; f++ {
		g := filterGroups[f]
		chips = append(chips, chip{view: projectsView, filter: f, group: g, mark: groups[g].mark, count: counts[f], lit: m.view == projectsView && isLit && g == lit})
	}
	return chips
}

// layChips lays out chips from left to right, from x on, each as its mark with how many cards or
// sessions it has. It returns where the next thing starts.
func (m model) layChips(chips []chip, x int) int {
	for i := range chips {
		chips[i].x, chips[i].text = x, m.pad(fmt.Sprintf("%s %d", chips[i].mark, chips[i].count))
		x = chips[i].end()
	}
	return x
}

// litGroup returns the group that is lit in the header: that of the selected session, or on the
// projects that of the filter that is on.
func (m model) litGroup() (g group, isLit bool) {
	if m.view == sessionsView {
		s, isUp := m.chosenRow()
		return s.state.traits().group, isUp
	}
	return filterGroups[m.filter], m.filter != everything
}

// legendGroup returns the group that is lit over the footer: that of the header, or on the projects
// without a filter that of the selected card, if its session is open.
func (m model) legendGroup() (g group, isLit bool) {
	if g, isLit = m.litGroup(); isLit || m.view != projectsView {
		return g, isLit
	}
	p := m.selected()
	if p == nil {
		return g, false
	}
	s, isOpen := m.session(*p)
	return s.state.traits().group, isOpen
}

// inWords is a group as its mark and its name, for a place that says what the marks mean.
func (g group) inWords() string { return groups[g].mark + " " + groups[g].name }

// marksInWords has inWords of each group that the header counts.
func marksInWords() []string {
	var marks []string
	for g := groupNeedsYou; g < groupUnknown; g++ {
		marks = append(marks, g.inWords())
	}
	return marks
}

// filterInWords says which filter is on and how many projects of the category that is up it lets
// through. Where it leaves no card, it says how many the other categories have.
func (m model) filterInWords() string {
	name, in, here := filterGroups[m.filter].inWords(), "", m.countHere(m.filter)
	if !m.showsAll() {
		in = m.in(m.category)
	}
	if here > 0 || m.selected() != nil {
		return fmt.Sprintf("only %s %d%s", name, here, in)
	}
	if m.category == "" {
		in = " here"
	}
	return fmt.Sprintf("only %s: none%s, %d in other categories", name, in, m.count(m.filter))
}

// end is where the next thing after a chip starts.
func (c chip) end() int { return c.x + lipgloss.Width(c.text) }
