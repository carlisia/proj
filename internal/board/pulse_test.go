package board

import (
	"slices"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/rex"
)

// A session that does not work itself while what it started does has the pulse before the
// count of its workers, on its row and in its detail. Its own mark stays, and so does its group.
// A session at work has the spinner and no pulse.
func TestASessionThatRestsWithWorkersHasThePulse(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	for session, workers := range map[string][]rex.Worker{
		"s1": atWork("measure"),                  // needs you
		"s4": atWork("glaze", "fire"),            // its turn is over
		"s5": {{Name: "scan", State: "blocked"}}, // idle, and nothing of it works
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
	row := func(m model, name string) string {
		t.Helper()
		lines := strings.Split(listText(m), "\n")
		at := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, name) })
		if at < 0 {
			t.Fatalf("no row of %s:\n%s", name, listText(m))
		}
		return strings.TrimSpace(lines[at])
	}
	// The pulse is slower than the spinner, and is at no frame for as long as the spinner
	// takes to come round.
	if pulsePace < 2 || pulsePace%len(spinner) == 0 || len(pulse) != len(spinner) || slices.Equal(pulse, spinner) {
		t.Fatalf("the pulse has %q, one every %d turns; the spinner has %q", pulse, pulsePace, spinner)
	}
	for turn := range 4 * pulsePace * len(pulse) {
		beat := pulse[turn/pulsePace%len(pulse)] + " " + workerMark
		for name, want := range map[string]struct{ starts, has string }{
			"P-001 Garden shed": {"! B1", beat + "1"},
			"P-004 Kiln":        {"* A10", beat + "2"},
			"seed list":         {spinner[turn%len(spinner)] + " AA1", "  " + workerMark + "2"},
			"P-002 Bread":       {spinner[turn%len(spinner)] + " A2", ""},
			"tax forms":         {"o A1", "  " + workerMark + "1 waits"},
		} {
			if line := row(m, name); !strings.HasPrefix(line, want.starts) || !strings.Contains(line, want.has) ||
				strings.Contains(line, workerMark) != strings.Contains(want.has, workerMark) || strings.Contains(line, beat) != strings.Contains(want.has, beat) {
				t.Fatalf("turn %d: the row of %s is %q, want it to start with %q and to have %q", turn, name, line, want.starts, want.has)
			}
		}
		// The selected session is the one that needs the user, and its detail has the pulse too.
		if detail, want := detailText(m), " "+workersLabel+"  "+strings.TrimSuffix(beat, workerMark)+"1 running"; !slices.Contains(detail, want) {
			t.Fatalf("turn %d: the detail has no line %q:\n%s", turn, want, strings.Join(detail, "\n"))
		}
		if got, want := m.View().Content, m.render(); got != want {
			t.Fatalf("turn %d: the list that is shown is not the list as it is", turn)
		}
		if d := m.drawn; turn >= 2 && (!d.known || len(d.spots) != 2 || len(d.beats) != 3) {
			t.Errorf("turn %d: the spinner is at %v and the pulse at %v, known %v; 2 sessions work, and 2 rest with a detail", turn, d.spots, d.beats, d.known)
		}
		m = update(m, spinMsg{})
	}

	// The pulse moves while no session works itself, and nothing moves once the workers are over.
	for _, session := range []string{"s2", "s4", "s6"} {
		look.sessions[session] = rex.OpenSession{Label: look.sessions[session].Label, State: "idle"}
	}
	if m = update(m, look); !m.moves() || !m.spinning {
		t.Errorf("with one worker at work and no session: moves %v, spinning %v", m.moves(), m.spinning)
	}
	before := m.frame
	if m = update(m, spinMsg{}); m.frame != before+1 || !m.spinning {
		t.Errorf("a turn went from frame %d to %d, spinning %v", before, m.frame, m.spinning)
	}
	look.sessions["s1"] = rex.OpenSession{Label: look.sessions["s1"].Label, State: "blocked", Kind: "question", Message: "Paint it green?"}
	if m = update(update(m, look), spinMsg{}); m.moves() || m.spinning {
		t.Errorf("with nothing at work: moves %v, spinning %v", m.moves(), m.spinning)
	}
}
