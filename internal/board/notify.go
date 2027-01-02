package board

import (
	"cmp"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/text"
)

// Notice says that a session started to need the user.
type Notice struct {
	ID    string // the same on every board, and another one when the session needs the user anew
	Name  string // of the project, or of the session when it belongs to none
	State string // "needs you" for one that asks, "commit ready" or "failed"
	Text  string // what Claude asks for, or the title of the commit; it can be empty
	Count int    // how many sessions need the user now, this one included
}

// ErrNotGiven is what Options.Notify returns for a notice that a board has the turn to give, or
// began to, and has not yet.
var ErrNotGiven = errors.New("another board has the turn to give notices")

// A notice whose command failed is given again while its session still needs the user: after
// retryAfter, and then after twice as long each time, notifyTries times in all.
var retryAfter = 10 * time.Second

const notifyTries = 8

// attempt is where a notice stands whose command runs or failed.
type attempt struct {
	tries  int       // how often the command has failed
	due    time.Time // when to run it again
	flying bool      // whether it runs now
	said   string    // what the footer said when it last failed
}

// need names what a session needs the user for, by its session and its state, so that one
// that goes from a commit to a question counts as new.
//
// A question in plain text and a commit to make come from the transcript, which the tabs of
// a session share: they go by the name of the first tab, unless that one waits for something
// else. What a tab reports itself, such as an approval that it waits for, is its own.
func (m model) need(s session) string {
	id := cmp.Or(s.pane, s.id)
	if first := m.looked[s.claude]; s.offers() && (!first.reported.needsYou() || first.message == s.message) {
		id = s.claude
	}
	return id + "/" + string(s.reported)
}

// noticeID names what a session needs the user for by facts that every board finds alike: the
// conversation, the state and when that was reported, or what it waits for where Rex does not say
// when.
func (s session) noticeID() string {
	at := waitOf(s)
	if !s.since.IsZero() {
		at = s.since.UTC().Format(time.RFC3339Nano)
	}
	return s.claude + "/" + string(s.reported) + "/" + at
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
			found[m.need(s)] = Notice{ID: s.noticeID(), Name: s.target.Name, State: word, Text: s.asks()}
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
	front, since := map[string]bool{}, map[string]time.Time{}
	shown := map[string]bool{} // what the user came to by clearing a commit, on this board or another
	for _, s := range m.sessions {
		key := m.need(s)
		front[key], since[key] = front[key] || s.front, s.since
		shown[key] = shown[key] || s.offer != nil
	}
	m.told = map[string]bool{}
	if m.retries == nil {
		m.retries, m.since = map[string]*attempt{}, map[string]time.Time{}
	}
	var cmds []tea.Cmd
	for key, notice := range now {
		// A look can miss a session, or what it said. Once that is back, a need that was
		// reported at the same time as before is no new one.
		known := before[key] || shown[key] || !since[key].IsZero() && since[key].Equal(m.since[key])
		if front[key] && !known {
			continue
		}
		m.told[key], m.since[key] = true, since[key]
		again := m.retries[key]
		due := known && again != nil && !again.flying && again.tries < notifyTries && !time.Now().Before(again.due)
		if before != nil && !known {
			again, due = &attempt{}, true
			m.retries[key] = again
		}
		if due {
			again.flying = true
			give := m.opts.Notify
			cmds = append(cmds, func() tea.Msg { return notifiedMsg{key, again, give(notice), notice.Name} })
		}
	}
	return tea.Batch(cmds...)
}

// notified takes the answer of a notice's command. One that failed is due again later. One that is
// for another board to give is due at the next look, for as long as it takes: that board can close
// before it has given it. An answer that comes once the session needs the user for something else says nothing of that notice.
//
// It returns whether a command that failed runs again, and how long it is until then.
func (m *model) notified(msg notifiedMsg) (again bool, in time.Duration) {
	try := m.retries[msg.key]
	if try == nil || try != msg.of {
		return false, 0
	}
	if msg.err == nil {
		delete(m.retries, msg.key)
		m.outcome(&try.said, nil)
		return false, 0
	}
	if errors.Is(msg.err, ErrNotGiven) {
		try.flying, try.due = false, time.Now().Add(lookEvery/2)
		return false, 0
	}
	try.tries++
	in = retryAfter << (try.tries - 1)
	try.flying, try.due = false, time.Now().Add(in)
	return try.tries < notifyTries, in
}

// unalerted says that the command of a notice failed: for which session, why, and when it runs again.
func unalerted(msg notifiedMsg, again bool, in time.Duration) error {
	tries := "not tried again"
	if again {
		tries = "next try in " + age(in)
	}
	// The command names its option before what went wrong, which these words stand for.
	why := strings.TrimPrefix(msg.err.Error(), "notify: ")
	return errors.New("no alert for " + text.Shown(msg.name) + ": " + why + " (" + tries + ")")
}
