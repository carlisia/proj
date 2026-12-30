package board

import (
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// lastView is where a floating board was left. The zero one is the sessions.
type lastView struct {
	projects bool
	category string // as in model.category
	card     string // key of the selected card
}

// onProjectsLine starts what a ViewFile has of a board that was left on the projects. The
// category and the key of the card come after it, a line each.
const onProjectsLine = "projects"

// readView returns what noteView wrote to a file, and the zero view for anything else.
func readView(file string) (last lastView) {
	if file == "" {
		return last
	}
	text, _ := os.ReadFile(file)
	if lines := strings.SplitN(string(text), "\n", 3); len(lines) == 3 && lines[0] == onProjectsLine {
		return lastView{true, lines[1], lines[2]}
	}
	return last
}

// noteView keeps where the user is on a floating board for the next one. Before the first look at
// the sessions there is nothing to keep, since the board may still go to their list.
func (m *model) noteView() {
	if m.opts.ViewFile == "" || !m.started || !m.loaded || m.looked == nil {
		return
	}
	now := "sessions"
	if m.view == projectsView {
		now = strings.Join([]string{onProjectsLine, m.category, m.picked}, "\n")
	}
	if now != m.noted {
		m.noted = now
		keepChoice(m.opts.ViewFile, now)
	}
}

// awaitShow returns a command that waits until the user brings the hidden board up, for a
// board that can be hidden.
func (m model) awaitShow() tea.Cmd {
	signals, from := m.showSignals, m.opts.From
	if signals == nil || from == nil {
		return nil
	}
	return func() tea.Msg {
		for range signals {
			// The size of the terminal can have changed as well, which leaves no pane.
			if pane := from(); pane != "" {
				return shownMsg{pane}
			}
		}
		return nil
	}
}

// rowOn returns the place in the list of the session on a pane, or -1 when it has none.
func (m model) rowOn(pane string) int {
	return slices.IndexFunc(m.rows, func(s session) bool { return pane != "" && s.pane == pane })
}

// land selects the session that the user was in when they brought the hidden board up, and closes
// what is over the list. A board on the projects stays as it was. So does one with a search or with
// the question for the title of a new project, for the sake of what the user typed there.
func (m *model) land() {
	if !m.started {
		return // the first look does it
	}
	if m.view != sessionsView || m.finding || m.query != "" || m.naming.key != "" {
		m.cameFrom = ""
		return
	}
	if at := m.rowOn(m.cameFrom); at >= 0 {
		m.cameFrom, m.helping, m.aimed, m.copying, m.held.key = "", false, aim{}, nil, ""
		m.choose(at)
	}
}

// landAt is land for a look, by when it began. One that began since the board came up knows every
// session that the user can have been in, so no later look moves the selection.
func (m *model) landAt(began time.Time) {
	if m.cameFrom == "" {
		return
	}
	if m.land(); m.started && !began.Before(m.shownAt) {
		m.cameFrom = ""
	}
}
