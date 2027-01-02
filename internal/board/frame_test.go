package board

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

func TestOpen(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if m = press(m, "R"); m.choice == nil || !m.choice.Fresh || m.choice.Project.Name != "P-001 a" {
		t.Errorf("without Open: choice = %+v", m.choice)
	}

	fail := errors.New("no\nsession")
	m, _ = newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Once: true,
		Open: func(project.Project, bool) (string, error) { return "", fail },
	})
	m, cmd := m.press("enter")
	next, quit := m.Update(cmd())
	if m = next.(model); m.message != "no session" || !m.failed || quit != nil || m.choice != nil {
		t.Errorf("failed Open: message %q, quit %v", m.message, quit != nil)
	}
	if _, quit = m.Update(openedMsg{text: "opened"}); quit == nil {
		t.Error("Once: the board stays after a successful Open")
	}
}

func TestRenderFitsTheTerminal(t *testing.T) {
	statuses := map[string]string{"P-100 a-very-long-title-without-any-spaces-that-keeps-going-on-and-on-and-on": "active"}
	for i := range 25 {
		statuses[fmt.Sprintf("P-%03d no%03d is a project with a title of average length", i+1, i+1)] = "active"
	}
	m, _ := newBoard(t, statuses, Options{})
	m.meet(map[string]sessions.OpenSession{}, nil)
	for _, size := range [][2]int{{200, 50}, {120, 30}, {80, 24}, {30, 12}, {20, 8}} {
		m = update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for range 26 {
			out := ansi.Strip(m.render())
			if w, h := lipgloss.Size(out); w > size[0] || h > size[1] {
				t.Fatalf("%v: rendered %dx%d", size, w, h)
			}
			if at := strings.Split(out, "\n"); !slices.ContainsFunc(at[m.headerHeight():m.headerHeight()+m.bodyHeight()], func(line string) bool {
				_, title, _ := strings.Cut(m.selected().Name, " ")
				return strings.Contains(line, title[:min(len(title), size[0]-10, 12)])
			}) {
				t.Fatalf("%v: selected card %s is not visible:\n%s", size, m.selected().Name, out)
			}
			m = press(m, "j")
		}
		m = press(m, "g")
	}
}

func TestPlainQuestionNeedsYou(t *testing.T) {
	for state, want := range map[string]string{
		"done": "blocked", "idle": "blocked", "working": "working", "error": "error",
	} {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Sessions: func() (map[string]sessions.OpenSession, error) {
				return map[string]sessions.OpenSession{"s1": {State: state}}, nil
			},
			Activity: func(string) claude.Activity {
				return claude.Activity{Text: "Want the rest?", Asks: true}
			},
		})
		m.all[0].Session = "s1"
		m.place(m.all)
		m = update(m, m.loadSessions()())
		if got := string(m.looked["s1"].state); got != want {
			t.Errorf("%s: got %q, want %q", state, got, want)
		}
		if shown := strings.Contains(m.render(), "Want the rest?"); want == "blocked" && !shown {
			t.Errorf("%s: the question is not on the card", state)
		}
	}
}

func TestCommitReady(t *testing.T) {
	said := claude.Activity{Text: "All five fixes are in.", Commit: claude.Commit{Title: "fix: Say why"}}
	for state, want := range map[string]string{
		"done": string(stateCommit), "idle": string(stateCommit), "": string(stateCommit), "working": "working", "blocked": "blocked",
	} {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Sessions: func() (map[string]sessions.OpenSession, error) {
				return map[string]sessions.OpenSession{"s1": {State: state}}, nil
			},
			Activity: func(string) claude.Activity { return said },
		})
		m.all[0].Session = "s1"
		m.place(m.all)
		m = update(m, m.loadSessions()())
		if got := string(m.looked["s1"].state); got != want {
			t.Errorf("%q: got %q, want %q", state, got, want)
		}
	}

	made := false
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {State: "done"}}, nil
		},
		Activity:  func(string) claude.Activity { return said },
		Committed: func(c claude.Commit) bool { return made && c.Title == said.Commit.Title },
	})
	m.all[0].Session = "s1"
	m.place(m.all)
	if m = update(m, m.loadSessions()()); m.looked["s1"].state != stateCommit {
		t.Errorf("before the commit: state %q", m.looked["s1"].state)
	}
	made = true
	if m = update(m, m.loadSessions()()); m.looked["s1"].state != "idle" {
		t.Errorf("after the commit: state %q", m.looked["s1"].state)
	}

	opened := false
	asks := said
	asks.Asks = true
	m, _ = newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {State: "done"}, "s2": {State: "done"}}, nil
		},
		Activity: func(session string) claude.Activity {
			return map[string]claude.Activity{"s1": said, "s2": asks}[session]
		},
		Open: func(project.Project, bool) (string, error) { opened = true; return "", nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m.place(m.all)
	m = update(m, m.loadSessions()())
	if got := m.looked["s2"].state; got != stateCommit {
		t.Errorf("a question with a commit: state %q", got)
	}
	if n := m.count(needsYou); n != 2 {
		t.Errorf("%d cards need the user, want 2", n)
	}
	m = press(m, "g")
	for _, want := range []string{"P-002 b", "P-001 a"} {
		if m = press(m, "n"); m.selected().Name != want {
			t.Errorf("n selects %s, want %s", m.selected().Name, want)
		}
	}
	m = onProjects(m)
	out := ansi.Strip(m.render())
	for _, want := range []string{"$ commit ready", " SESSIONS 2 ", "fix: Say why", " ! 2 ", commitButton} {
		if !strings.Contains(out, want) {
			t.Errorf("the board lacks %q:\n%s", want, out)
		}
	}
	for y, line := range strings.Split(out, "\n") {
		if x := strings.Index(line, commitButton); x >= 0 {
			click := tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft}
			if _, cmd := update(m, click).Update(tea.MouseReleaseMsg(click)); cmd != nil {
				cmd()
			}
		}
	}
	if !opened {
		t.Error("the button did not open the project")
	}
}

// A message that gives a commit to make and asks something shows the commit until it is made,
// and then what it asks. Each is one thing that needs the user, with a notice of its own.
func TestCommitGoesBeforeTheQuestion(t *testing.T) {
	const title, question = "feat: Dig the bed", "Shall I plant the roses?"
	state, made, did := "working", false, claude.Activity{}
	var notices []string
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {State: state, Label: "B1 - P-001 a"}}, nil
		},
		Activity:  func(string) claude.Activity { return did },
		Committed: func(claude.Commit) bool { return made },
		Notify: func(n Notice) error {
			notices = append(notices, fmt.Sprintf("%s: %s, %d", n.State, n.Text, n.Count))
			return nil
		},
	})
	m.all[0].Session = "s1"
	m.place(m.all)
	look := func() {
		found := m.loadSessions()().(sessionsMsg)
		m.meet(found.sessions, found.did)
		if cmd := m.notify(); cmd != nil {
			cmd()
		}
		m = update(m, found)
	}
	look()
	state = "done"
	did = claude.Activity{Text: question, Asks: true, Commit: claude.Commit{Title: title}, Said: []string{
		"The bed is dug.", "", question, "", "```", "git commit -m '" + title + "'", "```",
	}}
	for _, step := range []struct {
		made          bool
		state         string
		needs         int // once c is pressed, for the question that a commit leaves
		detail, never string
	}{
		{false, "$ commit ready", 1, "  " + title, answerButton},
		{true, "! asks", 0, "  " + question, commitButton},
	} {
		made = step.made
		look()
		detail := detailText(m)
		if lacks := inOrder(detail, step.state, step.detail, saidHeading, question); lacks != "" || strings.Contains(strings.Join(detail, "\n"), step.never) {
			t.Errorf("made %v: the detail lacks %q, or has %q:\n%s", made, lacks, step.never, strings.Join(detail, "\n"))
		}
		if n := m.countOpen(needsYou); n != 1 {
			t.Errorf("made %v: %d sessions need the user, want 1", made, n)
		}
		cleared := press(m, clearKey)
		if n := cleared.countOpen(needsYou); n != step.needs {
			t.Errorf("made %v: %d sessions need the user after %s, want %d", made, n, clearKey, step.needs)
		}
		if step.needs > 0 {
			cleared = press(cleared, clearKey) // the question, which the commit leaves
		}
		press(cleared, clearKey) // takes it all back
	}
	if want := []string{"commit ready: " + title + ", 1", "needs you: " + question + ", 1"}; !slices.Equal(notices, want) {
		t.Errorf("notices %q, want %q", notices, want)
	}

	// With nothing to tell whether the commit is made, it stays until the next turn.
	m.opts.Committed = nil
	if look(); m.looked["s1"].state != stateCommit {
		t.Errorf("with no way to tell: state %q", m.looked["s1"].state)
	}
	did.Commit = claude.Commit{}
	if look(); m.looked["s1"].state != stateAsks {
		t.Errorf("after a turn that only asks: state %q", m.looked["s1"].state)
	}
}

// A commit whose command gives no title is shown by a line of the message, on the row, on the card,
// in the detail and in the notice. What tells whether it is made still gets a commit without a title.
func TestCommitWithoutATitle(t *testing.T) {
	const said = "Both parts are ready to commit."
	state, notice, titles := "working", Notice{}, []string{}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {State: state, Label: "B1 - P-001 a"}}, nil
		},
		Activity: func(string) claude.Activity {
			return claude.Activity{Text: said, Commit: claude.Commit{Title: claude.Untitled}, Said: []string{said, "", "```", "git commit", "```"}}
		},
		Committed: func(c claude.Commit) bool { titles = append(titles, c.Title); return false },
		Notify:    func(n Notice) error { notice = n; return nil },
	})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, m.loadSessions()())
	state = "done"
	found := m.loadSessions()().(sessionsMsg)
	m.meet(found.sessions, found.did)
	if cmd := m.notify(); cmd != nil {
		cmd()
	}
	m = update(m, found)
	if want := (Notice{ID: notice.ID, Name: "P-001 a", State: "commit ready", Text: said, Count: 1}); notice != want {
		t.Errorf("the notice is %+v, want %+v", notice, want)
	}
	if row := listText(m); !strings.Contains(row, "$ commit ready  "+said) {
		t.Errorf("the row lacks %q:\n%s", said, row)
	}
	if lacks := inOrder(detailText(m), "$ commit ready", commitButton, said, saidHeading); lacks != "" {
		t.Errorf("the detail lacks %q:\n%s", lacks, strings.Join(detailText(m), "\n"))
	}
	if card := ansi.Strip(onProjects(m).render()); !strings.Contains(card, said) || strings.Contains(card, claude.Untitled) {
		t.Errorf("the card:\n%s", card)
	}
	if len(titles) == 0 || slices.ContainsFunc(titles, func(title string) bool { return title != claude.Untitled }) {
		t.Errorf("the titles to look for are %q", titles)
	}
}

// The projects have a card for each project and nothing else. A session that belongs to no
// project is in the list of the sessions alone, until a project takes it.
func TestProjectsHaveOnlyProjects(t *testing.T) {
	var opened project.Project
	open := map[string]sessions.OpenSession{
		"s1": {State: "done"},
		"s2": {State: "blocked", Label: "A2 - Fix the login", Message: "approve Bash: ls"},
		"s3": {State: "working"},
	}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "backlog"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return open, nil },
		Open:     func(p project.Project, _ bool) (string, error) { opened = p; return "", nil },
	})
	m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return p.Name == "P-001 a" })].Session = "s1"
	m = update(m, sessionsMsg{sessions: open})
	// The list has the three sessions, and the one of no project that needs the user first.
	if m.view != sessionsView || len(m.rows) != 3 || m.selected().Session != "s2" {
		t.Fatalf("the board opens on view %d with %d rows and %+v selected", m.view, len(m.rows), m.selected())
	}
	if m = press(m, "R"); m.message != "only a project can start fresh" {
		t.Errorf("R on a session of no project: %q", m.message)
	}
	// It has no card to move, and the board says how it gets one.
	for _, k := range []string{"H", "L"} {
		if m = press(m, k); m.selected().Session != "s2" || !strings.Contains(m.message, "proj record NUMBER") {
			t.Errorf("%s: %+v selected, and %q does not say how to link the session", k, m.selected(), m.message)
		}
	}
	if on := press(m, "j", "j", "H"); on.selected().Session != "s1" || on.message != "only projects move, on their own view; "+viewKey+" shows it" {
		t.Errorf("H on the session of a project: %+v selected, message %q", on.selected(), on.message)
	}
	_, cmd := m.press("enter")
	if cmd(); opened.Session != "s2" {
		t.Errorf("enter opens %+v", opened)
	}

	// The projects keep the card they had selected: that session has none.
	m = onProjects(m)
	if got := order(m); got != "a" || len(slices.Concat(m.cards...)) != 2 || m.selected().Name != "P-001 a" {
		t.Fatalf("the projects have %d cards, %q in the selected column", len(slices.Concat(m.cards...)), got)
	}
	out := ansi.Strip(m.render())
	for _, want := range []string{"SESSIONS 3  ! 1  * 1  + 1  o 0  \u2502  PROJECTS 2  ! 0  * 0  + 1  o 0", "+ unread"} {
		if !strings.Contains(viewsText(m)+out, want) {
			t.Errorf("the projects lack %q:\n%s", want, out)
		}
	}
	for _, not := range []string{"Fix the login", "approve Bash: ls", "Claude session", "? unknown"} {
		if strings.Contains(out, not) {
			t.Errorf("the projects have %q:\n%s", not, out)
		}
	}
	// The columns are those of the statuses, right under the pills of the header.
	lines := strings.Split(out, "\n")
	if heads := lines[m.headerHeight()]; !strings.HasPrefix(heads, "  UNSORTED 0     BACKLOG 1") || m.headerHeight() != viewRow+2 {
		t.Errorf("under the header come %q and %q", lines[m.headerHeight()-1], heads)
	}
	if w, h := lipgloss.Size(out); w > m.width || h != m.height {
		t.Errorf("rendered %dx%d in %dx%d", w, h, m.width, m.height)
	}
	// The filters go by the cards, and so pass by what only such a session is.
	if m = press(m, stateKey); m.filter != unread {
		t.Errorf("the filter after all cards is %d", m.filter)
	}
	if m = press(m, stateKey); m.filter != everything {
		t.Errorf("the filter after that of what is unread is %d", m.filter)
	}
	// The board still counts that session, and reports it to its tab.
	if m.countOpen(needsYou) != 1 || len(m.sessions) != 3 || !strings.Contains(m.statusReport(), "state=blocked") {
		t.Errorf("%d of %d sessions need you, and the board reports %q", m.countOpen(needsYou), len(m.sessions), m.statusReport())
	}
	// A card still moves, also to the first column.
	m = press(m, "H", "H", "H", "H")
	if m.column != unsorted || m.selected().Name != "P-001 a" {
		t.Errorf("a project moved left ends in column %d", m.column)
	}

	// A project that takes the session has it on its card.
	m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return p.Name == "P-002 b" })].Session = "s2"
	m = update(m, sessionsMsg{sessions: open})
	if out := ansi.Strip(m.render()); !strings.Contains(out, "A2") || !strings.Contains(out, "approve Bash: ls") || m.count(needsYou) != 1 {
		t.Errorf("the card of the project that took the session, of %d that need you:\n%s", m.count(needsYou), out)
	}
	if m = update(m, sessionsMsg{}); len(m.rows) != 0 || len(slices.Concat(m.cards...)) != 2 {
		t.Errorf("with the sessions closed there are %d rows and %d cards", len(m.rows), len(slices.Concat(m.cards...)))
	}
}

// A board opens on the list of its sessions, on the first of them: one that needs the user,
// or an unread one, one at work, one at rest. With none open it opens on the projects. So
// does a board that floats, which closes when it opens one and is a new one at the next call.
func TestOpensOnTheSessions(t *testing.T) {
	since := time.Now().Add(-time.Hour)
	opts := func(file string, once bool) Options {
		return Options{
			SeenFile: file, Once: once,
			Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
			Open:     func(project.Project, bool) (string, error) { return "", nil },
		}
	}
	board := func(file string, once bool) model {
		m, _ := newBoard(t, map[string]string{
			"P-001 a": "active", "P-002 b": "active", "P-003 c": "active", "P-004 d": "backlog", "P-005 e": "backlog", "P-006 f": "done",
		}, opts(file, once))
		for i := range m.all {
			if n := m.all[i].Name[4:5]; n != "6" {
				m.all[i].Session = "s" + n
			}
		}
		return m
	}
	// Five open sessions at rest, but for those in the states given.
	at := func(states map[string]sessions.OpenSession) sessionsMsg {
		open := map[string]sessions.OpenSession{}
		for _, session := range []string{"s1", "s2", "s3", "s4", "s5"} {
			open[session] = sessions.OpenSession{State: "idle", Since: since}
		}
		maps.Copy(open, states)
		return sessionsMsg{sessions: open}
	}
	shown := func(m model) int { return len(slices.Concat(m.cards...)) }
	// enter opens what is selected, and tells whether the board closes.
	enter := func(m model) (model, bool) {
		m, cmd := m.press("enter")
		next, quit := m.Update(cmd())
		return next.(model), quit != nil
	}
	// up reports whether a board has the list of the sessions up with a session selected, and
	// all cards in its projects.
	up := func(m model, selected string) bool {
		return m.view == sessionsView && m.selected() != nil && m.selected().Name == selected && m.filter == everything && shown(m) == 6
	}

	for _, step := range []struct {
		what   string
		states map[string]string // of the sessions that are not at rest
		want   string
	}{
		{"one of each", map[string]string{"s4": "blocked", "s3": "done", "s2": "working"}, "P-004 d"},
		{"one to commit", map[string]string{"s4": string(stateCommit), "s3": "done", "s2": "working"}, "P-004 d"},
		{"one that failed", map[string]string{"s4": "error", "s3": "done", "s2": "working"}, "P-004 d"},
		{"none needs you", map[string]string{"s3": "done", "s2": "working"}, "P-002 b"},
		{"none is at work", map[string]string{"s3": "done"}, "P-003 c"},
		{"all are at rest", nil, "P-001 a"},
	} {
		states := map[string]sessions.OpenSession{}
		for session, state := range step.states {
			states[session] = sessions.OpenSession{State: state, Since: since}
		}
		look := at(states)
		if m := update(board("", false), look); !up(m, step.want) {
			t.Errorf("%s: opens on view %d with %+v selected, and %d cards under filter %d", step.what, m.view, m.selected(), shown(m), m.filter)
		}
		// The projects may come after the sessions.
		m := update(newModel(opts("", false)), tea.WindowSizeMsg{Width: 130, Height: 30})
		if m = update(update(m, look), projectsMsg{projects: board("", false).all}); !up(m, step.want) {
			t.Errorf("%s, projects last: opens on view %d with %+v selected", step.what, m.view, m.selected())
		}
	}

	// Without a session there is no list to come up on, and one that opens later leaves the
	// view where it is. So does a look that comes after the user pressed a key.
	busy := at(map[string]sessions.OpenSession{"s2": {State: "blocked", Since: since}})
	m := update(board("", false), sessionsMsg{sessions: map[string]sessions.OpenSession{}})
	if m.view != projectsView || m.filter != everything || shown(m) != 6 {
		t.Errorf("no session open: opens on view %d with %d cards under filter %d", m.view, shown(m), m.filter)
	}
	if m = update(m, busy); m.view != projectsView || m.filter != everything {
		t.Errorf("a session that opens later puts view %d up, under filter %d", m.view, m.filter)
	}
	if m = update(update(board("", false), tea.KeyPressMsg{Code: 'j', Text: "j"}), busy); m.view != projectsView {
		t.Errorf("after a key press the first look puts view %d up", m.view)
	}
	m = press(update(board("", false), busy), viewKey)
	if m = update(m, busy); m.view != projectsView || m.selected().Name != "P-002 b" {
		t.Errorf("the next look puts view %d up, with %s selected", m.view, m.selected().Name)
	}
	// A board that cannot look at the sessions has its projects alone.
	bare, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	bare.all[0].Session = "s1"
	if bare = update(bare, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "blocked"}}}); bare.view != projectsView || bare.filter != everything {
		t.Errorf("a board without a look at the sessions opens on view %d, under filter %d", bare.view, bare.filter)
	}

	// The board that floats opens on the unread session, and closes when it opens it. The next
	// one is a new board, which finds that session at rest with the other four.
	look := func(tabUp bool) sessionsMsg {
		return at(map[string]sessions.OpenSession{"s3": {State: "done", Since: since, Active: tabUp}})
	}
	file := filepath.Join(t.TempDir(), "seen.json")
	m = update(board(file, true), look(false))
	if out := ansi.Strip(m.render()); !up(m, "P-003 c") || !strings.Contains(viewsText(m), "  * 0  + 1  o 4  \u2502") {
		t.Fatalf("one unread: view %d with %+v selected:\n%s", m.view, m.selected(), out)
	}
	if _, closed := enter(m); !closed {
		t.Fatal("Once: the board stays after it opened the session")
	}
	m = update(board(file, true), look(true))
	if out := ansi.Strip(m.render()); !up(m, "P-001 a") || !strings.Contains(viewsText(m), "  * 0  + 0  o 5  \u2502") {
		t.Errorf("a new board after the session was opened: view %d with %+v selected:\n%s", m.view, m.selected(), out)
	}
	// A board that stays keeps the session selected, among those at rest.
	m, closed := enter(update(board(filepath.Join(t.TempDir(), "seen.json"), false), look(false)))
	if m = update(m, look(true)); closed || !up(m, "P-003 c") || !strings.Contains(viewsText(m), "  * 0  + 0  o 5  \u2502") {
		t.Errorf("a board that stays: closed %v, view %d, %+v selected:\n%s", closed, m.view, m.selected(), ansi.Strip(m.render()))
	}
}

func TestFind(t *testing.T) {
	opened := ""
	m, _ := newBoard(t, map[string]string{
		"P-002 Two gardens": "", "P-012 Rust 2 notes": "backlog", "P-020 Garden shed": "active", "P-021 Bread": "active",
	}, Options{Open: func(p project.Project, _ bool) (string, error) { opened = p.Name; return "", nil }})
	m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return p.Name == "P-021 Bread" })].Session = "s"
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s": {State: "working"}}})
	if m.setFilter(working); len(slices.Concat(m.cards...)) != 1 {
		t.Fatal("the session at work is not alone under its filter")
	}
	for query, want := range map[string]string{
		"2": "P-002 Two gardens", "12": "P-012 Rust 2 notes", "GARDEN": "P-002 Two gardens",
		"garden shed": "P-020 Garden shed", "p-020": "P-020 Garden shed", "21": "P-021 Bread",
	} {
		on := typed(m, "/"+query)
		if p := on.selected(); p == nil || p.Name != want {
			t.Errorf("%q finds %v, want %s", query, p, want)
			continue
		}
		_, cmd := on.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd(); opened != want {
			t.Errorf("%q opens %s", query, opened)
		}
	}
	m = typed(m, "/gardenq")
	if out := ansi.Strip(m.render()); !strings.Contains(out, "no match") {
		t.Errorf("no word of a query without a match:\n%s", out)
	}
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Error("enter opens something without a match")
	}
	m = update(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	m = update(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.finding || m.selected().Name != "P-002 Two gardens" || len(slices.Concat(m.cards...)) != 4 {
		t.Errorf("after esc: finding %v, selected %s", m.finding, m.selected().Name)
	}
}

func TestFooterNamesThePickedCard(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m = update(m, tea.WindowSizeMsg{Width: 92, Height: 30})
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if len(lines) != 30 {
		t.Fatalf("rendered %d lines in 30", len(lines))
	}
	if floorLine := lines[26]; floorLine != strings.Repeat(floor, 48)+" ! needs you  * working  + unread  o idle "+floor+floor {
		t.Errorf("the line above the footer is %q, want a line across, with the marks", floorLine)
	}
	if strings.TrimRight(lines[27], " ") != "P-001 a   no session, enter starts one" {
		t.Errorf("the selection reads %q", lines[27])
	}
	if lines[28] != "" {
		t.Errorf("the line between the selection and the keys reads %q, want it empty", lines[28])
	}
	if !strings.HasPrefix(lines[29], "hjkl gG select"+keyGap+"enter open") {
		t.Errorf("the keys read %q", lines[29])
	}
}

func TestTellsTheTerminalWhenSomethingNeedsYou(t *testing.T) {
	open := map[string]sessions.OpenSession{"s1": {State: "working"}}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return open, nil },
	})
	m.all[0].Session = "s1"
	m = update(m, sessionsMsg{sessions: open})
	if m.reported != "\x1b]7501;state=idle:app=proj\x1b\\" {
		t.Errorf("at work, the board reports %q", m.reported)
	}
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "blocked"}}})
	want := "\x1b]7501;state=blocked:kind=question:app=proj:msg=" + base64.StdEncoding.EncodeToString([]byte("1 need you")) + "\x1b\\"
	if m.reported != want {
		t.Errorf("with a session that needs you, the board reports %q", m.reported)
	}
	if m = update(m, sessionsMsg{sessions: open}); m.reported != "\x1b]7501;state=idle:app=proj\x1b\\" {
		t.Errorf("at work again, the board reports %q", m.reported)
	}

	// Without Rex there are no sessions to look at, and nothing to report.
	plain, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if plain.reported != "" {
		t.Errorf("without sessions, the board reports %q", plain.reported)
	}
}

func TestNotifiesWhenASessionStartsToNeedYou(t *testing.T) {
	var got []Notice
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
		Notify:   func(n Notice) error { got = append(got, n); return nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	// send gives the board a look at the sessions, and runs the notices it then asks for.
	send := func(states map[string]string) {
		open := map[string]sessions.OpenSession{}
		for session, state := range states {
			open[session] = sessions.OpenSession{State: state, Message: "approve Bash: ls"}
		}
		m.meet(open, nil)
		got = nil
		cmd := m.notify()
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				m = update(m, c())
			}
		default:
			m = update(m, msg)
		}
	}

	// What needs you when the board comes up is on the board, and gets no notice.
	if send(map[string]string{"s1": "blocked", "s2": "working"}); len(got) != 0 {
		t.Fatalf("at the start: %+v", got)
	}
	send(map[string]string{"s1": "blocked", "s2": "blocked"})
	want := Notice{Name: "P-002 b", State: "needs you", Text: "approve Bash: ls", Count: 2}
	if len(got) == 1 {
		want.ID = got[0].ID
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("a second session needs you: %+v, want %+v", got, want)
	}
	// One notice for each time, and none when a session stops needing you.
	if send(map[string]string{"s1": "blocked", "s2": "blocked"}); len(got) != 0 {
		t.Errorf("nothing changed: %+v", got)
	}
	if send(map[string]string{"s1": "working", "s2": "blocked"}); len(got) != 0 {
		t.Errorf("one was answered: %+v", got)
	}
	if send(map[string]string{"s1": "blocked", "s2": "blocked"}); len(got) != 1 || got[0].Name != "P-001 a" {
		t.Errorf("it needs you again: %+v", got)
	}
}

// A session whose tab is in front gets no notice: the user looks at it. It gets one when it
// leaves the front and still needs them.
func TestNoNoticeForTheTabInFront(t *testing.T) {
	var got []string
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
		Notify:   func(n Notice) error { got = append(got, fmt.Sprintf("%s %d", n.Name, n.Count)); return nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	// look gives the board the sessions, and returns the notices that it then gives.
	look := func(s1, s2 sessions.OpenSession) []string {
		m.meet(map[string]sessions.OpenSession{"s1": s1, "s2": s2}, nil)
		got = nil
		if cmd := m.notify(); cmd != nil {
			switch msg := cmd().(type) {
			case tea.BatchMsg:
				for _, c := range msg {
					m = update(m, c())
				}
			default:
				m = update(m, msg)
			}
		}
		slices.Sort(got)
		return got
	}
	works, asks := sessions.OpenSession{State: "working"}, sessions.OpenSession{State: "blocked"}
	front := sessions.OpenSession{State: "blocked", Active: true, Front: true}
	// A tab that is up in a session that no app shows is not in front.
	unwatched := sessions.OpenSession{State: "blocked", Active: true}
	for _, step := range []struct {
		what   string
		s1, s2 sessions.OpenSession
		want   []string
	}{
		{"the board comes up", works, works, nil},
		{"it asks in front of the user", front, works, nil},
		{"and still does", front, works, nil},
		{"another one asks behind it", front, asks, []string{"P-002 b 2"}},
		{"the user leaves the first", asks, asks, []string{"P-001 a 2"}},
		{"and comes back", front, asks, nil},
		{"and leaves again", asks, asks, nil},
		{"both are answered", works, works, nil},
		{"one asks where no app looks", unwatched, works, []string{"P-001 a 1"}},
		{"it fails in front", sessions.OpenSession{State: "error", Front: true}, works, nil},
		{"and offers a commit there", sessions.OpenSession{State: string(stateCommit), Front: true}, works, nil},
		{"which it then leaves", sessions.OpenSession{State: string(stateCommit)}, works, []string{"P-001 a 1"}},
	} {
		if got := look(step.s1, step.s2); !slices.Equal(got, step.want) {
			t.Errorf("%s: notices %v, want %v", step.what, got, step.want)
		}
	}
}

func TestHelpFits(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	for _, width := range []int{130, 92, 60, 30} {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		if help := m.help(); lipgloss.Width(help) > width || !strings.Contains(help, "enter open") || !strings.HasSuffix(help, "q quit   ? keys") {
			t.Errorf("width %d: %q", width, help)
		}
	}
}

// helpBoards returns a board on each of its two views, with a session selected that waits for
// the user, and with two categories.
func helpBoards(t *testing.T) map[string]model {
	t.Helper()
	list, _ := listBoard(t)
	projects, _ := filedBoard(t, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
	}, "personal/P-001 a", "work/P-001 b")
	for i := range projects.all {
		projects.all[i].Session = "s1"
	}
	projects = onProjects(update(projects, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "blocked", Message: "ok?"}}}))
	return map[string]model{"sessions": list, "projects": projects}
}

// lastKeys is how the help line ends in a width.
func lastKeys(width int) string {
	if all := "q quit   ? keys"; width >= len(all) {
		return all
	}
	return "q quit"
}

// helpLine returns the help line as it is on screen.
func helpLine(m model) string {
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	return lines[len(lines)-1]
}

// The keys of the view end at the board's right edge, and those of the selection start at
// its left. Where there is no room for all of them, some go, and quit is the last to, after
// the key of the listing.
func TestHelpLineHasTheKeysOfTheViewOnTheRight(t *testing.T) {
	boards := helpBoards(t)
	for _, tt := range []struct {
		view        string
		width       int
		left, right string
	}{
		{"sessions", 150, "jk gG select     enter open   R fresh   / search   n needs you   c clear", "tab group   p projects   q quit   ? keys"},
		{"sessions", 116, "jk gG select     enter open   R fresh   / search   n needs you   c clear", "tab group   p projects   q quit   ? keys"},
		{"sessions", 115, "jk gG select     enter open   / search   n needs you   c clear", "tab group   p projects   q quit   ? keys"},
		{"sessions", 88, "enter open   / search   n needs you   c clear", "tab group   p projects   q quit   ? keys"},
		{"sessions", 80, "enter open   / search   n needs you   c clear", "p projects   q quit   ? keys"},
		{"sessions", 70, "enter open   / search   n needs you   c clear", "q quit   ? keys"},
		{"sessions", 52, "enter open   n needs you   c clear", "q quit   ? keys"},
		{"sessions", 30, "enter open", "q quit   ? keys"},
		{"sessions", 27, "", "q quit   ? keys"},
		{"sessions", 14, "", "q quit"},
		{"projects", 190, "hjkl gG select   enter open   R fresh   / search   n needs you   c clear   f category   HL move   m move to   x archive", "tab filter   p sessions   q quit   ? keys"},
		{"projects", 129, "hjkl gG select   enter open   R fresh   / search   n needs you   c clear   f category", "tab filter   p sessions   q quit   ? keys"},
		{"projects", 116, "hjkl gG select   enter open   R fresh   / search   n needs you   c clear", "tab filter   p sessions   q quit   ? keys"},
		{"projects", 115, "hjkl gG select   enter open   / search   n needs you   c clear", "tab filter   p sessions   q quit   ? keys"},
		{"projects", 91, "enter open   / search   n needs you   c clear", "tab filter   p sessions   q quit   ? keys"},
		{"projects", 80, "enter open   / search   n needs you   c clear", "p sessions   q quit   ? keys"},
		{"projects", 52, "enter open   n needs you   c clear", "q quit   ? keys"},
		{"projects", 30, "enter open", "q quit   ? keys"},
		{"projects", 27, "", "q quit   ? keys"},
		{"projects", 14, "", "q quit"},
	} {
		m := update(boards[tt.view], tea.WindowSizeMsg{Width: tt.width, Height: 30})
		want := tt.left + strings.Repeat(" ", tt.width-len(tt.left)-len(tt.right)) + tt.right
		if got := helpLine(m); got != want {
			t.Errorf("the keys of the %s in %d columns:\n%q, want\n%q", tt.view, tt.width, got, want)
		}
	}
}

// The first five keys are in the same columns in both views, whatever the width, the selected
// session and the categories, and a width that has no room for one has it in neither.
func TestTheFirstKeysHaveTheirPlaceInBothViews(t *testing.T) {
	t.Parallel()
	boards := helpBoards(t)
	boards["sessions, cleared"] = press(boards["sessions"], clearKey)
	boards["sessions, nothing to clear"] = press(boards["sessions"], lastKey)
	boards["projects, cleared"] = press(boards["projects"], clearKey)
	idle := update(boards["projects"], sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "idle"}}})
	boards["projects, nothing to clear"] = idle
	one, _ := filedBoard(t, openIn("a"), "P-001 a")
	boards["projects of no category"] = onProjects(update(one, one.loadSessions()()))
	// places has the column of each of the five, by the text of the key.
	places := func(m model) string {
		var at []string
		line := helpLine(m)
		for _, key := range []string{" gG select", "enter open", "R fresh", "/ search", "n needs you"} {
			x := strings.Index(line, key)
			if key == " gG select" && x >= 0 {
				x = 0
			}
			at = append(at, fmt.Sprintf("%s %d", key, x))
		}
		return strings.Join(at, ", ")
	}
	want := map[int]string{}
	for width := len("q quit"); width <= 200; width++ {
		want[width] = places(update(boards["sessions"], tea.WindowSizeMsg{Width: width, Height: 30}))
	}
	for name, board := range boards {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := onItsOwn(board)
			for width := len("q quit"); width <= 200; width++ {
				m := update(board, tea.WindowSizeMsg{Width: width, Height: 30})
				if got := places(m); got != want[width] {
					t.Fatalf("%d columns: the %s have %s, and the sessions %s", width, name, got, want[width])
				}
				if line := helpLine(m); len(line) != width || !strings.HasSuffix(line, lastKeys(width)) {
					t.Fatalf("%d columns: the keys of the %s do not end at the right edge: %q", width, name, line)
				}
			}
		})
	}
	if got := places(update(boards["projects"], tea.WindowSizeMsg{Width: 150, Height: 30})); got != " gG select 0, enter open 17, R fresh 30, / search 40, n needs you 51" {
		t.Errorf("the places are %s", got)
	}
}

// Whatever the width, the two groups stay apart, and a click on a key of the help line
// presses the one that is drawn there.
func TestHelpLineTakesClicksWhereItsKeysAre(t *testing.T) {
	keys := map[string]string{
		"enter open": openKey, "R fresh": freshKey, "/ search": findKey, "n needs you": needsYouKey, "c clear": clearKey,
		"f category": categoryKey, "m move to": moveToKey, "x archive": archiveKey,
		"tab group": stateKey, "tab filter": stateKey, "p projects": viewKey, "p sessions": viewKey, "q quit": quitKey, "? keys": helpKey,
	}
	for view, board := range helpBoards(t) {
		for width := len("q quit"); width <= 200; width += 7 {
			m := update(board, tea.WindowSizeMsg{Width: width, Height: 30})
			line := helpLine(m)
			if len(line) != width || !strings.HasSuffix(line, lastKeys(width)) {
				t.Fatalf("the keys of the %s in %d columns do not end at the right edge: %q", view, width, line)
			}
			// drawn has the key that is drawn at each column, if a click can press it.
			drawn := make([]string, width)
			for _, text := range strings.Split(line, keyGap) {
				if text = strings.TrimSpace(text); text == "" {
					continue
				}
				at := strings.Index(line, text)
				for x := at; x < at+len(text); x++ {
					drawn[x] = keys[text]
				}
			}
			for x, want := range drawn {
				key, tapped := m.tapped(x, m.height-1)
				if tapped != (want != "") || tapped && key.String() != want {
					t.Fatalf("in the %s of %d columns, a click at %d presses %q, want %q of %q", view, width, x, key, want, line)
				}
			}
		}
	}
}

func TestLongMessageShowsItsEnd(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	for _, size := range [][2]int{{92, 31}, {60, 20}} {
		m = update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = update(m, openedMsg{err: errors.New("P-001 a: " + strings.Repeat("why ", 25) + "so press f")})
		out := ansi.Strip(m.render())
		if w, h := lipgloss.Size(out); w > size[0] || h != size[1] {
			t.Errorf("%v: rendered %dx%d", size, w, h)
		}
		if !strings.Contains(out, "press f") || !strings.Contains(out, "q quit") {
			t.Errorf("%v: cut off:\n%s", size, out)
		}
	}
}

func TestLowTerminalNamesTheFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{})
	m.all[0].Session = "s1"
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "working"}}})
	m.setFilter(working)
	m = update(m, tea.WindowSizeMsg{Width: 60, Height: minChipsHeight - 1})
	if out := ansi.Strip(m.render()); !strings.Contains(out, "only * working 1") {
		t.Errorf("the filter is not named:\n%s", out)
	}
}

// A click on a key of the help line presses that key, and one beside it does nothing.
func TestClickOnAHintPressesItsKey(t *testing.T) {
	var opened []string
	quits := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, quit := cmd().(tea.QuitMsg)
		return quit
	}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
		Open: func(p project.Project, fresh bool) (string, error) {
			opened = append(opened, fmt.Sprintf("%s %v", p.Name, fresh))
			return "", nil
		},
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = onProjects(update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "blocked", Message: "ok?"}, "s2": {State: "working"}}}))
	m = withCheckpoints(m)
	// at returns where a hint starts on the help line, and how wide it is.
	at := func(m model, text string) (x, width int) {
		t.Helper()
		lines := strings.Split(ansi.Strip(m.render()), "\n")
		x = strings.Index(lines[len(lines)-1], text)
		if x < 0 {
			t.Fatalf("no %q in %q", text, lines[len(lines)-1])
		}
		return x, len(text)
	}
	tap := func(m model, text string) (model, tea.Cmd) {
		t.Helper()
		x, width := at(m, text)
		// Both ends of the hint take the click.
		first, _ := m.Update(tea.MouseClickMsg{X: x, Y: m.height - 1, Button: tea.MouseLeft})
		next, cmd := m.Update(tea.MouseClickMsg{X: x + width - 1, Y: m.height - 1, Button: tea.MouseLeft})
		if a, b := first.(model), next.(model); a.filter != b.filter || a.finding != b.finding || a.picked != b.picked || a.message != b.message {
			t.Errorf("the two ends of %q do not do the same", text)
		}
		return next.(model), cmd
	}
	pick := func(m model, name string) model {
		for _, p := range m.all {
			if p.Name == name {
				m.picked = key(p)
			}
		}
		return m
	}

	if m, _ = tap(m, "n needs you"); m.view != sessionsView || m.selected().Name != "P-001 a" {
		t.Errorf("n: view %d, selected %s", m.view, m.selected().Name)
	}
	if m, _ = tap(m, viewKey+" projects"); m.view != projectsView || m.selected().Name != "P-001 a" {
		t.Errorf("%s: view %d, selected %s", viewKey, m.view, m.selected().Name)
	}
	if m, _ = tap(m, "tab filter"); m.filter != needsYou {
		t.Errorf("tab: filter %d", m.filter)
	}
	m.setFilter(everything)
	m = pick(m, "P-001 a")
	if m, _ = tap(m, "c clear"); !m.looked["s1"].cleared {
		t.Errorf("c: the card is not cleared, and the board says %q", m.message)
	}
	if m, _ = tap(m, "c needs you again"); m.looked["s1"].cleared {
		t.Error("c on a cleared card: it is still cleared")
	}
	for hint, want := range map[string]string{"enter open": "P-001 a false", "R fresh": "P-001 a true"} {
		opened = nil
		next, cmd := tap(m, hint)
		if cmd == nil {
			t.Fatalf("%s does nothing", hint)
		}
		if m = update(next, cmd()); len(opened) != 1 || opened[0] != want {
			t.Errorf("%s opened %v, want %s", hint, opened, want)
		}
	}
	// The hints of several keys, and the gaps, take no click. Nor does the line above.
	before := m
	for _, text := range []string{"hjkl gG select", "HL move"} {
		if next, cmd := tap(m, text); cmd != nil || next.picked != before.picked || next.column != before.column || next.filter != before.filter {
			t.Errorf("a click on %q does something", text)
		}
	}
	x, width := at(m, "tab filter")
	quit, _ := at(m, "q quit")
	for _, click := range []tea.MouseClickMsg{
		{X: x + width, Y: m.height - 1, Button: tea.MouseLeft},
		{X: quit - 1, Y: m.height - 1, Button: tea.MouseLeft},
		{X: quit + len("q quit"), Y: m.height - 1, Button: tea.MouseLeft},
		{X: quit, Y: m.height - 2, Button: tea.MouseLeft},
		{X: quit, Y: m.height - 1, Button: tea.MouseRight},
	} {
		if next, cmd := m.Update(click); quits(cmd) || next.(model).filter != before.filter {
			t.Errorf("a click at %d, %d beside the hints does something", click.X, click.Y)
		}
	}
	// While the user names a project, the line has other keys.
	if m, _ = tap(m, "/ search"); !m.finding {
		t.Fatal("/ does not start a search")
	}
	if next, cmd := tap(m, "arrows select"); cmd != nil || !next.finding {
		t.Error("a click on the arrows does something")
	}
	if m, _ = tap(m, "esc back to the board"); m.finding {
		t.Error("esc does not end the search")
	}
	m, _ = tap(m, "/ search")
	m = typed(m, "2")
	opened = nil
	next, cmd := tap(m, "enter open")
	if cmd == nil {
		t.Fatal("enter does nothing in a search")
	}
	if m = update(next, cmd()); len(opened) != 1 || opened[0] != "P-002 b false" {
		t.Errorf("enter in a search opened %v", opened)
	}
	if _, cmd := tap(m, "q quit"); !quits(cmd) {
		t.Error("q does not quit")
	}
	// A hint that a narrow terminal cuts off takes no click on what is left of it.
	m, _ = tap(m, "/ search")
	m = update(m, tea.WindowSizeMsg{Width: 16, Height: 30})
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if last := lines[len(lines)-1]; last != "enter open  a..." {
		t.Fatalf("in 16 columns the keys read %q", last)
	}
	for x := len("enter open"); x < 16; x++ {
		if next, cmd := m.Update(tea.MouseClickMsg{X: x, Y: m.height - 1, Button: tea.MouseLeft}); cmd != nil || next.(model).finding != m.finding {
			t.Errorf("a click at %d, on a hint that is cut off, does something", x)
		}
	}
	opened = nil
	if _, cmd := m.Update(tea.MouseClickMsg{X: 0, Y: m.height - 1, Button: tea.MouseLeft}); cmd == nil {
		t.Error("a click on the hint that is whole does nothing")
	}
}

func TestEmptyBoardSaysHowToStart(t *testing.T) {
	m, _ := newBoard(t, nil, Options{})
	if out := ansi.Strip(m.render()); !strings.Contains(out, "proj new") {
		t.Errorf("no way to start in:\n%s", out)
	}
}

func TestEnterTwiceOpensOnce(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{
		Open: func(project.Project, bool) (string, error) { return "opened", nil },
	})
	m, first := m.press("enter")
	m, second := m.press("enter")
	if first == nil || second != nil {
		t.Fatalf("first %v, second %v", first != nil, second != nil)
	}
	if _, other := press(m, "j").press("enter"); other == nil {
		t.Error("another project has to wait")
	}
	m = update(m, first())
	if _, again := m.press("enter"); again == nil || m.message != "opened" {
		t.Errorf("cannot open it again: message %q", m.message)
	}
}

func TestPointerEndsFind(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "backlog"}, Options{
		Open: func(project.Project, bool) (string, error) { return "opened", nil },
	})
	if on := onChip(typed(m, "/2"), everything); on.finding || len(slices.Concat(on.cards...)) != 2 {
		t.Error("a click on a filter leaves the search on")
	}
	m = typed(m, "/2")
	for _, l := range m.lanes() {
		if l.column == backlog {
			click := tea.MouseClickMsg{X: l.x + 2, Y: m.headerHeight() + 2, Button: tea.MouseLeft}
			m = update(update(m, click), tea.MouseReleaseMsg(click))
		}
	}
	if m.finding || m.opening == "" {
		t.Errorf("a click on the found card: finding %v, opening %q", m.finding, m.opening)
	}
}

// A session whose turn is over is at work while something that it started still runs, unless
// it waits for the user.
func TestWorkersKeepASessionAtWork(t *testing.T) {
	workers := atWork("npm run dev", "go test ./...", "watch the log")
	said := claude.Activity{Text: "The server is up.", Steps: []claude.Step{{Text: "Edit old.go"}, {Said: true, Text: "The server is up."}}}
	asks, commits := said, said
	asks.Asks = true
	commits.Commit = claude.Commit{Title: "fix: Say why"}
	for name, tt := range map[string]struct {
		state string
		did   claude.Activity
		want  string
	}{
		"unread":                 {"done", said, "working"},
		"idle":                   {"idle", said, "working"},
		"no report":              {"", said, "working"},
		"at work":                {"working", said, "working"},
		"failed":                 {"error", said, "error"},
		"asks for an approval":   {"blocked", said, "blocked"},
		"asks in plain text":     {"done", asks, "blocked"},
		"has a commit to make":   {"done", commits, string(stateCommit)},
		"unread, with no worker": {"done", said, "done"},
	} {
		t.Run(name, func(t *testing.T) {
			session := sessions.OpenSession{State: tt.state, Workers: workers}
			if name == "unread, with no worker" {
				session.Workers = nil
			}
			m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
				Sessions: func() (map[string]sessions.OpenSession, error) {
					return map[string]sessions.OpenSession{"s1": session}, nil
				},
				Activity: func(string) claude.Activity { return tt.did },
			})
			m.all[0].Session = "s1"
			m.place(m.all)
			m = onProjects(update(m, m.loadSessions()()))
			if got := m.looked["s1"].state; got != state(tt.want) {
				t.Fatalf("state %q, want %q", got, tt.want)
			}
			card := ansi.Strip(m.render())
			if session.Workers == nil {
				if strings.Contains(card, workerMark) {
					t.Errorf("a worker on a card that has none:\n%s", card)
				}
				return
			}
			// Two lines at most: the first worker, and a count of the rest.
			for _, want := range []string{workerMark + "npm run dev", workerMark + "2 more workers"} {
				if !strings.Contains(card, want) {
					t.Errorf("no %q on the card:\n%s", want, card)
				}
			}
			if strings.Contains(card, "go test ./...") {
				t.Errorf("a third line of workers:\n%s", card)
			}
			if tt.want != "working" {
				return
			}
			if !strings.Contains(card, "* working") || !strings.Contains(card, "The server is up.") || strings.Contains(card, "Edit old.go") {
				t.Errorf("a session at work has its state and what Claude said, and no step:\n%s", card)
			}
		})
	}

	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "working", Workers: workers[:2]}}})
	card := ansi.Strip(m.render())
	if !strings.Contains(card, workerMark+"npm run dev") || !strings.Contains(card, workerMark+"go test ./...") {
		t.Errorf("two workers have a line each:\n%s", card)
	}
	if m.count(working) != 1 || m.count(unread) != 0 {
		t.Errorf("working %d, unread %d", m.count(working), m.count(unread))
	}
}

// A query also finds a card by what the card says about its open session.
func TestFindSearchesOpenSessions(t *testing.T) {
	m, _ := newBoard(t, map[string]string{
		"P-001 Website": "active", "P-002 Bread": "active", "P-003 Garden": "backlog", "P-004 Closed": "backlog",
	}, Options{})
	for i, p := range m.all {
		m.all[i].Session = "s" + p.Name[4:5]
		if p.Name == "P-003 Garden" {
			m.all[i].Cwd = "/work/Greenhouse"
		}
	}
	m = update(m, sessionsMsg{
		sessions: map[string]sessions.OpenSession{
			"s1":   {State: "done", Label: "K1 - Newsletter form"},
			"s2":   {State: "blocked", Message: "approve Bash: go test ./oven"},
			"s3":   {State: "working", Workers: atWork("npm run dev")},
			"none": {State: "done", Label: "scratch"},
		},
		did: map[string]claude.Activity{
			"s1":   {Text: "The subscribe page is live."},
			"s3":   {Text: "Planting the tomatoes.", Dir: "/work/Greenhouse", Branch: "raised-beds"},
			"s4":   {Text: "Nobody sees this: the session is not open."},
			"none": {Text: "Counted the spoons.", Dir: "/work/Kitchen"},
		},
	})
	for query, want := range map[string]string{
		"newsletter":      "P-001 Website", // the label of its tab
		"SUBSCRIBE page":  "P-001 Website", // what it said last
		"website live":    "P-001 Website", // a word of the name and one of the text
		"oven":            "P-002 Bread",   // what it asks for
		"greenhouse":      "P-003 Garden",  // its folder
		"raised-beds":     "P-003 Garden",  // its branch
		"npm":             "P-003 Garden",  // what it runs in the background
		"spoons":          "",              // a session without a project has no card
		"kitchen":         "",
		"3":               "P-003 Garden", // a number still goes to its project
		"bread":           "P-002 Bread",
		"nobody":          "",
		"website oven":    "",
		"newsletter oven": "",
	} {
		on := typed(m, "/"+query)
		found := slices.Concat(on.cards...)
		switch {
		case want == "" && len(found) > 0:
			t.Errorf("%q finds %s", query, found[0].Name)
		case want != "" && (on.selected() == nil || on.selected().Name != want):
			t.Errorf("%q selects %v, want %s", query, on.selected(), want)
		case want != "" && query != "3" && len(found) != 1:
			t.Errorf("%q finds %d cards", query, len(found))
		}
	}
}

// The list and the detail of the selected session start on one line of the screen: the second
// under the last line of the header that says something, be it the groups or a limit of the
// plan. The list starts there with the heading of its first group, or with the line that
// counts the rows above.
func TestListAndDetailStartOnOneLine(t *testing.T) {
	const day = 24 * time.Hour
	resets := time.Now().Add(4 * day)
	week := []claude.Limit{
		{Name: "All models", Used: 20, Resets: resets, Window: 7 * day},
		{Name: "Fable", Used: 35, Resets: resets, Window: 7 * day},
	}
	hours := claude.Limit{Name: "5h", Used: 5, Resets: time.Now().Add(time.Hour), Window: 5 * time.Hour}
	for _, tt := range []struct {
		name          string
		width, height int
		plan          bool // whether the board reads the limits of the plan
		limits        []claude.Limit
		header        int    // how many lines the header has
		last          string // what the last one that says something says
	}{
		{"the limits of the week", 169, 30, true, week, 4, "Fable"},
		{"a limit before them", 169, 46, true, append([]claude.Limit{hours}, week...), 4, "Fable"},
		{"one limit", 169, 46, true, week[:1], 4, "SESSIONS 8"},
		{"no limit read", 169, 46, true, nil, 4, "SESSIONS 8"},
		{"no limits", 169, 46, false, nil, 4, "SESSIONS 8"},
		{"as narrow as the detail gets", 118, 46, true, week, 4, "Fable"},
		// The header of a low terminal is one line.
		{"a low terminal", 169, 20, true, week, 1, "! 3"},
		{"a lower one", 169, 9, true, week, 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := listBoard(t)
			look := listLook()
			if tt.plan {
				m.providers = make([]provider, 1)
				look.limits = []claude.Limits{{At: time.Now(), Each: tt.limits}}
			}
			m = update(update(m, tea.WindowSizeMsg{Width: tt.width, Height: tt.height}), look)
			check := func(m model, first string) {
				t.Helper()
				lines := strings.Split(ansi.Strip(m.render()), "\n")
				top := m.headerHeight()
				// Its last line is empty.
				said := max(top-2, 0)
				if top != tt.header || top > 0 && !strings.Contains(strings.Join(lines[:said+1], ""), tt.last) || top > 1 && strings.TrimSpace(lines[top-1]) != "" {
					t.Fatalf("the header has %d lines, want %d: the last that says something with %q, and an empty one after it:\n%s",
						top, tt.header, tt.last, strings.Join(lines[:top+1], "\n"))
				}
				list := strings.TrimSpace(ansi.Truncate(lines[top], m.listWidth(), ""))
				named := top
				if m.buttonsAt(m.bodyHeight()) == headLines {
					named++
				}
				detail := ansi.Cut(lines[named], m.listWidth(), tt.width)
				s, _ := m.chosenRow()
				if !strings.Contains(list, first) || !strings.Contains(detail, "  "+s.called()+" ") {
					t.Errorf("the line under the header has %q in the list, and row %d has %q in the detail, want %q and %q:\n%s",
						list, named, detail, first, s.called(), strings.Join(lines[:top+2], "\n"))
				}
				if row := ansi.Truncate(lines[named], m.listWidth(), ""); named > top && !strings.Contains(row, m.rows[0].called()) {
					t.Errorf("beside the name of the detail the list has %q, want its first session, %q", row, m.rows[0].called())
				}
			}
			check(m, "NEEDS YOU 3")
			// A list too high for its room starts with the count of the rows above.
			if m = press(m, "G"); tt.height < 24 {
				check(m, " more above, ")
			}
		})
	}
}

// What is selected in one view is selected in the other, where that one has it too.
func TestViewsShareTheSelection(t *testing.T) {
	m, _ := listBoard(t)
	m = press(m, "G", "k", "k", "k", "k") // P-002 Bread
	if m.selected().Name != "P-002 Bread" {
		t.Fatalf("selected %s", m.selected().Name)
	}
	m = press(m, viewKey)
	if m.view != projectsView || m.selected() == nil || m.selected().Name != "P-002 Bread" {
		t.Fatalf("the projects come up on %+v", m.selected())
	}
	for m.selected().Name != "P-003 Bike" {
		before := key(*m.selected())
		if m = press(m, "h"); key(*m.selected()) == before {
			t.Fatal("no way to the card of the project without a session")
		}
	}
	// The list has no row of a project without a session, and stays on the row that it had.
	if m = press(m, viewKey); m.view != sessionsView || m.selected().Name != "P-002 Bread" {
		t.Errorf("the list comes back on %s", m.selected().Name)
	}
	// The card that was selected is so still.
	if m = press(m, "g", viewKey); m.selected().Name != "P-001 Garden shed" {
		t.Errorf("the projects come back on %s", m.selected().Name)
	}

	// A filter of the projects that hides the card of the session gives way to one that has it.
	if m.setFilter(working); m.selected().Name == "P-001 Garden shed" {
		t.Fatal("a session that needs you is among those at work")
	}
	m = press(m, viewKey, "g")
	if m = press(m, viewKey); m.filter != needsYou || m.selected().Name != "P-001 Garden shed" {
		t.Errorf("the projects come up on %s under filter %d", m.selected().Name, m.filter)
	}
	// The filter goes with its card while the list is up too, so the card is there on the way back.
	m = press(m, viewKey)
	look := listLook()
	answered := look.sessions["s1"]
	answered.State = "working"
	look.sessions["s1"] = answered
	if m = update(m, look); m.view != sessionsView || chosenTab(m) != "B1" || m.filter != working {
		t.Errorf("after an answer the list has %s selected, and the projects filter %d", chosenTab(m), m.filter)
	}
	if m = press(m, viewKey); m.filter != working || m.selected().Name != "P-001 Garden shed" {
		t.Errorf("the projects come back on %s under filter %d", m.selected().Name, m.filter)
	}

	// A board that does not look at sessions has no list of them.
	alone, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if alone = press(alone, viewKey); alone.view != projectsView || strings.Contains(alone.help(), viewKey+" sessions") {
		t.Errorf("without sessions to look at: view %d, keys %q", alone.view, alone.help())
	}
	if out := ansi.Strip(alone.render()); strings.Contains(out, "SESSIONS") || !strings.Contains(out, "PROJECTS") {
		t.Errorf("without sessions to look at the board reads:\n%s", out)
	}
}

// From the projects, n puts the list up on its first session that needs the user, under
// whatever filter the projects are, and says so when none does.
func TestNeedsYouKeyLeadsToTheList(t *testing.T) {
	m, _ := listBoard(t)
	m = onProjects(press(m, "G"))
	m.setFilter(working)
	if m.view != projectsView || m.selected().Name != "P-002 Bread" {
		t.Fatalf("view %d, with %s selected", m.view, m.selected().Name)
	}
	for _, want := range []string{"B1", "C1", "D1", "B1"} {
		if m = press(m, "n"); m.view != sessionsView || chosenTab(m) != want || m.filter != working || m.message != "" {
			t.Fatalf("n: view %d with %s selected, want %s; filter %d, message %q", m.view, chosenTab(m), want, m.filter, m.message)
		}
	}
	// The way back has the card of that session, under a filter that shows it.
	if m = press(m, viewKey); m.selected().Name != "P-001 Garden shed" || m.filter != needsYou {
		t.Errorf("back on the projects: %s selected under filter %d", m.selected().Name, m.filter)
	}

	look := listLook()
	for session, open := range look.sessions {
		open.State = "idle"
		look.sessions[session] = open
	}
	m = update(m, look)
	if m = press(m, "n"); m.view != projectsView || m.message != "nothing needs you" {
		t.Errorf("with nothing that needs you: view %d, message %q", m.view, m.message)
	}
	if m = press(m, viewKey, "n"); m.view != sessionsView || m.message != "nothing needs you" {
		t.Errorf("the same in the list: view %d, message %q", m.view, m.message)
	}
	// A board that does not look at sessions has none that needs the user.
	alone, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if alone = press(alone, "n"); alone.view != projectsView || alone.message != "nothing needs you" {
		t.Errorf("without sessions to look at: view %d, message %q", alone.view, alone.message)
	}
}

// Before a look has an answer the board does not know who needs the user, and does not say that
// nobody does. The first look then selects the first of them, as the key asks for.
func TestNeedsYouKeyBeforeTheFirstLook(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 Garden shed": "active", "P-002 Bread": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
	})
	m = update(m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	if m = update(m, tea.KeyPressMsg{Code: 'n', Text: "n"}); m.message != "" {
		t.Errorf("before the first look n says %q", m.message)
	}
	failed := update(m, sessionsMsg{err: errors.New("no server")})
	if failed = update(failed, tea.KeyPressMsg{Code: 'n', Text: "n"}); failed.message == nothingNeedsYou {
		t.Errorf("after a look that failed n says %q", failed.message)
	}
	for name, before := range map[string]model{"n": m, "a failed look, then n": failed} {
		if got := update(before, listLook()); got.view != sessionsView || chosenTab(got) != "B1" || got.message != "" {
			t.Errorf("%s: the first look leaves view %d with %q selected and says %q", name, got.view, chosenTab(got), got.message)
		}
	}
	for name, look := range map[string]sessionsMsg{
		"no session":       {sessions: map[string]sessions.OpenSession{}},
		"one that is idle": {sessions: map[string]sessions.OpenSession{"s": {State: "idle", Label: "A1 - tax forms"}}},
	} {
		if got := update(m, look); got.message != nothingNeedsYou {
			t.Errorf("%s: the first look has the board say %q", name, got.message)
		}
	}
	if got := update(update(m, tea.KeyPressMsg{Code: 'j', Text: "j"}), listLook()); got.view != projectsView {
		t.Error("the first look takes the user away from the projects, where they went on")
	}
}

// What the board says of nobody needing the user goes once a session does, also from under an
// error that stood in its place.
func TestNothingNeedsYouIsTakenDown(t *testing.T) {
	m, _ := listBoard(t)
	rest, asks := listLook(), listLook()
	for id, open := range rest.sessions {
		open.State = "idle"
		rest.sessions[id] = open
	}
	m = press(update(m, rest), needsYouKey)
	if m = update(m, rest); m.message != nothingNeedsYou {
		t.Fatalf("while nobody needs the user the board says %q", m.message)
	}
	if got := update(m, asks); got.message != "" {
		t.Errorf("once a session asks the board says %q", got.message)
	}
	failed := update(m, sessionsMsg{err: errors.New("no server")})
	if got := update(failed, asks); got.message != "" {
		t.Errorf("once a session asks after an error the board says %q", got.message)
	}
	if got := update(update(m, notifiedMsg{name: "B1", err: errors.New("no notice")}), asks); got.message != "no alert for B1: no notice (not tried again)" || got.covered != "" {
		t.Errorf("under another error the board keeps %q", got.covered)
	}
}

// The spinner of the rows turns in place, and the rest of the board stays as it was drawn.
func TestSpinnerTurnsOnTheList(t *testing.T) {
	m, _ := listBoard(t)
	m.drawn.changed()
	for turn := range 9 {
		if got, want := m.View().Content, m.render(); got != want {
			t.Fatalf("turn %d: the list that is shown is not the list as it is", turn)
		}
		if turn >= 2 && (!m.drawn.known || len(m.drawn.spots) != 2) {
			t.Errorf("turn %d: the spinner is at %v, known %v, and 2 sessions work", turn, m.drawn.spots, m.drawn.known)
		}
		m = update(m, spinMsg{})
	}
}
