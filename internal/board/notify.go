package board

import (
	"cmp"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Notice tells that a session started to need the user.
type Notice struct {
	Name  string // of the project, or of the session when it belongs to none
	State string // "needs you" or "commit ready"
	Text  string // what Claude asks for, or the title of the commit; it can be empty
	Count int    // how many sessions need the user now, this one included
}

type notifiedMsg struct{ err error }

// waiting returns the sessions that need the user, each under a key of its session and its
// state, so that one that goes from a question to a commit counts as new.
func (m model) waiting() map[string]Notice {
	found := map[string]Notice{}
	for _, p := range m.everyone() {
		pane, isOpen := m.pane(p)
		if !isOpen || !waits(pane.State) {
			continue
		}
		_, state, _ := strings.Cut(badgeOf(pane.State).text, " ")
		text := cmp.Or(strings.TrimPrefix(pane.Message, "answer: "), m.did[p.Session].Text)
		found[p.Session+"/"+pane.State] = Notice{Name: p.Name, State: state, Text: text}
	}
	for key, notice := range found {
		notice.Count = len(found)
		found[key] = notice
	}
	return found
}

// notify returns a command that gives a notice for every session that started to need the
// user since the last look. Those that already did when the board came up get none: the
// user sees them on the board they just opened.
func (m *model) notify() tea.Cmd {
	if m.opts.Notify == nil || m.panes == nil {
		return nil
	}
	now, before := m.waiting(), m.told
	m.told = map[string]bool{}
	var cmds []tea.Cmd
	for key, notice := range now {
		m.told[key] = true
		if before != nil && !before[key] {
			give := m.opts.Notify
			cmds = append(cmds, func() tea.Msg { return notifiedMsg{give(notice)} })
		}
	}
	return tea.Batch(cmds...)
}
