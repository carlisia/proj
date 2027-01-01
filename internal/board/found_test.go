package board

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// The spinner's places are found by drawing the board for two turns of it, and the second is drawn
// a moment after the first. A time on the board that went on to its next second in between is no
// change of the board.
func TestSpinnerIsFoundWhileATimeGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{
			Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
		})
		for i := range m.all {
			m.all[i].Session = "s" + m.all[i].Name[4:5]
		}
		// The second session ended its turn 5.9 seconds ago: the list and the detail say 5s.
		m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{
			"s1": {State: "working"}, "s2": {State: "done", Since: time.Now().Add(-5900 * time.Millisecond)},
		}})
		first := m.View().Content
		time.Sleep(spinEvery)
		m = update(m, spinMsg{})
		if second := m.View().Content; second == first {
			t.Error("the spinner did not turn")
		}
		if !m.drawn.known || len(m.drawn.spots) != 1 {
			t.Errorf("the spinner is at %v, known %v, and 1 session works", m.drawn.spots, m.drawn.known)
		}
	})
}
