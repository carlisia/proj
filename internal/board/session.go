package board

import (
	"cmp"
	"slices"

	"github.com/carlisia/rex-proj/internal/project"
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

// everyone returns the projects and the loose sessions.
func (m model) everyone() []project.Project { return slices.Concat(m.all, m.loose) }
