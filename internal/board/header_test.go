package board

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/rex"
)

func TestFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active", "P-003 c": "waiting"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, sessionsMsg{sessions: map[string]rex.OpenSession{"s1": {State: "blocked"}, "s3": {State: "idle"}}})
	shown := func() int { return len(slices.Concat(m.cards...)) }
	if m.filter != everything || shown() != 3 {
		t.Fatalf("starts with filter %d, which shows %d", m.filter, shown())
	}

	m = press(m, stateKey)
	if m.filter != open || shown() != 2 {
		t.Fatalf("tab: filter %d shows %d", m.filter, shown())
	}
	m = press(m, "H") // moves a card while others are hidden
	if m = press(m, stateKey); m.filter != needsYou || shown() != 1 || m.selected().Name != "P-001 a" {
		t.Fatalf("skipping an empty filter: %d shows %d", m.filter, shown())
	}
	if len(m.all) != 3 {
		t.Fatalf("%d projects are left after moving a card", len(m.all))
	}
	if m = onChip(onChip(m, idle), idle); m.filter != idle || shown() != 1 || m.selected().Name != "P-003 c" {
		t.Errorf("a click on a filter, and one on it when it is lit: %d shows %d", m.filter, shown())
	}
	if m = press(m, stateKey); m.filter != everything || shown() != 3 {
		t.Errorf("after the last filter comes %d, which shows %d", m.filter, shown())
	}
	if m = press(m, stateKey); m.filter == everything {
		t.Fatal("no filter is on")
	}
	m = update(m, sessionsMsg{})
	if m.filter != everything || shown() != 3 {
		t.Errorf("a filter with nothing left stays: %d shows %d", m.filter, shown())
	}
}

// The filter of what needs the user keeps a card whose session was answered out, and goes with
// the selected card when that one needs the user no more.
func TestNeedsYouFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	at := func(first string) sessionsMsg {
		return sessionsMsg{sessions: map[string]rex.OpenSession{"s1": {State: first}, "s2": {State: "working"}, "s3": {State: string(stateCommit)}}}
	}
	m = update(m, at("blocked"))
	if m.setFilter(needsYou); m.filter != needsYou || order(m) != "c a" {
		t.Fatalf("filter %d shows %q", m.filter, order(m))
	}
	m = press(m, "g")
	if m = update(m, at("working")); m.filter != needsYou || order(m) != "c" {
		t.Errorf("after an answer: filter %d shows %q", m.filter, order(m))
	}
	gone := at("working")
	gone.sessions["s3"] = rex.OpenSession{State: "done"}
	// The selected card's commit was made, so the view goes with it to where it is now.
	if m = update(update(m, gone), gone); m.filter != idle || m.selected().Name != "P-003 c" {
		t.Errorf("with nothing left to wait for: filter %d, selected %s", m.filter, m.selected().Name)
	}
}

// When the selected card's session changes state under a filter that then no longer lets it
// through, the view goes to the filter that does, with the card still selected.
func TestViewFollowsTheSelectedCard(t *testing.T) {
	board := func() model {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{})
		for i := range m.all {
			m.all[i].Session = "s" + m.all[i].Name[4:5]
		}
		return m
	}
	at := func(first, second string) sessionsMsg {
		sessions := map[string]rex.OpenSession{"s1": {State: first, Message: "ok?"}, "s2": {State: second}, "s3": {State: "blocked"}}
		if first == "closed" {
			delete(sessions, "s1")
		}
		return sessionsMsg{sessions: sessions}
	}
	m := update(board(), at("working", "working"))
	m.setFilter(working)
	m = press(m, "j")
	if m.selected().Name != "P-001 a" {
		t.Fatalf("selected %s", m.selected().Name)
	}
	for _, step := range []struct {
		what   string
		state  string
		filter filter
		shows  string
	}{
		{"its turn is over", "done", unread, "a"},
		{"nothing changed", "done", unread, "a"},
		{"it asks", "blocked", needsYou, "c a"},
		{"it offers a commit, which the filter has too", string(stateCommit), needsYou, "c a"},
		{"it fails, which the filter has too", "error", needsYou, "c a"},
		{"it works", "working", working, "b a"},
		{"it rests", "idle", idle, "a"},
		{"Rex has no report of it, which only the open ones have", "", open, "c b a"},
		{"it works again", "working", open, "c b a"},
	} {
		if m = update(m, at(step.state, "working")); m.filter != step.filter || m.selected().Name != "P-001 a" || order(m) != step.shows {
			t.Errorf("%s: filter %d shows %q with %s selected, want filter %d and %q", step.what, m.filter, order(m), m.selected().Name, step.filter, step.shows)
		}
	}
	// No filter has a card whose session closed, so the card stays where it is, selected.
	m.setFilter(working)
	m.picked = key(m.all[0])
	if m = update(m, at("closed", "working")); m.filter != working || m.selected().Name != "P-001 a" || order(m) != "b a" {
		t.Errorf("its session closed: filter %d shows %q with %s selected", m.filter, order(m), m.selected().Name)
	}
	// It leaves with the selection, as before.
	m = press(m, "k")
	if m = update(m, at("closed", "working")); m.filter != working || order(m) != "b" {
		t.Errorf("after the selection left it: filter %d shows %q", m.filter, order(m))
	}
	// The way back to all cards keeps the card that the view followed.
	m = update(board(), at("working", "working"))
	m.setFilter(working)
	m = press(m, "j")
	m = update(m, at("done", "working"))
	if m.setFilter(everything); m.selected().Name != "P-001 a" {
		t.Errorf("back among all cards, %s is selected", m.selected().Name)
	}

	// A card that is not selected takes the view nowhere, and leaves its filter.
	m = update(board(), at("working", "working"))
	m.setFilter(working)
	if m.selected().Name != "P-002 b" {
		t.Fatalf("selected %s", m.selected().Name)
	}
	if m = update(m, at("done", "working")); m.filter != working || order(m) != "b" {
		t.Errorf("another card changed: filter %d shows %q", m.filter, order(m))
	}
	// With all cards in view there is nothing to follow.
	m = update(board(), at("working", "working"))
	m.setFilter(everything)
	m.picked = key(m.all[0])
	if m = update(m, at("done", "working")); m.filter != everything || m.selected().Name != "P-001 a" {
		t.Errorf("among all cards: filter %d, selected %s", m.filter, m.selected().Name)
	}
	// A search goes by its words, whatever the filter, and leaves the filter as it is.
	m = update(board(), at("working", "working"))
	m.setFilter(working)
	m = typed(m, "/001")
	if m = update(m, at("done", "working")); !m.finding || m.selected().Name != "P-001 a" || order(m) != "a" {
		t.Errorf("in a search: finding %v, %q shown", m.finding, order(m))
	}
	// Leaving the search with that card goes to all cards, as it did.
	if m = update(m, tea.KeyPressMsg{Code: tea.KeyEscape}); m.filter != everything || m.selected().Name != "P-001 a" {
		t.Errorf("after the search: filter %d, selected %s", m.filter, m.selected().Name)
	}
}

// A card that the user cleared stays in the filter they are in while it has other cards, and
// takes the view nowhere: they cleared it to go on with the rest. Clearing the last one takes
// the view to where the card is now, and not to all cards.
func TestClearedCardLeavesTheViewWhereItIs(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	look := sessionsMsg{sessions: map[string]rex.OpenSession{"s1": {State: "blocked", Message: "ok?"}, "s2": {State: "blocked"}}}
	m = update(m, look)
	m.setFilter(needsYou)
	m.picked = key(m.all[0])
	if m.filter != needsYou || m.selected().Name != "P-001 a" {
		t.Fatalf("filter %d, selected %s", m.filter, m.selected().Name)
	}
	m = press(m, clearKey)
	for _, what := range []string{"right after", "at the next look", "and the one after"} {
		if m.filter != needsYou || m.selected().Name != "P-001 a" || !m.looked["s1"].cleared || order(m) != "b a" {
			t.Errorf("%s: filter %d shows %q with %s selected", what, m.filter, order(m), m.selected().Name)
		}
		m = update(m, look)
	}
	// It leaves the filter with the selection, which goes on to what does need you.
	if m = update(press(m, "k"), look); m.selected().Name != "P-002 b" || order(m) != "b" {
		t.Errorf("with the other card selected: %s selected, %q shown", m.selected().Name, order(m))
	}
	// The last one that needs you: the view goes with it to what is unread.
	m = press(m, clearKey)
	for _, what := range []string{"right after", "at the next look"} {
		if m.filter != unread || m.selected().Name != "P-002 b" || order(m) != "b a" || m.count(needsYou) != 0 {
			t.Errorf("the last one cleared, %s: filter %d shows %q with %s selected", what, m.filter, order(m), m.selected().Name)
		}
		m = update(m, look)
	}
	// Taking one back there leaves the view with the other unread card.
	if m = press(m, clearKey); m.filter != unread || m.selected().Name != "P-002 b" || m.count(needsYou) != 1 {
		t.Errorf("one taken back: filter %d, %s selected, %d need you", m.filter, m.selected().Name, m.count(needsYou))
	}
	// Taking back the last unread one takes the view along, to what needs you.
	m.setFilter(unread)
	m = press(m, clearKey)
	if m.filter != needsYou || m.selected().Name != "P-001 a" || m.count(needsYou) != 2 {
		t.Errorf("the last one taken back: filter %d, %s selected, %d need you", m.filter, m.selected().Name, m.count(needsYou))
	}
}

// A filter that lets nothing through gives way to the nearest one on its left that has cards,
// and to all cards at the end. The view that follows the selected card comes first.
func TestEmptiedFilterGoesToTheOneOnItsLeft(t *testing.T) {
	board := func(on filter, states map[string]string) (model, func(states map[string]string) sessionsMsg) {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active", "P-004 d": "active"}, Options{})
		for i := range m.all {
			m.all[i].Session = "s" + m.all[i].Name[4:5]
		}
		at := func(states map[string]string) sessionsMsg {
			sessions := map[string]rex.OpenSession{}
			for session, state := range states {
				sessions[session] = rex.OpenSession{State: state, Message: "ok?"}
			}
			return sessionsMsg{sessions: sessions}
		}
		m = update(m, at(states))
		m.setFilter(on)
		return m, at
	}
	pick := func(m model, name string) model {
		for _, p := range m.all {
			if p.Name == name {
				m.picked = key(p)
			}
		}
		if m.selected().Name != name {
			t.Fatalf("selected %s, want %s", m.selected().Name, name)
		}
		return m
	}
	// One session in each state, under the filter of the one that is idle. Each step
	// closes the session of the selected card, which no filter then has, so nothing follows.
	m, at := board(idle, map[string]string{"s1": "blocked", "s2": "done", "s3": "working", "s4": "idle"})
	if m.filter != idle || m.selected().Name != "P-004 d" {
		t.Fatalf("starts with filter %d, %s selected", m.filter, m.selected().Name)
	}
	for _, step := range []struct {
		what     string
		states   map[string]string
		filter   filter
		selected string
	}{
		{"idle empties", map[string]string{"s1": "blocked", "s2": "done", "s3": "working"}, working, "P-003 c"},
		{"working empties", map[string]string{"s1": "blocked", "s2": "done"}, unread, "P-002 b"},
		{"unread empties", map[string]string{"s1": "blocked"}, needsYou, "P-001 a"},
		{"needs you empties", map[string]string{"s4": "idle"}, open, "P-004 d"},
		{"open empties", map[string]string{}, everything, "P-004 d"},
	} {
		if m = update(m, at(step.states)); m.filter != step.filter || m.selected().Name != step.selected {
			t.Errorf("%s: filter %d with %s selected, want filter %d with %s", step.what, m.filter, m.selected().Name, step.filter, step.selected)
		}
	}
	// It passes over a filter that has nothing either.
	m, at = board(idle, map[string]string{"s1": "blocked", "s4": "idle"})
	if m = update(m, at(map[string]string{"s1": "blocked"})); m.filter != needsYou || m.selected().Name != "P-001 a" {
		t.Errorf("with nothing unread or at work: filter %d with %s selected", m.filter, m.selected().Name)
	}
	// The selected card stays selected when the filter on the left has it: here one that
	// was cleared, and is unread, when the last other one that needs you is answered.
	m, at = board(needsYou, map[string]string{"s1": "blocked", "s2": "blocked", "s3": "done"})
	m = press(pick(m, "P-001 a"), clearKey)
	if m.filter != needsYou || m.selected().Name != "P-001 a" {
		t.Fatalf("cleared with another left: filter %d, %s selected", m.filter, m.selected().Name)
	}
	if m = update(m, at(map[string]string{"s1": "blocked", "s2": "working", "s3": "done"})); m.filter != open || m.selected().Name != "P-001 a" || order(m) != "c b a" {
		t.Errorf("the other one was answered: filter %d shows %q with %s selected", m.filter, order(m), m.selected().Name)
	}
	// Following the selected card comes first: it goes to where the card is, past what is unread.
	m, at = board(needsYou, map[string]string{"s1": "blocked", "s2": "done", "s3": "working"})
	if m = update(m, at(map[string]string{"s1": "working", "s2": "done", "s3": "working"})); m.filter != working || m.selected().Name != "P-001 a" {
		t.Errorf("the selected card was answered: filter %d with %s selected", m.filter, m.selected().Name)
	}
	// A filter that the user picks while it has nothing gives way the same.
	m, _ = board(working, map[string]string{"s1": "blocked", "s3": "working"})
	if m.setFilter(unread); m.filter != needsYou {
		t.Errorf("picking what is unread, with nothing unread: filter %d", m.filter)
	}
}

// A terminal too low for the header keeps the filters, on one line, where a click reaches them.
func TestLowTerminalKeepsTheFilters(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{
		Sessions: func() (map[string]rex.OpenSession, error) { return nil, nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	m = onProjects(update(m, sessionsMsg{sessions: map[string]rex.OpenSession{"s1": {State: "working"}, "s2": {State: "blocked"}, "s3": {State: "working"}}}))
	m.setFilter(needsYou)
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if len(lines) != 20 {
		t.Fatalf("rendered %d lines in 20", len(lines))
	}
	if got := strings.TrimRight(lines[0], " "); got != " SESSIONS 3   \u2502  PROJECTS 3   ! 1  + 0  * 2  o 0" {
		t.Errorf("the first line reads %q", got)
	}
	if !strings.HasPrefix(lines[1], "  BACKLOG") || !strings.Contains(lines[1], "ACTIVE") || !strings.HasSuffix(strings.TrimSpace(lines[17]), "   only ! needs you 1 (tab)") {
		t.Errorf("under the filters come the headings, and the footer names the filter:\n%s", strings.Join(lines, "\n"))
	}
	tap := func(m model, text string) model {
		t.Helper()
		before, _, found := strings.Cut(strings.Split(ansi.Strip(m.render()), "\n")[0], text)
		if !found {
			t.Fatalf("no %q among the filters", text)
		}
		return update(m, tea.MouseClickMsg{X: ansi.StringWidth(before) + 1, Y: 0, Button: tea.MouseLeft})
	}
	if m = tap(m, "* 2"); m.filter != working || len(slices.Concat(m.cards...)) != 2 {
		t.Errorf("a click on what works: filter %d, %d cards", m.filter, len(slices.Concat(m.cards...)))
	}
	if m = tap(m, "! 1"); m.filter != needsYou || len(slices.Concat(m.cards...)) != 1 {
		t.Errorf("a click on needs you: filter %d, %d cards", m.filter, len(slices.Concat(m.cards...)))
	}
	// A card is where it is drawn, under the filters.
	m = press(tap(m, "PROJECTS"), "g")
	y := slices.IndexFunc(strings.Split(ansi.Strip(m.render()), "\n"), func(line string) bool { return strings.Contains(line, "\u2502 b ") })
	x := strings.Index(strings.Split(ansi.Strip(m.render()), "\n")[y], "\u2502 b ")
	if m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); m.selected().Name != "P-002 b" {
		t.Errorf("a click on P-002 selects %s", m.selected().Name)
	}
	// On a phone the names of the views go too.
	m = update(m, tea.WindowSizeMsg{Width: 30, Height: 20})
	if got := strings.TrimRight(strings.Split(ansi.Strip(m.render()), "\n")[0], " "); got != " ! 1  + 0  * 2  o 0" {
		t.Errorf("in 30 columns the first line reads %q", got)
	}
	if m = tap(m, "* 2"); m.filter != working {
		t.Errorf("a click on working in 30 columns: filter %d", m.filter)
	}
}

func TestLimits(t *testing.T) { atHours(t, limitsInTheHeader, widestHours...) }

func limitsInTheHeader(t *testing.T) {
	const day = 24 * time.Hour
	resets := time.Now().Add(4*day + 4*time.Hour + 48*time.Minute + 30*time.Second) // 40% of the week is over
	limits := claude.Limits{At: time.Now(), Each: []claude.Limit{
		{Name: "All models", Used: 20, Resets: resets, Window: 7 * day},
		{Name: "Fable", Used: 35, Resets: resets, Window: 7 * day},
	}}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions:  func() (map[string]rex.OpenSession, error) { return nil, nil },
		Providers: []Provider{{Read: func(time.Duration) claude.Limits { return limits }}},
	})
	m.view = sessionsView
	top := func() string {
		m = update(m, sessionsMsg{limits: []claude.Limits{m.opts.Providers[0].Read(oldLimits)}})
		return strings.Join(strings.Split(ansi.Strip(m.render()), "\n")[:m.headerHeight()], "\n")
	}
	out := top()
	for i, want := range []string{
		"Week   " + usageBar(2) + " 20%  ~50% by " + resets.Format("Mon 3 PM"),
		"Fable  " + usageBar(3) + " 35%  ~87% by " + resets.Format("Mon 3 PM"),
	} {
		if line := strings.Split(out, "\n")[viewRow+i]; !strings.HasSuffix(line, "  "+want) || ansi.StringWidth(line) != 130 {
			t.Errorf("line %d does not end in %q:\n%s", viewRow+i, want, out)
		}
	}
	if strings.Contains(out, "ago") {
		t.Errorf("an age of fresh limits:\n%s", out)
	}

	limits.At = time.Now().Add(-25 * time.Minute)
	if out := top(); strings.Count(out, "25m ago   Week") != 1 {
		t.Errorf("no age in:\n%s", out)
	}
	limits.Each[1].Resets = time.Now().Add(-time.Second)
	if out := top(); strings.Contains(out, "Fable") {
		t.Errorf("after the reset of one:\n%s", out)
	}
	limits.Each[1].Resets = resets
	limits.Each = append([]claude.Limit{{Name: "5h", Used: 95, Resets: time.Now().Add(time.Hour), Window: 5 * time.Hour}}, limits.Each...)
	if lines := strings.Split(top(), "\n"); !strings.Contains(lines[0], "5h  ") || !strings.Contains(lines[1], "Week") {
		t.Errorf("the limit of 5 hours does not come first:\n%s", strings.Join(lines, "\n"))
	}
	limits.Each = append(limits.Each, limits.Each...)
	for _, width := range []int{200, 130, minMetersWidth, minMetersWidth - 1} {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		out := top()
		for line := range strings.Lines(out) {
			if ansi.StringWidth(strings.TrimSuffix(line, "\n")) > width {
				t.Errorf("wider than %d:\n%s", width, out)
			}
		}
		if got := strings.Contains(out, "%"); got != (width >= minMetersWidth) || !strings.Contains(out, " SESSIONS 0 ") {
			t.Errorf("at %d, limits %v:\n%s", width, got, out)
		}
	}
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 30})
	limits = claude.Limits{}
	if out := top(); strings.Contains(out, "%") || strings.Contains(out, "ago") || strings.Contains(out, "Week") {
		t.Errorf("without limits:\n%s", out)
	}
}

func TestOutlook(t *testing.T) {
	const day = 24 * time.Hour
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local) // a Friday
	for name, tt := range map[string]struct {
		used   int
		passed time.Duration
		words  string
		color  hue
	}{
		"will last":         {20, 2 * day, "~70% by Wed 12 PM", green},
		"will be close":     {25, 2 * day, "~87% by Wed 12 PM", yellow},
		"will run out":      {60, 3 * day, "runs out Sun 12 PM", red},
		"nearly used up":    {90, 6*day + 20*time.Hour, "~92% by 4:00 PM", red},
		"used up":           {100, 6 * day, "used up, resets Sat 12 PM", red},
		"too early to tell": {9, 12 * time.Hour, "resets Fri 12 AM", green},
		"not used":          {0, 3 * day, "resets Tue 12 PM", green},
	} {
		l := claude.Limit{Used: tt.used, Resets: now.Add(7*day - tt.passed), Window: 7 * day}
		if got := outlook(l, now); got != tt.words {
			t.Errorf("%s: %q, want %q", name, got, tt.words)
		}
		l.Resets = time.Time{}
		if got := outlook(l, now); got != "" {
			t.Errorf("%s, without a known reset: %q", name, got)
		}
		l.Resets = now.Add(7*day - tt.passed)
		if got := verdict(l, now); got != tt.color {
			t.Errorf("%s: color %v, want %v", name, got, tt.color)
		}
	}
}

func TestLimitsRefresh(t *testing.T) {
	calls := 0
	m := newModel(Options{Providers: []Provider{{Refresh: func(context.Context) error { calls++; return errors.New("signed out") }}}})
	m.providers[0].limits.Looked = time.Now()
	if m.refreshLimits() != nil {
		t.Error("new limits are refreshed")
	}
	// The numbers of the status line are new, but lack the limits of single models.
	m.providers[0].limits.At, m.providers[0].limits.Looked = time.Now(), time.Now().Add(-refreshAfter)
	cmd := m.refreshLimits()
	if cmd == nil {
		t.Fatal("old limits are not refreshed")
	}
	m.providers[0].asked = time.Time{}
	if m.refreshLimits() != nil {
		t.Error("two refreshes run at once")
	}
	m.providers[0].asked = time.Now()
	if m = update(m, cmd()); calls != 1 || m.message != "" || m.refreshLimits() != nil {
		t.Errorf("after one that failed: %d calls, message %q, or another follows at once", calls, m.message)
	}
	if m.providers[0].asked = time.Now().Add(-refreshAfter); m.refreshLimits() == nil {
		t.Error("no other try follows later")
	}
}

// The categories are three lines under the filters, and the headings two under the categories.
func TestTheCategoriesStandApartFromTheFilters(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "b"), "personal/P-001 a", "work/P-001 b")
	m = update(m, m.loadSessions()())
	for _, width := range []int{60, 100, 130} {
		for height := minHeight; height <= 50; height++ {
			m = onProjects(update(m, tea.WindowSizeMsg{Width: width, Height: height}))
			lines := strings.Split(ansi.Strip(m.render()), "\n")
			at := categoryRow
			if closer(lines[at]) != "All 2  personal 1  work 1" || at != 4 || !strings.HasPrefix(lines[at], "  All") || !strings.HasSuffix(viewsText(m), "  o 2") || !strings.HasPrefix(lines[6], "  BACKLOG ") || m.headerHeight() != 6 {
				t.Errorf("%dx%d has the categories on line %d:\n%s", width, height, at, strings.Join(lines[:m.headerHeight()], "\n"))
			}
			if on := onChip(m, idle); on.filter != idle {
				t.Errorf("%dx%d: a click on a filter misses it", width, height)
			}
		}
	}
}
