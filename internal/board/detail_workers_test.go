package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// idleWorkers returns so many workers that are idle.
func idleWorkers(n int) []sessions.Worker {
	var workers []sessions.Worker
	for i := range n {
		workers = append(workers, sessions.Worker{Name: fmt.Sprintf("crewmate: lane %d", i+1), State: "idle", Model: "Opus 5.6"})
	}
	return workers
}

// crewBoard returns the detail's world in 163 columns and 41 rows, which a terminal of 165 by 42
// leaves the board, with the session in tab A10 selected. That runs these workers, and its last
// message has so many lines.
func crewBoard(t *testing.T, workers []sessions.Worker, lines int) model {
	t.Helper()
	look := detailLook()
	session := look.sessions["s4"]
	session.Workers = workers
	look.sessions["s4"] = session
	look.did["s4"] = claude.Activity{
		Text: "It is done.", Goal: "We build the kiln from the plan.", Next: "Light the kiln.", Said: numbered(lines),
		Steps: []claude.Step{{Text: "Read plan.md"}},
	}
	m := update(detailBoard(t), tea.WindowSizeMsg{Width: 163, Height: 41})
	return detailOn(t, update(m, look), "A10")
}

// Seventeen idle workers are one line of the detail, and the last message has the rows under it.
// With idleKey they are there by name, and the message keeps its rows.
func TestManyIdleWorkersLeaveTheMessageItsRoom(t *testing.T) {
	m := crewBoard(t, idleWorkers(17), 60)
	folded := panel(m)
	if got, want := under(folded, workersLabel), []string{"17 idle   w Show"}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has %q, want %q:\n%s", workersLabel, got, want, strings.Join(folded, "\n"))
	}
	if said, _ := saidText(t, folded); len(said) != 18 || said[17] != "Line 60 of it." {
		t.Errorf("the message has %d rows:\n%s", len(said), strings.Join(folded, "\n"))
	}

	m = press(m, idleKey)
	named := panel(m)
	got := under(named, workersLabel)
	if len(got) != 11 || got[0] != "17 idle   w Hide" || !strings.HasPrefix(got[1], "o  crewmate: lane 1 ") || got[10] != "   8 more" {
		t.Errorf("with %s the detail has %q:\n%s", idleKey, got, strings.Join(named, "\n"))
	}
	if said, before := saidText(t, named); len(said) != saidRows || before != 60-saidRows {
		t.Errorf("with %s the message has %d rows after %d:\n%s", idleKey, len(said), before, strings.Join(named, "\n"))
	}
	if again := press(m, idleKey); !slices.Equal(panel(again), folded) {
		t.Errorf("after %s twice the detail is not as it was:\n%s", idleKey, strings.Join(panel(again), "\n"))
	}
}

// What waits and what works has its line whether the idle ones have theirs or not.
func TestIdleWorkersBesideTheOthers(t *testing.T) {
	waits, works := sessions.Worker{Name: "sort", State: "blocked", Note: "approve Bash: mv"}, sessions.Worker{Name: "bind", State: "working"}
	for name, tt := range map[string]struct {
		workers      []sessions.Worker
		folded, full []string
	}{
		"none":       {nil, nil, nil},
		"one idle":   {idleWorkers(1), []string{"1 idle   w Show"}, []string{"1 idle   w Hide", "o  crewmate: lane 1"}},
		"none idle":  {[]sessions.Worker{works, waits}, []string{"1 running, 1 waits", "!  sort: approve Bash: mv", "*  bind"}, []string{"1 running, 1 waits", "!  sort: approve Bash: mv", "*  bind"}},
		"among them": {append(idleWorkers(2), works, waits), []string{"1 running, 1 waits, 2 idle   w Show", "!  sort: approve Bash: mv", "*  bind"}, []string{"1 running, 1 waits, 2 idle   w Hide", "!  sort: approve Bash: mv", "*  bind", "", "o  crewmate: lane 1", "o  crewmate: lane 2"}},
	} {
		m := crewBoard(t, tt.workers, 60)
		rows := func(m model) []string {
			got := under(panel(m), workersLabel)
			for i := range got {
				got[i] = strings.TrimRight(strings.TrimSuffix(got[i], "opus 5.6"), " ")
			}
			return got
		}
		if got := rows(m); !slices.Equal(got, tt.folded) {
			t.Errorf("%s: under %s the detail has %q, want %q", name, workersLabel, got, tt.folded)
		}
		m.idling = true
		if got := rows(m); !slices.Equal(got, tt.full) {
			t.Errorf("%s: with the idle ones the detail has %q, want %q", name, got, tt.full)
		}
	}
}

// Whether the idle workers show holds for every session, and through a look. On a session that
// has none the key says so and changes nothing.
func TestTheIdleWorkersOfEverySession(t *testing.T) {
	m := press(crewBoard(t, idleWorkers(3), 5), idleKey)
	other := detailOn(t, m, "AA1")
	if got := strings.Join(panel(other), "\n"); !strings.Contains(got, "o  sort the packets") {
		t.Errorf("the idle worker of another session does not show:\n%s", got)
	}
	if looked := update(other, detailLook()); !looked.idling {
		t.Error("a look takes the idle workers away")
	}
	for name, tab := range map[string]string{"no worker": "D1", "no session of the detail": ""} {
		on := update(m, tea.WindowSizeMsg{Width: 100, Height: 41}) // the list alone
		if tab != "" {
			on = detailOn(t, m, tab)
		}
		after := press(on, idleKey)
		if !after.idling {
			t.Errorf("%s: %s hides the idle workers of the others", name, idleKey)
		}
		if said := after.message == "this session has no idle workers"; said != (tab != "") {
			t.Errorf("%s: the footer says %q", name, after.message)
		}
	}
}

// A click on the count does what idleKey does. The rest of its line, and a count without idle
// workers, takes no click.
func TestAClickOnTheCountOfTheWorkers(t *testing.T) {
	m := crewBoard(t, append(idleWorkers(4), sessions.Worker{Name: "bind", State: "working"}), 60)
	y := slices.IndexFunc(panel(m), func(line string) bool { return strings.HasPrefix(line, "  "+workersLabel) })
	start := m.listWidth() + ruleWidth + detailEdge + labelColumn
	width := len("1 running, 4 idle   w Show")
	for x, want := range map[int]bool{start - 1: false, start: true, start + width - 1: true, start + width: false} {
		at := tea.MouseClickMsg{X: x, Y: m.headerHeight() + y, Button: tea.MouseLeft}
		if on := update(update(m, at), tea.MouseReleaseMsg(at)); on.idling != want {
			t.Errorf("a click %d columns into the count: the idle workers show is %v, want %v", x-start, on.idling, want)
		}
	}
	busy := crewBoard(t, []sessions.Worker{{Name: "bind", State: "working"}}, 60)
	at := tea.MouseClickMsg{X: start, Y: busy.headerHeight() + y, Button: tea.MouseLeft}
	if on := update(update(busy, at), tea.MouseReleaseMsg(at)); on.idling || on.message != "" {
		t.Errorf("a click on a count without idle workers shows them, or says %q", on.message)
	}
}

// The message has its heading and saidRows wherever the lines above the workers leave them, with
// the count of the workers. The buttons and the count stay in a detail too low for more.
func TestTheMessageKeepsItsRows(t *testing.T) {
	m := press(crewBoard(t, idleWorkers(17), 60), idleKey)
	width := m.detailWidth() - ruleWidth
	const over = 12 // the lines above the count of the workers
	for height := 9; height <= 60; height++ {
		detail := detailLines(m, width, height)
		said, _ := saidText(t, detail)
		want := min(saidRows, height-over-1-saidHeadRows)
		if want < minDetailSaid {
			want = 0
		} else if want > minDetailSaid { // which it has without an empty row under it
			want = min(saidRows, height-over-2-saidHeadRows)
		}
		text := strings.Join(detail, "\n")
		if len(detail) != height || len(said) < want || want == 0 && len(said) > 0 || !strings.Contains(text, openButton) || height > 10 && !strings.Contains(text, "17 idle") {
			t.Errorf("in %d rows the message has %d, want %d at least:\n%s", height, len(said), want, text)
		}
	}
}

// The key beside the count is dim, as its other words are.
func TestTheKeyOfTheIdleWorkersIsQuiet(t *testing.T) {
	m := crewBoard(t, idleWorkers(2), 5)
	for _, line := range strings.Split(detailDrawn(m, 89, 38), "\n") {
		if strings.Contains(ansi.Strip(line), "w Show") && !strings.Contains(line, m.muted().Render(keyGap+idleKey+" Show")) {
			t.Errorf("the key of the idle workers is not muted: %q", line)
		}
	}
}
