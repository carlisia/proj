package board

import (
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// The spinner turns for each session at work, one whose workers alone go on too, and for nothing
// else: a session that needs the user or is idle keeps its mark while its workers go on.
func TestTheSpinnerTurnsForEachSessionAtWork(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	for session, workers := range map[string][]sessions.Worker{
		"s1": atWork("measure"),       // needs you
		"s4": atWork("glaze", "fire"), // its turn is over
		"s5": atWork("scan"),          // idle
	} {
		open := look.sessions[session]
		if open.Workers = workers; session == "s4" {
			open.State, open.Kind = "working", onlyWorkers
		}
		look.sessions[session] = open
	}
	m = update(m, look)
	if got, want := tabs(m), "B1 C1 D1 A2 A10 AA1 A1 E1"; got != want {
		t.Fatalf("rows %s, want %s", got, want)
	}
	before := listText(m)
	for turn := range 9 {
		if got, want := listText(m), strings.NewReplacer(spinner[0]+" Bread", spinner[turn%4]+" Bread", spinner[0]+" seed list", spinner[turn%4]+" seed list",
			spinner[0]+" Kiln", spinner[turn%4]+" Kiln").Replace(before); got != want {
			t.Fatalf("turn %d: the list is\n%s\nwant\n%s", turn, got, want)
		}
		if !strings.Contains(listText(m), "\n"+spinner[turn%4]+" Kiln  2 workers  ") {
			t.Fatalf("turn %d: the row of a session whose workers go on:\n%s", turn, listText(m))
		}
		if got, want := m.View().Content, m.render(); got != want {
			t.Fatalf("turn %d: the list that is shown is not the list as it is", turn)
		}
		if d := m.drawn; turn >= 2 && (!d.known || len(d.spots) != 3) {
			t.Errorf("turn %d: the spinner is at %v, known %v, and 3 sessions work", turn, d.spots, d.known)
		}
		m = update(m, spinMsg{})
	}

	// Nothing moves once no session works.
	for _, session := range []string{"s2", "s4", "s6"} {
		look.sessions[session] = sessions.OpenSession{Label: look.sessions[session].Label, State: "idle"}
	}
	if m = update(update(m, look), spinMsg{}); m.moves() || m.spinning {
		t.Errorf("with no session at work: moves %v, spinning %v", m.moves(), m.spinning)
	}
}
