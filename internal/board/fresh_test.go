package board

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

const (
	freshQuestion = "No checkpoint: the fresh session will know nothing of this one. Start fresh anyway?"
	freshAnswers  = "enter start fresh   esc leave it"
)

// withCheckpoints returns a board whose projects each have a checkpoint, so that a fresh start
// asks nothing.
func withCheckpoints(m model) model {
	m.all = slices.Clone(m.all)
	for i := range m.all {
		m.all[i].Checkpoint = "README.md"
	}
	m.place(m.all)
	m.settle()
	return m
}

// clickText clicks on the first place on the screen that has a text.
func clickText(t *testing.T, m model, text string) (model, tea.Cmd) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if before, _, has := strings.Cut(line, text); has {
			next, cmd := m.Update(tea.MouseClickMsg{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft})
			if next.(model).copying != nil {
				next, cmd = next.Update(tea.MouseReleaseMsg{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft})
			}
			return next.(model), cmd
		}
	}
	t.Fatalf("no %q on the board:\n%s", text, ansi.Strip(m.render()))
	return m, nil
}

// A fresh session without a checkpoint knows nothing of the one before it, so the board asks
// first, however R is pressed. Yes starts the project, and nothing else does.
func TestFreshAsksWithoutACheckpoint(t *testing.T) {
	var opened []project.Project
	board := twinBoard(t, &opened)
	type does func(*testing.T, model) (model, tea.Cmd)
	key := func(_ *testing.T, m model) (model, tea.Cmd) { return m.press(freshKey) }
	click := func(text string) does {
		return func(t *testing.T, m model) (model, tea.Cmd) { return clickText(t, m, text) }
	}
	for name, tt := range map[string]struct {
		m     model
		start does
	}{
		"the key on a row":          {onTab(t, board, "B1"), key},
		"the key on another tab":    {onTab(t, board, "B2"), key},
		"the key on a card":         {press(onTab(t, board, "B1"), viewKey), key},
		"the button of the detail":  {onTab(t, board, "B1"), click(freshKey + " Fresh")},
		"the button of another tab": {onTab(t, board, "B2"), click(freshKey + " Fresh")},
		"the hint under the list":   {onTab(t, board, "B1"), click(freshKey + " fresh")},
		"the hint under the cards":  {press(onTab(t, board, "B1"), viewKey), click(freshKey + " fresh")},
	} {
		t.Run(name, func(t *testing.T) {
			opened = nil
			m, cmd := tt.start(t, tt.m)
			if said := overKeys(t, m); cmd != nil || said != freshQuestion {
				t.Fatalf("the board says %q, and does something: %v", said, cmd != nil)
			}
			if line := helpLine(m); line != freshAnswers {
				t.Errorf("the keys are %q, want %q", line, freshAnswers)
			}
			for _, no := range []string{escKey, upKey, freshKey} {
				left, cmd := m.press(no)
				if cmd != nil || left.message != "" || left.opening != "" || (no != freshKey) != (left.aimed.key == "") {
					t.Errorf("%s: the board says %q, asks %+v, and does something: %v", no, left.message, left.aimed, cmd != nil)
				}
			}
			for how, yes := range map[string]does{
				"enter":        func(_ *testing.T, m model) (model, tea.Cmd) { return m.press(openKey) },
				"its own hint": click("enter start fresh"),
			} {
				opened = nil
				next, cmd := yes(t, m)
				if cmd == nil {
					t.Fatalf("%s starts nothing", how)
				}
				if cmd(); len(opened) != 1 || opened[0].Name != "P-001 Garden shed, fresh" || opened[0].Dir == "" || next.aimed.key != "" {
					t.Errorf("%s opens %+v, and the board asks %+v", how, opened, next.aimed)
				}
			}
		})
	}
}

// The question is whole on a small terminal, with its answers under it.
func TestTheFreshQuestionIsWhole(t *testing.T) {
	board := onTab(t, twinBoard(t, new([]project.Project)), "B1")
	for _, m := range []model{board, press(board, viewKey)} {
		for _, width := range []int{130, 80, 78, 60} {
			m := press(update(m, tea.WindowSizeMsg{Width: width, Height: 24}), freshKey)
			if said := strings.Join(footerSays(m), " "); said != freshQuestion || helpLine(m) != freshAnswers {
				t.Errorf("at %d columns, view %d asks %q with the keys %q", width, m.view, said, helpLine(m))
			}
		}
	}
}

// With a checkpoint, or with no session that could be forgotten, there is nothing to ask.
func TestFreshAsksNothingOtherwise(t *testing.T) {
	for name, change := range map[string]func(*project.Project){
		"a checkpoint":            func(p *project.Project) { p.Session, p.Checkpoint = "s1", "README.md" },
		"no session":              func(*project.Project) {},
		"no session, but a place": func(p *project.Project) { p.Checkpoint = "README.md" },
	} {
		var fresh []bool
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Open: func(_ project.Project, isFresh bool) (string, error) { fresh = append(fresh, isFresh); return "", nil },
		})
		change(&m.all[0])
		m.place(m.all)
		m, cmd := m.press(freshKey)
		if cmd == nil {
			t.Errorf("%s: the board does nothing, and says %q", name, footerSays(m))
			continue
		}
		if cmd(); !slices.Equal(fresh, []bool{true}) {
			t.Errorf("%s: opened %v", name, fresh)
		}
	}
}

// A board that opens nothing itself, as outside Rex, asks too before it leaves the project to
// its caller.
func TestFreshAsksBeforeTheBoardCloses(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "P-001 a")
	m, cmd := m.press(freshKey)
	if said := overKeys(t, m); cmd != nil || m.choice != nil || said != freshQuestion {
		t.Fatalf("the board says %q with the choice %+v", said, m.choice)
	}
	if m, cmd = m.press(openKey); !quits(cmd) || m.choice == nil || !m.choice.Fresh || m.choice.Project.Name != "P-001 a" {
		t.Errorf("after a yes the choice is %+v", m.choice)
	}
}

// While the question is up the board goes on to read the projects and the sessions. The question
// stays with the project that it is about, and yes never starts another one.
func TestAFreshStartIsOfTheProjectThatWasAskedAbout(t *testing.T) {
	var opened []project.Project
	board := twinBoard(t, &opened)
	for name, m := range map[string]model{"row": onTab(t, board, "B2"), "card": press(onTab(t, board, "B2"), viewKey)} {
		m = press(m, freshKey)
		turned := slices.Clone(m.all)
		slices.Reverse(turned)
		for i := range turned {
			turned[i].Rank = float64(i)
		}
		m = update(m, projectsMsg{projects: turned, edits: m.edits})
		m = update(m, m.loadSessions()())
		if said := overKeys(t, m); said != freshQuestion {
			t.Errorf("%s: read again, the board says %q", name, said)
		}
		opened = nil
		if _, cmd := m.press(openKey); cmd == nil {
			t.Errorf("%s: read again, yes does nothing", name)
		} else if cmd(); len(opened) != 1 || opened[0].Name != "P-001 Garden shed, fresh" {
			t.Errorf("%s: read again, yes opens %+v", name, opened)
		}

		// With the project gone, another one is selected in its place.
		without := slices.DeleteFunc(slices.Clone(turned), func(p project.Project) bool { return p.Session == "s1" })
		gone := update(m, projectsMsg{projects: without, edits: m.edits})
		gone = update(gone, sessionsMsg{sessions: map[string]sessions.OpenSession{"s2": {Label: "A1 - P-002 Bread", State: "idle"}}})
		if said := strings.Join(footerSays(gone), " "); strings.Contains(said, "Start fresh") {
			t.Errorf("%s: with its project gone the board asks %q", name, said)
		}
		if next, cmd := gone.press(openKey); cmd != nil || !strings.Contains(next.message, "nothing was started") {
			t.Errorf("%s: with its project gone yes says %q, and does something: %v", name, next.message, cmd != nil)
		}
	}
}

// m names another category for a move, and has no meaning for a fresh start: in the list it
// does nothing, also to the card that is selected on the other view.
func TestAFreshStartHasNoCategory(t *testing.T) {
	m, _ := filedBoard(t, openIn("a"), "personal/P-001 a", "work/P-002 b")
	m = press(update(m, m.loadSessions()()), freshKey)
	if m.view != sessionsView || overKeys(t, m) != freshQuestion {
		t.Fatalf("view %d says %q", m.view, overKeys(t, m))
	}
	if m = press(m, moveToKey); m.aimed.key != "" || strings.Contains(strings.Join(footerSays(m), " "), "move ") {
		t.Errorf("%s in the list asks %q", moveToKey, footerSays(m))
	}
}

const wayBack = "to go back to the session before it:\nproj record \"%s\" --session 11111111-1111-1111-1111-111111111111"

// footerSays returns the lines that the footer has over the keys. It has none beside the detail
// while the board has nothing to say.
func footerSays(m model) []string {
	if m.footerHeight() == 2 {
		return nil
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	lines = lines[m.headerHeight()+m.bodyHeight()+1 : len(lines)-2]
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

// The command that goes back is whole in the footer, on a line of its own while it fits in one,
// whatever the name of the project. The session's ID is in one piece, to be copied.
func TestTheWayBackIsWhole(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	long := "P-001 " + strings.TrimSpace(strings.Repeat("a very long title ", 12))
	board, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	for _, tt := range []struct {
		arg           string
		width, height int
		want          []string
	}{
		{"P-001", 130, 30, []string{"opened " + long[:120] + "...", "to go back to the session before it:", "proj record \"P-001\" --session " + id}},
		{"P-001", 80, 24, []string{"opened " + long[:70] + "...", "to go back to the session before it:", "proj record \"P-001\" --session " + id}},
		{"work/P-001", 78, 24, []string{"opened " + long[:68] + "...", "to go back to the session before it:", "proj record \"work/P-001\" --session " + id}},
		{"P-001", 80, 10, []string{"to go back to the session before it:", "proj record \"P-001\" --session " + id}},
		{"P-001", 80, 9, []string{"proj record \"P-001\" --session " + id}},
		{"a long name for a category/P-001", 80, 24, []string{"opened " + long[:70] + "...", "to go back to the session before it:", "proj record \"a long name for a category/P-001\" --session", id}},
		{"a long name for a category/P-001", 80, 11, []string{"to go back to the session before it:", "proj record \"a long name for a category/P-001\" --session", id}},
	} {
		m := update(board, tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		m = update(m, openedMsg{text: "opened " + long + " in a new tab\n" + fmt.Sprintf(wayBack, tt.arg)})
		overKeys(t, m) // it is drawn in its size
		if got := footerSays(m); !slices.Equal(got, tt.want) {
			t.Errorf("%s at %dx%d: the footer has\n%s\nwant\n%s", tt.arg, tt.width, tt.height, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
		}
	}
}

// The user reads the way back when they come from the new tab, and the board has looked many
// times by then. What went wrong meanwhile covers it, and does not take it away.
func TestTheWayBackOutlastsAnError(t *testing.T) {
	fault := errors.New("rex do: no answer in 20s")
	board, _ := listBoard(t)
	board = update(board, openedMsg{text: "opened P-001 a in a new tab\n" + fmt.Sprintf(wayBack, "P-001")})
	want := footerSays(board)
	if len(want) != 3 {
		t.Fatalf("the footer has %q", want)
	}
	failedLook := func(m model) model { return update(m, sessionsMsg{err: fault}) }
	failedLoad := func(m model) model {
		return update(m, projectsMsg{projects: m.all, edits: m.edits, err: errors.New("no disk")})
	}
	goodLook := func(m model) model { return update(m, listLook()) }
	goodLoad := func(m model) model { return update(m, projectsMsg{projects: m.all, edits: m.edits}) }
	for name, steps := range map[string][]func(model) model{
		"looks":                {goodLook, goodLoad, goodLook},
		"a look that failed":   {failedLook, failedLook, goodLook},
		"both failed":          {failedLook, failedLoad, failedLook, goodLoad, goodLook},
		"a notice that failed": {func(m model) model { return update(m, notifiedMsg{err: fault}) }, func(m model) model { return press(m, escKey) }},
	} {
		m := board
		for _, step := range steps {
			m = step(m)
		}
		if got := footerSays(m); !slices.Equal(got, want) {
			t.Errorf("after %s the footer has %q", name, got)
		}
		if m = press(m, downKey); m.message != "" {
			t.Errorf("after %s and a key the footer still has %q", name, m.message)
		}
	}
	if m := failedLook(board); !strings.Contains(m.message, fault.Error()) {
		t.Errorf("a look that failed says %q", m.message)
	}
}

// A floating board closes once it has opened something. After a fresh start it hides instead,
// for the way back to be there when its key brings it up again.
func TestAFloatingBoardKeepsTheWayBack(t *testing.T) {
	hidden := 0
	board := func(hide func() error) model {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Once: true, Hide: hide,
			Open: func(project.Project, bool) (string, error) {
				return "opened P-001 a in a new tab\n" + fmt.Sprintf(wayBack, "P-001"), nil
			},
		})
		m.all[0].Session, m.all[0].Checkpoint = "s1", "README.md"
		m.place(m.all)
		return m
	}
	after := func(m model, key string) (model, tea.Cmd) {
		m, cmd := m.press(key)
		return m.handle(cmd())
	}
	hide := func() error { hidden++; return nil }

	m, cmd := after(board(hide), freshKey)
	if cmd == nil {
		t.Fatal("the floating board does nothing after a fresh start")
	}
	msg := cmd()
	if _, quit := msg.(tea.QuitMsg); quit || hidden != 1 {
		t.Fatalf("the floating board ends with %T, and was hidden %d times", msg, hidden)
	}
	if m, cmd = m.handle(msg); cmd != nil || !strings.Contains(strings.Join(footerSays(m), "\n"), fmt.Sprintf(wayBack, "P-001")) {
		t.Errorf("back on the floating board the footer has %q", footerSays(m))
	}
	if _, cmd = after(m, openKey); !quits(cmd) {
		t.Error("the floating board stays after it opened a session")
	}
	if _, cmd = after(board(nil), freshKey); !quits(cmd) {
		t.Error("a board in a tab stays after a fresh start, with Once")
	}
}

// The listing of the keys has the words that the hints and the commands have.
func TestTheListingSaysFreshAndResume(t *testing.T) {
	for _, group := range explained {
		for _, e := range group.lines {
			text := e.does + "\n" + e.sessions + "\n" + e.projects
			for _, wrong := range []string{"new session", "reset", "restart", "start over"} {
				if strings.Contains(text, wrong) {
					t.Errorf("%s: %q", e.press(), text)
				}
			}
			if slices.Contains(e.keys, freshKey) && !strings.Contains(text, "fresh session") || slices.Contains(e.keys, openKey) && strings.Count(text, "resume") != 2 {
				t.Errorf("%s: %q", e.press(), text)
			}
		}
	}
}
