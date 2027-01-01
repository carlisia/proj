package board

import (
	"testing"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// A count of zero is of a filter that lets nothing through, which tab leaves out. A click on
// it puts on no other filter in its place, and the selected card stays.
func TestAClickOnACountOfZeroLeavesTheFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{
		"s1": {State: "blocked", Message: "ok?"},
		"s2": {State: "done", Message: "ok?"},
	}})
	if m.count(working) != 0 || m.count(needsYou) != 1 || m.count(unread) != 1 {
		t.Fatalf("%d work, %d need you, %d unread", m.count(working), m.count(needsYou), m.count(unread))
	}
	for _, on := range []struct {
		filter   filter
		selected string
	}{{everything, "P-003 c"}, {unread, "P-002 b"}} {
		m.setFilter(on.filter)
		for _, p := range m.all {
			if p.Name == on.selected {
				m.picked = key(p)
			}
		}
		if m.filter != on.filter || m.selected().Name != on.selected {
			t.Fatalf("starts with filter %d, %s selected", m.filter, m.selected().Name)
		}
		if got := onChip(m, working); got.filter != on.filter || got.selected().Name != on.selected {
			t.Errorf("filter %d with %s selected: a click on a count of zero gave filter %d, %s selected",
				on.filter, on.selected, got.filter, got.selected().Name)
		}
		if got := onChip(m, needsYou); got.filter != needsYou || got.selected().Name != "P-001 a" {
			t.Errorf("filter %d: a click on a count of one gave filter %d, %s selected", on.filter, got.filter, got.selected().Name)
		}
	}
}
