package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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

// Seventeen idle workers are there by name from the start, and the last message keeps its rows.
// With idleKey they are one line of the detail, and the message has the rest.
func TestManyIdleWorkersLeaveTheMessageItsRoom(t *testing.T) {
	m := crewBoard(t, idleWorkers(17), 60)
	named := panel(m)
	got := under(named, workersLabel)
	if len(got) != 11 || got[0] != "17 idle   w Hide" || !strings.HasPrefix(got[1], "o  crewmate: lane 1 ") || got[10] != "   8 more" {
		t.Errorf("at the start the detail has %q:\n%s", got, strings.Join(named, "\n"))
	}
	if said, before := saidText(t, named); len(said) != saidRows || before != 60-saidRows {
		t.Errorf("at the start the message has %d rows after %d:\n%s", len(said), before, strings.Join(named, "\n"))
	}

	m = press(m, idleKey)
	folded := panel(m)
	if got, want := under(folded, workersLabel), []string{"17 idle   w Show"}; !slices.Equal(got, want) {
		t.Errorf("with %s the detail has %q, want %q:\n%s", idleKey, got, want, strings.Join(folded, "\n"))
	}
	if said, _ := saidText(t, folded); len(said) != 18 || said[17] != "Line 60 of it." {
		t.Errorf("with %s the message has %d rows:\n%s", idleKey, len(said), strings.Join(folded, "\n"))
	}
	if again := press(m, idleKey); !slices.Equal(panel(again), named) {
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
		"among them": {append(idleWorkers(2), works, waits), []string{"1 running, 1 waits, 2 idle   w Show", "!  sort: approve Bash: mv", "*  bind"}, []string{"1 running, 1 waits, 2 idle   w Hide", "!  sort: approve Bash: mv", "*  bind", "o  crewmate: lane 1", "o  crewmate: lane 2"}},
	} {
		m := crewBoard(t, tt.workers, 60)
		rows := func(m model) []string {
			got := under(panel(m), workersLabel)
			for i := range got {
				got[i] = strings.TrimRight(strings.TrimSuffix(got[i], "opus 5.6"), " ")
			}
			return got
		}
		if got := rows(m); !slices.Equal(got, tt.full) {
			t.Errorf("%s: under %s the detail has %q, want %q", name, workersLabel, got, tt.full)
		}
		m.hidesIdle = true
		if got := rows(m); !slices.Equal(got, tt.folded) {
			t.Errorf("%s: without the idle ones the detail has %q, want %q", name, got, tt.folded)
		}
	}
}

// Whether the idle workers show holds for every session, and through a look. On a session that
// has none the key says so and changes nothing.
func TestTheIdleWorkersOfEverySession(t *testing.T) {
	m := press(crewBoard(t, idleWorkers(3), 5), idleKey)
	other := detailOn(t, m, "AA1")
	if got := strings.Join(panel(other), "\n"); strings.Contains(got, "o  sort the packets") || !strings.Contains(got, "1 idle   w Show") {
		t.Errorf("the idle worker of another session is not hidden:\n%s", got)
	}
	if looked := update(other, detailLook()); !looked.hidesIdle {
		t.Error("a look brings the idle workers back")
	}
	if got := strings.Join(panel(press(other, idleKey)), "\n"); !strings.Contains(got, "o  sort the packets") {
		t.Errorf("%s on another session does not show its idle worker:\n%s", idleKey, got)
	}
	for name, tab := range map[string]string{"no worker": "D1", "no session of the detail": ""} {
		on := update(m, tea.WindowSizeMsg{Width: 100, Height: 41}) // the list alone
		if tab != "" {
			on = detailOn(t, m, tab)
		}
		after := press(on, idleKey)
		if !after.hidesIdle {
			t.Errorf("%s: %s shows the idle workers of the others", name, idleKey)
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
	width := len("1 running, 4 idle   w Hide")
	for x, want := range map[int]bool{start - 1: false, start: true, start + width - 1: true, start + width: false} {
		at := tea.MouseClickMsg{X: x, Y: m.headerHeight() + y, Button: tea.MouseLeft}
		if on := update(update(m, at), tea.MouseReleaseMsg(at)); on.hidesIdle != want {
			t.Errorf("a click %d columns into the count: the idle workers are hidden is %v, want %v", x-start, on.hidesIdle, want)
		}
	}
	busy := crewBoard(t, []sessions.Worker{{Name: "bind", State: "working"}}, 60)
	at := tea.MouseClickMsg{X: start, Y: busy.headerHeight() + y, Button: tea.MouseLeft}
	if on := update(update(busy, at), tea.MouseReleaseMsg(at)); on.hidesIdle || on.message != "" {
		t.Errorf("a click on a count without idle workers hides them, or says %q", on.message)
	}
}

// The message has its heading and saidRows wherever the lines above the workers leave them, with
// the count of the workers. The buttons and the count stay in a detail too low for more.
func TestTheMessageKeepsItsRows(t *testing.T) {
	m := crewBoard(t, idleWorkers(17), 60)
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

// The message has saidRows before an empty row parts two workers that take two rows each.
func TestTheMessageComesBeforeTheRowsBetweenWorkers(t *testing.T) {
	workers := idleWorkers(3)
	for i := range workers {
		workers[i].Note = strings.Repeat("page ", 25) + "9"
	}
	m := crewBoard(t, workers, 60)
	parted := map[bool]bool{}
	for height := 30; height <= 41; height++ {
		detail := detailLines(m, m.detailWidth()-ruleWidth, height)
		got := under(detail, workersLabel)
		apart := slices.Contains(got, "")
		parted[apart] = true
		if said, _ := saidText(t, detail); len(said) < min(saidRows, height-23) || apart && (len(got) != 9 || len(said) < saidRows) {
			t.Errorf("in %d rows the message has %d under %q", height, len(said), got)
		}
	}
	if len(parted) != 2 {
		t.Errorf("the empty rows are there, or not: %v, want both", parted)
	}
}

// An idle worker never takes the row of one that works or waits: in a detail of any height those are
// named as they are with the idle ones hidden.
func TestAnIdleWorkerTakesNoRowOfTheOthers(t *testing.T) {
	bind := sessions.Worker{Name: "bind", State: "working", Note: "page 3 of 9, with the thread that came on Friday, and then the cover and its lining"}
	press, sort := sessions.Worker{Name: "press", State: "working"}, sessions.Worker{Name: "sort", State: "blocked", Note: "approve Bash: mv"}

	low := update(crewBoard(t, append(idleWorkers(1), bind, press), 60), tea.WindowSizeMsg{Width: 163, Height: 33})
	if got := under(panel(low), workersLabel); len(got) != 3 || got[0] != "2 running, 1 idle   w Hide" || !strings.HasPrefix(got[1], "*  bind: ") || got[2] != "*  press" {
		t.Errorf("in 33 rows two that work and an idle one have %q", got)
	}

	for name, workers := range map[string][]sessions.Worker{
		"one works, one is idle":      append(idleWorkers(1), press),
		"two work, one is idle":       append(idleWorkers(1), bind, press),
		"two work, one waits, 5 idle": append(idleWorkers(5), bind, press, sort),
		"all are idle":                idleWorkers(3),
	} {
		m := crewBoard(t, workers, 60)
		s, most := m.rows[m.row()], 2*len(workers)+2
		named := func(m model, rows int) (names []string, left string) {
			for _, row := range m.workerDetail(s, 90, rows)[1:] {
				text := ""
				for _, s := range row {
					text += unmark.Replace(s.text)
				}
				switch {
				case strings.HasSuffix(text, " more"):
					left = strings.TrimSpace(text)
				case strings.HasPrefix(text, "*"), strings.HasPrefix(text, "!"):
					name, _, _ := strings.Cut(strings.Fields(text)[1], ":")
					names = append(names, name)
				}
			}
			return names, left
		}
		hides := m
		hides.hidesIdle = true
		for rows := 1; rows <= most; rows++ {
			got, left := named(m, rows)
			if want, _ := named(hides, rows); !slices.Equal(got, want) || len(m.workerDetail(s, 90, rows)) > rows {
				t.Errorf("%s: in %d rows the detail names %q and %q, want %q", name, rows, got, left, want)
			}
		}
	}
}

// The key beside the count is dim, as its other words are.
func TestTheKeyOfTheIdleWorkersIsQuiet(t *testing.T) {
	m := crewBoard(t, idleWorkers(2), 5)
	for does, on := range map[string]model{" Hide": m, " Show": press(m, idleKey)} {
		if drawn := detailDrawn(on, 89, 38); !strings.Contains(drawn, on.muted().Render(keyGap+idleKey+does)) {
			t.Errorf("the detail lacks a muted %q:\n%q", idleKey+does, drawn)
		}
	}
}
