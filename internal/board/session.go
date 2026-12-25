package board

import (
	"cmp"
	"slices"

	"github.com/carlisia/proj/internal/project"
)

// looseSessions returns a stand-in for each running session that belongs to no project, in
// the order of their labels. It is a project with a name and a session, but no folder.
func (m model) looseSessions() []project.Project {
	owned := map[string]bool{}
	for _, p := range m.all {
		owned[p.Session] = true
	}
	var loose []project.Project
	for session, pane := range m.panes {
		if !owned[session] {
			loose = append(loose, project.Project{
				Name: cmp.Or(pane.Label, "Claude session"), Session: session,
			})
		}
	}
	slices.SortFunc(loose, func(a, b project.Project) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Session, b.Session))
	})
	return loose
}

func isLoose(p project.Project) bool { return p.Dir == "" }

// key tells cards apart.
func key(p project.Project) string { return cmp.Or(p.Dir, p.Session) }

// refuseLoose reports whether a card stands for a session of no project, and tells the user
// that such a card stays where it is.
func (m *model) refuseLoose(p *project.Project) bool {
	if p == nil || !isLoose(*p) {
		return false
	}
	m.report("only projects move; ask Claude in that session to run \"proj record NUMBER\"", nil)
	return true
}

// everyone returns all cards, whatever the filter.
func (m model) everyone() []project.Project { return slices.Concat(m.all, m.loose) }

// leftmost returns the first column on the board.
func (m model) leftmost() int {
	if m.opts.Panes == nil {
		return unsorted
	}
	return sessions
}
