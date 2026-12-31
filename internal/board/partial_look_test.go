package board

import (
	"errors"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// A look that comes with sessions and an error shows both: the sessions are as they are now,
// and the footer says what is missing from them.
func TestALookWithAnErrorShowsWhatItFound(t *testing.T) {
	m, _ := newBoard(t, nil, Options{Sessions: func() (map[string]sessions.OpenSession, error) {
		return map[string]sessions.OpenSession{"s1": {Label: "tax forms", State: "working"}}, errors.New("a worker on record cannot be read")
	}})
	m = update(m, m.loadSessions()())
	if got := m.render(); !strings.Contains(got, "tax forms") || !strings.Contains(got, "a worker on record cannot be read") {
		t.Errorf("the board shows\n%s", got)
	}
	m = update(m, sessionsMsg{err: errors.New("no server")})
	if got := m.render(); !strings.Contains(got, "tax forms") || !strings.Contains(got, "no server") {
		t.Errorf("after a look that found nothing out, the board shows\n%s", got)
	}
}
