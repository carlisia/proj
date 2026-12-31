package board

import (
	"fmt"
	"maps"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// The sessions are read side by side, by the look and for the order of the cards, and no more of
// them at a time than readers.
func TestSessionsAreReadSideBySide(t *testing.T) {
	const many = 3 * readers
	var now, most, calls atomic.Int32
	full, late := make(chan struct{}), make(chan struct{})
	time.AfterFunc(10*time.Second, func() { close(late) })
	opts := Options{
		Load: func() (all []project.Project, _ error) {
			for n := range many {
				all = append(all, project.Project{Name: fmt.Sprintf("P-%d", n), Session: fmt.Sprintf("s%d", n), Status: project.Active})
			}
			return all, nil
		},
		Sessions: func() (map[string]sessions.OpenSession, error) {
			open := map[string]sessions.OpenSession{}
			for n := range many {
				open[fmt.Sprintf("s%d", n)] = sessions.OpenSession{State: "idle"}
			}
			return open, nil
		},
		Activity: func(session string) claude.Activity {
			n := now.Add(1)
			defer now.Add(-1)
			for was := most.Load(); n > was && !most.CompareAndSwap(was, n); was = most.Load() {
			}
			// The first ones wait for each other, which they do in vain when they take turns.
			if calls.Add(1) == readers {
				close(full)
			}
			select {
			case <-full:
			case <-late:
			}
			return claude.Activity{Text: session, SaidAt: time.Unix(1, 0)}
		},
	}
	for name, load := range map[string]func(model) any{
		"look":  func(m model) any { return m.loadSessions()() },
		"cards": func(m model) any { return m.loadProjects()() },
	} {
		now.Store(0)
		most.Store(0)
		calls.Store(0)
		full = make(chan struct{})
		switch got := load(newModel(opts)).(type) {
		case sessionsMsg:
			for id, did := range got.did {
				if did.Text != id {
					t.Errorf("session %s has what %s did", id, did.Text)
				}
			}
			if len(got.did) != many {
				t.Errorf("%d sessions, want %d", len(got.did), many)
			}
		case projectsMsg:
			if len(got.said) != many {
				t.Errorf("%d sessions, want %d", len(got.said), many)
			}
		}
		if most.Load() != readers || calls.Load() != many {
			t.Errorf("%s: %d reads, up to %d at a time; want %d, and %d", name, calls.Load(), most.Load(), many, readers)
		}
	}
}

// Every ready commit is asked about at the same time, and each session gets its own answer.
func TestCommitsAreAskedAboutSideBySide(t *testing.T) {
	const offers = 10
	var asked atomic.Int32
	all := make(chan struct{})
	open := map[string]sessions.OpenSession{"works": {State: "working"}, "says": {State: "done"}}
	for n := range offers {
		open[fmt.Sprint("s", n)] = sessions.OpenSession{State: "done"}
	}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return maps.Clone(open), nil },
		Activity: func(id string) claude.Activity {
			if id == "says" {
				return claude.Activity{Text: "It is done."}
			}
			return claude.Activity{Text: id, Commit: claude.Commit{Title: id}}
		},
		Committed: func(c claude.Commit) bool {
			if asked.Add(1) == offers {
				close(all)
			}
			select {
			case <-all:
			case <-time.After(time.Second):
				t.Errorf("%s was asked about alone", c.Title)
			}
			return c.Title == "s3"
		},
	})
	found := m.loadSessions()().(sessionsMsg)
	for id, session := range found.sessions {
		want := string(stateCommit)
		if id == "works" || id == "says" || id == "s3" {
			want = open[id].State
		}
		if session.State != want {
			t.Errorf("%s is %q, want %q", id, session.State, want)
		}
	}
	if got := asked.Load(); got != offers {
		t.Errorf("%d commits were asked about, want %d", got, offers)
	}
}
