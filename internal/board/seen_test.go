package board

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/rex"
)

// A session that finished has news until the user has gone to its tab, and none after.
func TestFinishedTurnsIdleOnceSeen(t *testing.T) {
	file := filepath.Join(t.TempDir(), "seen.json")
	board := func() model {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{SeenFile: file})
		m.all[0].Session = "s1"
		m.place(m.all)
		return m
	}
	at := time.Now().Add(-time.Hour)
	look := func(m model, state string, active bool, since time.Time) (model, string) {
		m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: state, Active: active, Since: since}}})
		out := ansi.Strip(m.render())
		for _, badge := range []string{"+ finished", "o idle", "* working"} {
			if strings.Contains(out, badge) {
				return m, badge
			}
		}
		return m, "no badge"
	}
	m := board()
	steps := []struct {
		what   string
		state  string
		active bool
		since  time.Time
		want   string
	}{
		{"it finished in the tab that is up", "done", true, at, "+ finished"},
		{"the user went elsewhere", "done", false, at, "+ finished"},
		{"and came to its tab", "done", true, at, "o idle"},
		{"and left again", "done", false, at, "o idle"},
		{"it works again", "working", false, at.Add(time.Minute), "* working"},
		{"and finished once more", "done", false, at.Add(2 * time.Minute), "+ finished"},
	}
	for _, step := range steps {
		var got string
		if m, got = look(m, step.state, step.active, step.since); got != step.want {
			t.Errorf("%s: %s, want %s", step.what, got, step.want)
		}
	}
	// Another board, such as the one that floats, knows what this one saw.
	if _, got := look(board(), "done", true, at.Add(2*time.Minute)); got != "o idle" {
		t.Errorf("a second board, with the tab up after it was not: %s, want o idle", got)
	}
	if _, got := look(board(), "done", false, at.Add(2*time.Minute)); got != "o idle" {
		t.Errorf("a board that starts later: %s, want o idle", got)
	}
}

// Opening a finished session from the board is a way to see it.
func TestOpeningFromTheBoardSeesIt(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	panes := map[string]rex.Pane{"s1": {State: "done", Active: true}}
	m = update(m, panesMsg{panes: panes})
	m = update(m, openedMsg{key: key(m.all[0])})
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "done", Active: true}}})
	if out := ansi.Strip(m.render()); !strings.Contains(out, "o idle") {
		t.Errorf("the session still has news after it was opened:\n%s", out)
	}
}

// The finished filter has the sessions with news, and not the ones that only rest.
func TestFinishedFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 news": "active", "P-002 rests": "active", "P-003 closed": "active"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "done"}, "s2": {State: "idle"}}})
	m.setFilter(finished)
	out := ansi.Strip(m.render())
	if !strings.Contains(out, " 1 finished ") || !strings.Contains(out, "news") || strings.Contains(out, "rests") || strings.Contains(out, "closed") {
		t.Errorf("the filter shows:\n%s", out)
	}
}

// Whoever makes the commit that a session offered has read the offer, so the session has no
// news left when the commit is made.
func TestSessionIsIdleOnceItsCommitIsMade(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	at := time.Now().Add(-time.Hour)
	for _, step := range []struct{ state, want string }{
		{commitReady, "$ commit ready"},
		{"done", "o idle"},
	} {
		m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: step.state, Since: at}}})
		if out := ansi.Strip(m.render()); !strings.Contains(out, step.want) {
			t.Errorf("as %s, the card lacks %q:\n%s", step.state, step.want, out)
		}
	}
}
