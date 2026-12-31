package board

import (
	"testing"

	"github.com/carlisia/rex-proj/internal/sessions"
)

func TestSpinnerTurnsOnTheDrawnBoard(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a|-": "backlog", "P-002 b": "active", "P-003 c": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	busy := sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "working"}, "s2": {State: "working"}, "s3": {State: "done"}}}
	m = update(m, busy)
	m.drawn.changed()

	for turn := range 9 {
		if got, want := m.View().Content, m.render(); got != want {
			t.Fatalf("turn %d: the board that is shown is not the board as it is", turn)
		}
		if turn >= 2 && (!m.drawn.known || len(m.drawn.spots) != 2) {
			t.Errorf("turn %d: the spinner is at %v, known %v, and 2 sessions work", turn, m.drawn.spots, m.drawn.known)
		}
		m = update(m, spinMsg{})
	}

	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "working"}, "s2": {State: "blocked"}, "s3": {State: "done"}}})
	if got, want := m.View().Content, m.render(); got != want {
		t.Error("after a session stopped, the board that is shown is not the board as it is")
	}
	if m.drawn.known {
		t.Error("the spinner's places outlasted a change of the board")
	}
}
