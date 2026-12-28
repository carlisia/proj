package board

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// Notice tells that a session started to need the user.
type Notice struct {
	Name  string // of the project, or of the session when it belongs to none
	State string // "needs you" for one that asks, "commit ready" or "failed"
	Text  string // what Claude asks for, or the title of the commit; it can be empty
	Count int    // how many sessions need the user now, this one included
}

type notifiedMsg struct {
	key string // of the notice, as in needing
	err error
}

// A notice whose command failed is given again while its session still needs the user: after
// retryAfter, and then after twice as long each time, notifyTries times in all.
var retryAfter = 10 * time.Second

const notifyTries = 8

// attempt is where a notice stands whose command failed.
type attempt struct {
	tries  int       // how often the command has failed
	due    time.Time // when to run it again
	flying bool      // whether it runs now
}

// need names what a session needs the user for, by its session and its state, so that one
// that goes from a commit to a question counts as new.
//
// A question in plain text and a commit to make are told by the transcript, which the tabs of
// a session share: they go by the name of the first tab, unless that one waits for something
// else. What a tab reports itself, such as an approval that it waits for, is its own.
func (m model) need(s session) string {
	id := s.id
	told := s.reported == stateCommit || s.reported == stateAsks && s.did.Asks && s.message == s.did.Text
	if first := m.looked[s.claude]; told && (!first.reported.needsYou() || first.message == s.message) {
		id = s.claude
	}
	return id + "/" + string(s.reported)
}

// needing returns what the open sessions need the user for, each under its name, see need.
func (m model) needing() map[string]Notice {
	found := map[string]Notice{}
	for _, s := range m.sessions {
		if _, known := found[m.need(s)]; s.state.needsYou() && !known {
			word := s.state.traits().word
			// The user's command gets this word, and can compare it, so it is not the badge's.
			if s.state == stateAsks {
				word = "needs you"
			}
			found[m.need(s)] = Notice{Name: s.target.Name, State: word, Text: s.asks()}
		}
	}
	for key, notice := range found {
		notice.Count = len(found)
		found[key] = notice
	}
	return found
}

// notify returns a command that gives a notice for every session that started to need the
// user since the last look, and again for every one whose command failed and is due. Those
// that already did when the board came up get none: the user sees them on the board they
// just opened. The board is up once both the sessions and the projects are loaded.
func (m *model) notify() tea.Cmd {
	if m.opts.Notify == nil || m.looked == nil || !m.loaded {
		return nil
	}
	now, before := m.needing(), m.told
	// The user looks at a session whose tab is in front, so it is no news to them. It gets
	// its notice when it leaves the front and still needs them, unless it had one before.
	front := map[string]bool{}
	for _, s := range m.sessions {
		front[m.need(s)] = front[m.need(s)] || s.front
	}
	m.told = map[string]bool{}
	if m.retries == nil {
		m.retries = map[string]attempt{}
	}
	for key := range m.retries {
		if _, waits := now[key]; !waits {
			delete(m.retries, key)
		}
	}
	var cmds []tea.Cmd
	for key, notice := range now {
		if front[key] && !before[key] {
			continue
		}
		m.told[key] = true
		again, failed := m.retries[key]
		due := failed && !again.flying && again.tries < notifyTries && !time.Now().Before(again.due)
		if before != nil && !before[key] || due {
			again.flying = true
			m.retries[key] = again
			give := m.opts.Notify
			cmds = append(cmds, func() tea.Msg { return notifiedMsg{key, give(notice)} })
		}
	}
	return tea.Batch(cmds...)
}

// notified takes the answer of a notice's command. One that failed is due again later.
func (m *model) notified(msg notifiedMsg) {
	again, known := m.retries[msg.key]
	if !known {
		return
	}
	if msg.err == nil {
		delete(m.retries, msg.key)
		return
	}
	again.tries++
	again.flying, again.due = false, time.Now().Add(retryAfter<<(again.tries-1))
	m.retries[msg.key] = again
}
