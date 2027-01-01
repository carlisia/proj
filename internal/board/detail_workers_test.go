package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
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

// crewBoard returns the detail's world in 163 columns and 40 rows, which a terminal of 165 by 41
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
	m := update(detailBoard(t), tea.WindowSizeMsg{Width: 163, Height: 40})
	return detailOn(t, update(m, look), "A10")
}

// On a new board seventeen idle workers are one line of the detail, and the last message has the
// rest. With idleKey they are there by name, and the message keeps its rows.
func TestManyIdleWorkersLeaveTheMessageItsRoom(t *testing.T) {
	m := crewBoard(t, idleWorkers(17), 60)
	folded := panel(m)
	if got, want := under(folded, workersLabel), []string{"17 idle   r Reveal"}; !slices.Equal(got, want) {
		t.Errorf("at the start the detail has %q, want %q:\n%s", got, want, strings.Join(folded, "\n"))
	}
	if said, _ := saidText(t, folded); len(said) != 17 || said[16] != "Line 60 of it." {
		t.Errorf("at the start the message has %d rows:\n%s", len(said), strings.Join(folded, "\n"))
	}

	m = press(m, idleKey)
	named := panel(m)
	got := under(named, workersLabel)
	if len(got) != 10 || got[0] != "17 idle   r Hide" || !strings.HasPrefix(got[1], "o  crewmate: lane 1 ") || got[9] != "   9 more" {
		t.Errorf("with %s the detail has %q:\n%s", idleKey, got, strings.Join(named, "\n"))
	}
	if said, before := saidText(t, named); len(said) != saidRows || before != 60-saidRows {
		t.Errorf("with %s the message has %d rows after %d:\n%s", idleKey, len(said), before, strings.Join(named, "\n"))
	}
	if again := press(m, idleKey); !slices.Equal(panel(again), folded) {
		t.Errorf("after %s twice the detail is not as it was:\n%s", idleKey, strings.Join(panel(again), "\n"))
	}
}

// The idle workers come last, so a detail with no room for all can leave out every one that idleKey
// reveals. The row that counts what is left out then says how many of those are idle.
func TestTheCutCountsTheIdleWorkersThatItHides(t *testing.T) {
	var names []string
	for i := range 40 {
		names = append(names, fmt.Sprintf("lane %d", i+1))
	}
	m := crewBoard(t, append(idleWorkers(3), atWork(names...)...), 60)
	last := func(m model) string {
		rows := under(panel(m), workersLabel)
		return strings.TrimSpace(rows[len(rows)-1])
	}
	hidden, more := 0, last(m)
	if _, err := fmt.Sscanf(more, "%d more", &hidden); err != nil || more != fmt.Sprintf("%d more", hidden) {
		t.Fatalf("without the idle ones the last row is %q", more)
	}
	if got, want := last(press(m, idleKey)), fmt.Sprintf("%d more, 3 of them idle", hidden+3); got != want {
		t.Errorf("with %s the last row is %q, want %q", idleKey, got, want)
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
		"one idle":   {idleWorkers(1), []string{"1 idle   r Reveal"}, []string{"1 idle   r Hide", "o  crewmate: lane 1"}},
		"none idle":  {[]sessions.Worker{works, waits}, []string{"1 running, 1 waits", "!  sort: approve Bash: mv", "*  bind"}, []string{"1 running, 1 waits", "!  sort: approve Bash: mv", "*  bind"}},
		"among them": {append(idleWorkers(2), works, waits), []string{"1 running, 1 waits, 2 idle   r Reveal", "!  sort: approve Bash: mv", "*  bind"}, []string{"1 running, 1 waits, 2 idle   r Hide", "!  sort: approve Bash: mv", "*  bind", "o  crewmate: lane 1", "o  crewmate: lane 2"}},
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
			t.Errorf("%s: without the idle ones the detail has %q, want %q", name, got, tt.folded)
		}
		if got := rows(idleRevealed(m)); !slices.Equal(got, tt.full) {
			t.Errorf("%s: under %s the detail has %q, want %q", name, workersLabel, got, tt.full)
		}
	}
}

// Whether the idle workers show holds for every session, and through a look. On a session that
// has none the key says so and changes nothing.
func TestTheIdleWorkersOfEverySession(t *testing.T) {
	m := press(crewBoard(t, idleWorkers(3), 5), idleKey)
	other := detailOn(t, m, "AA1")
	if got := strings.Join(panel(other), "\n"); !strings.Contains(got, "o  sort the packets") || !strings.Contains(got, "1 idle   r Hide") {
		t.Errorf("the idle worker of another session is not revealed:\n%s", got)
	}
	if looked := update(other, detailLook()); !looked.revealsIdle {
		t.Error("a look hides the idle workers again")
	}
	if got := strings.Join(panel(press(other, idleKey)), "\n"); strings.Contains(got, "o  sort the packets") || !strings.Contains(got, "1 idle   r Reveal") {
		t.Errorf("%s on another session does not hide its idle worker:\n%s", idleKey, got)
	}
	for name, tab := range map[string]string{"no worker": "D1", "no session of the detail": ""} {
		on := update(m, tea.WindowSizeMsg{Width: 100, Height: 41}) // the list alone
		if tab != "" {
			on = detailOn(t, m, tab)
		}
		after := press(on, idleKey)
		if !after.revealsIdle {
			t.Errorf("%s: %s hides the idle workers of the others", name, idleKey)
		}
		if said := after.message == "this session has no idle workers"; said != (tab != "") {
			t.Errorf("%s: the footer says %q", name, after.message)
		}
	}
}

// idleKey is a small r, in the list alone: it reveals the idle workers, which a new board hides, and
// hides them again. On the projects it does nothing and says nothing, and so does the w that it was,
// in either view. No way that a terminal reports a capital R changes whether the idle workers show,
// and the small letter starts nothing.
func TestIdleKeyIsASmallR(t *testing.T) {
	var opened []project.Project
	m := crewBoard(t, idleWorkers(3), 5)
	m.opts.Open = func(p project.Project, _ bool) (string, error) {
		opened = append(opened, p)
		return "", nil
	}
	if got := under(panel(m), workersLabel); m.revealsIdle || !slices.Equal(got, []string{"3 idle   r Reveal"}) {
		t.Fatalf("a new board has %q", got)
	}
	small := tea.KeyPressMsg{Code: 'r', Text: "r"}
	on, cmd := m.Update(small)
	revealed := on.(model)
	if cmd != nil || !revealed.revealsIdle || revealed.opening != "" || revealed.aimed.key != "" || revealed.message != "" {
		t.Fatalf("r reveals the idle workers: %t; it opens %q, asks about %q and says %q", revealed.revealsIdle, revealed.opening, revealed.aimed.key, revealed.message)
	}
	if got := under(panel(revealed), workersLabel); len(got) != 4 || got[0] != "3 idle   r Hide" || !strings.HasPrefix(got[3], "o  crewmate: lane 3") {
		t.Errorf("after r the detail has %q", got)
	}
	if hidden := update(revealed, small); hidden.revealsIdle {
		t.Error("r again does not hide the idle workers")
	}
	for _, capital := range []tea.KeyPressMsg{
		{Code: 'r', Text: "R", ShiftedCode: 'R', Mod: tea.ModShift}, // a terminal that reports the letter
		{Code: 'r', Mod: tea.ModShift},                              // one that reports shift with the key
		{Code: 'R', Text: "R"},
	} {
		if update(m, capital).revealsIdle || !update(revealed, capital).revealsIdle {
			t.Errorf("%s changes whether the idle workers show", capital)
		}
	}
	was := tea.KeyPressMsg{Code: 'w', Text: "w"}
	projects := onProjects(m)
	for name, tt := range map[string]struct {
		on  model
		key tea.KeyPressMsg
	}{
		"w in the list": {m, was}, "w on the projects": {projects, was}, "r on the projects": {projects, small},
	} {
		next, cmd := tt.on.Update(tt.key)
		if after := next.(model); cmd != nil || after.revealsIdle || after.message != "" || after.opening != "" || after.current() != tt.on.current() || after.view != tt.on.view {
			t.Errorf("%s: the idle workers are revealed: %t, and the board says %q", name, after.revealsIdle, after.message)
		}
	}
	if len(opened) != 0 {
		t.Errorf("the small letters opened %v", opened)
	}
}

// A click on the count does what idleKey does. The rest of its line, and a count without idle
// workers, takes no click.
func TestAClickOnTheCountOfTheWorkers(t *testing.T) {
	m := crewBoard(t, append(idleWorkers(4), sessions.Worker{Name: "bind", State: "working"}), 60)
	y := slices.IndexFunc(panel(m), func(line string) bool { return strings.HasPrefix(line, "  "+workersLabel) })
	start := m.listWidth() + ruleWidth + detailEdge + labelColumn
	width := len("1 running, 4 idle   r Reveal")
	for x, want := range map[int]bool{start - 1: false, start: true, start + width - 1: true, start + width: false} {
		at := tea.MouseClickMsg{X: x, Y: m.headerHeight() + y, Button: tea.MouseLeft}
		if on := update(update(m, at), tea.MouseReleaseMsg(at)); on.revealsIdle != want {
			t.Errorf("a click %d columns into the count: the idle workers are revealed is %v, want %v", x-start, on.revealsIdle, want)
		}
	}
	busy := crewBoard(t, []sessions.Worker{{Name: "bind", State: "working"}}, 60)
	at := tea.MouseClickMsg{X: start, Y: busy.headerHeight() + y, Button: tea.MouseLeft}
	if on := update(update(busy, at), tea.MouseReleaseMsg(at)); on.revealsIdle || on.message != "" {
		t.Errorf("a click on a count without idle workers reveals them, or says %q", on.message)
	}
}

// The message has its heading and saidRows wherever the lines above the workers leave them, with
// the count of the workers. The buttons and the count stay in a detail too low for more.
func TestTheMessageKeepsItsRows(t *testing.T) {
	m := idleRevealed(crewBoard(t, idleWorkers(17), 60))
	width := m.detailWidth() - ruleWidth
	const over = 11 // the lines above the count of the workers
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

// An idle worker never takes the row of one that works or waits: in a detail of any height those are
// named as they are with the idle ones hidden.
func TestAnIdleWorkerTakesNoRowOfTheOthers(t *testing.T) {
	bind := sessions.Worker{Name: "bind", State: "working", Note: "page 3 of 9, with the thread that came on Friday, and then the cover and its lining"}
	press, sort := sessions.Worker{Name: "press", State: "working"}, sessions.Worker{Name: "sort", State: "blocked", Note: "approve Bash: mv"}

	low := update(idleRevealed(crewBoard(t, append(idleWorkers(1), bind, press), 60)), tea.WindowSizeMsg{Width: 163, Height: 32})
	if got := under(panel(low), workersLabel); len(got) != 3 || got[0] != "2 running, 1 idle   r Hide" || !strings.HasPrefix(got[1], "*  bind: ") || got[2] != "*  press" {
		t.Errorf("in 32 rows two that work and an idle one have %q", got)
	}

	for name, workers := range map[string][]sessions.Worker{
		"one works, one is idle":      append(idleWorkers(1), press),
		"two work, one is idle":       append(idleWorkers(1), bind, press),
		"two work, one waits, 5 idle": append(idleWorkers(5), bind, press, sort),
		"all are idle":                idleWorkers(3),
	} {
		hides := crewBoard(t, workers, 60)
		m := idleRevealed(hides)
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
	for does, on := range map[string]model{" Reveal": m, " Hide": press(m, idleKey)} {
		if drawn := detailDrawn(on, 89, 38); !strings.Contains(drawn, on.muted().Render(keyGap+idleKey+does)) {
			t.Errorf("the detail lacks a muted %q:\n%q", idleKey+does, drawn)
		}
	}
}

// A session whose workers are all idle has one line for them on a new board: how many, with the key
// that reveals them. One empty row parts that line from the last message in a detail of any height,
// and the line stays in its place while the message is scrolled.
func TestASessionWhoseWorkersAreAllIdle(t *testing.T) {
	const count = "  " + workersLabel + "   17 idle   r Reveal"
	m := crewBoard(t, idleWorkers(17), 60)
	for height := 9; height <= 60; height++ {
		detail := detailLines(m, m.detailWidth()-ruleWidth, height)
		at := slices.Index(detail, count)
		if len(detail) != height || height > 10 && at < 0 {
			t.Errorf("in %d rows the detail has %d, and the count in row %d:\n%s", height, len(detail), at, strings.Join(detail, "\n"))
			continue
		}
		if said, _ := saidText(t, detail); len(said) > 0 && (detail[at+1] != "" || !strings.HasPrefix(detail[at+2], "  "+saidHeading)) {
			t.Errorf("in %d rows the count is not one empty row over the message:\n%s", height, strings.Join(detail, "\n"))
		}
	}
	end := panel(m)
	at := slices.Index(end, count)
	up := press(press(m, moveUpKey), moveUpKey)
	scrolled := panel(up)
	if at < 0 || len(scrolled) != len(end) || scrolled[at] != count || scrolled[at+1] != "" || !strings.HasSuffix(scrolled[at+2], "41 earlier lines, 2 below") {
		t.Errorf("with the message two rows up the detail has:\n%s", strings.Join(scrolled, "\n"))
	}
	if back := press(press(up, moveDownKey), moveDownKey); !slices.Equal(panel(back), end) {
		t.Errorf("with the message down again the detail is not as it was:\n%s", strings.Join(panel(back), "\n"))
	}
}

// In the narrowest detail a count with its key is there whole up to 37 letters. A longer one is cut
// in the word after the key, never in the key or the numbers, and no line is wider than the detail.
func TestTheCountOfTheWorkersInANarrowDetail(t *testing.T) {
	crew := func(works, waits, idle int) []sessions.Worker {
		workers := idleWorkers(idle)
		for range works {
			workers = append(workers, sessions.Worker{Name: "bind", State: "working"})
		}
		for range waits {
			workers = append(workers, sessions.Worker{Name: "sort", State: "blocked"})
		}
		return workers
	}
	for want, workers := range map[string][]sessions.Worker{
		"17 idle   r Reveal":                    crew(0, 0, 17),
		"2 running, 3 wait, 17 idle   r Reveal": crew(2, 3, 17),
		"12 running, 12 wait, 17 idle   r R...": crew(12, 12, 17),
	} {
		m := update(crewBoard(t, workers, 5), tea.WindowSizeMsg{Width: minListWidth + minDetailWidth, Height: 40})
		if m.detailWidth() != minDetailWidth {
			t.Fatalf("the detail is %d wide", m.detailWidth())
		}
		if got := under(panel(m), workersLabel); len(got) == 0 || got[0] != want {
			t.Errorf("the count reads %q, want %q", got, want)
		}
		for _, on := range []model{m, press(m, idleKey)} {
			for _, line := range panel(on) {
				if lipgloss.Width(line) > minDetailWidth-ruleWidth {
					t.Errorf("a line of the detail is %d wide: %q", lipgloss.Width(line), line)
				}
			}
		}
	}
}
