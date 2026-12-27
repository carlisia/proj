package board

import (
	"encoding/base64"
	"errors"
	"fmt"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/claude"
	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

// newBoard returns a loaded board over real folders, given as name to status.
func newBoard(t *testing.T, statuses map[string]string, opts Options) (model, string) {
	t.Helper()
	root := t.TempDir()
	for name, status := range statuses {
		p := project.Project{Dir: filepath.Join(root, name)}
		if err := os.Mkdir(p.Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if status != "" {
			if err := p.SetStatus(status); err != nil {
				t.Fatal(err)
			}
		}
	}
	opts.Load = func() ([]project.Project, error) { return project.Current(root) }
	m := newModel(opts)
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 30})
	return update(m, m.loadProjects()()), root
}

func update(m model, msg tea.Msg) model {
	next, _ := m.Update(msg)
	return next.(model)
}

func press(m model, keys ...string) model {
	for _, k := range keys {
		m, _ = m.press(k)
		m.settle()
	}
	return m
}

// onProjects returns a board with its projects up, whichever view it came up on.
func onProjects(m model) model {
	m.show(projectsView)
	m.settle()
	return m
}

func TestMoveWritesStatus(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "", "P-002 b": "active"}, Options{})
	if got := m.selected().Name; got != "P-002 b" {
		t.Fatalf("starts on %s", got)
	}
	m = press(m, "h", "H")
	if m.column != unsorted || m.selected().Name != "P-001 a" {
		t.Fatalf("selected column %d", m.column)
	}
	stale := m.loadProjects()()
	m = press(m, "L", "L", "L")
	m = update(m, stale)
	if m.column != waiting || m.selected().Name != "P-001 a" {
		t.Errorf("after moving: column %d, %+v", m.column, m.selected())
	}
	p, err := project.Load(filepath.Join(root, "P-001 a"))
	if err != nil || p.Status != project.Waiting {
		t.Errorf("status on disk = %q, %v", p.Status, err)
	}
	m = press(m, "L", "L", "H", "H", "H", "H", "H")
	p, err = project.Load(filepath.Join(root, "P-001 a"))
	if err != nil || m.column != unsorted || p.Status != "" {
		t.Errorf("a card moved left ends in column %d with status %q, %v", m.column, p.Status, err)
	}
}

func TestReloadFollowsSelection(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{})
	m = press(m, "j")
	p := project.Project{Dir: filepath.Join(root, "P-001 a")}
	if err := p.SetStatus(project.Done); err != nil {
		t.Fatal(err)
	}
	m = update(m, m.loadProjects()())
	if m.column != done || m.selected().Name != "P-001 a" {
		t.Errorf("column %d, %+v", m.column, m.selected())
	}
}

func TestOpen(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if m = press(m, "f"); m.choice == nil || !m.choice.Fresh || m.choice.Project.Name != "P-001 a" {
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
		statuses[fmt.Sprintf("P-%03d some project with a title of average length", i+1)] = "active"
	}
	m, _ := newBoard(t, statuses, Options{})
	m.panes = map[string]rex.Pane{}
	for _, size := range [][2]int{{200, 50}, {120, 30}, {80, 24}, {30, 12}, {20, 8}} {
		m = update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for range 26 {
			out := ansi.Strip(m.render())
			if w, h := lipgloss.Size(out); w > size[0] || h > size[1] {
				t.Fatalf("%v: rendered %dx%d", size, w, h)
			}
			if number := m.selected().Name[:5]; strings.Count(out, number) < 2 {
				t.Fatalf("%v: selected card %s is not visible:\n%s", size, number, out)
			}
			m = press(m, "j")
		}
		m = press(m, "g")
	}
}

func TestBadge(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked"}}})
	if out := ansi.Strip(m.render()); !strings.Contains(out, "! needs you") {
		t.Errorf("no badge in:\n%s", out)
	}
}

func order(m model) string {
	var names []string
	for _, p := range m.cards[m.column] {
		names = append(names, p.Name[len("P-000 "):])
	}
	return strings.Join(names, " ")
}

func TestReorder(t *testing.T) {
	m, _ := newBoard(t, map[string]string{
		"P-001 a": "active", "P-002 b": "active", "P-003 c": "active", "P-004 d": "active",
	}, Options{})
	for _, step := range []struct{ key, want string }{
		{"J", "c d b a"},
		{"J", "c b d a"},
		{"J", "c b a d"},
		{"J", "c b a d"},
		{"K", "c b d a"},
		{"K", "c d b a"},
		{"K", "d c b a"},
		{"K", "d c b a"},
	} {
		m = press(m, step.key)
		m = update(m, m.loadProjects()()) // the order must come back from disk
		if got := order(m); got != step.want || m.selected().Name != "P-004 d" {
			t.Fatalf("%s: %q, want %q", step.key, got, step.want)
		}
	}
}

func TestReorderPastEqualRanks(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-002 c": "active"}, Options{})
	m = press(m, "G", "K")
	if got := order(m); got != "a c b" {
		t.Errorf("up: %q", got)
	}
	m = press(m, "J")
	if got := order(m); got != "c b a" {
		t.Errorf("down: %q", got)
	}
}

func TestSaid(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) {
			return map[string]rex.Pane{"s1": {State: "blocked", Message: "Which color?"}}, nil
		},
		Activity: func(string) claude.Activity {
			return claude.Activity{Text: "All done.", Steps: []claude.Step{
				{Command: true, Text: "go test"}, {Said: true, Text: "All done."}, {Command: true, Note: "Run the linter", Text: "golangci-lint run"},
			}}
		},
	})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = onProjects(update(m, m.loadPanes()()))
	if out := ansi.Strip(m.render()); !strings.Contains(out, "Which color?") || strings.Contains(out, "All done.") {
		t.Errorf("blocked:\n%s", out)
	}
	m.panes["s1"] = rex.Pane{State: "working", Message: "Which color?"}
	out := ansi.Strip(m.render())
	if strings.Contains(out, "Which color?") || !strings.Contains(out, "$ go test") {
		t.Errorf("working:\n%s", out)
	}
	// What Claude said comes before what it does, and a command shows as what it is for.
	said, does := strings.Index(out, "All done."), strings.Index(out, doingMark+"Run the linter")
	if said < 0 || does < said || strings.Contains(out, "golangci-lint") {
		t.Errorf("working, in words:\n%s", out)
	}
	m.panes = nil
	if out := ansi.Strip(m.render()); strings.Contains(out, "All done.") {
		t.Errorf("closed:\n%s", out)
	}
}

func TestEmptyColumnsFold(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "backlog"}, Options{})
	m = update(m, tea.WindowSizeMsg{Width: 90, Height: 20})
	lanes := m.lanes()
	if len(lanes) != len(columns)-unsorted {
		t.Fatalf("%d columns fit in 90: %+v", len(lanes), lanes)
	}
	for _, l := range lanes {
		if empty := len(m.cards[l.column]) == 0; empty != (l.width < minColumnWidth) {
			t.Errorf("column %d, empty %v, is %d wide", l.column, empty, l.width)
		}
	}
}

func TestNextBlocked(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active", "P-003 c": "waiting"}, Options{})
	if m = press(m, "n"); m.message != "nothing needs you" {
		t.Errorf("message %q", m.message)
	}
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m.place(m.all)
	m.panes = map[string]rex.Pane{"s1": {State: "blocked"}, "s2": {State: "working"}, "s3": {State: "blocked"}}
	for _, want := range []string{"P-001 a", "P-003 c", "P-001 a"} {
		if m = press(m, "n"); m.filter != blocked || m.selected().Name != want {
			t.Fatalf("filter %d, selected %s, want %s", m.filter, m.selected().Name, want)
		}
	}
	if got := len(slices.Concat(m.cards...)); got != 2 {
		t.Errorf("the filter shows %d cards, want the 2 that wait", got)
	}
	// The card that waits and is selected stays so.
	m.setFilter(everything)
	m = press(m, "l", "l")
	if m = press(m, "n"); m.filter != blocked || m.selected().Name != "P-003 c" {
		t.Errorf("from a card that waits: filter %d, selected %s", m.filter, m.selected().Name)
	}
}

// TestClick clicks every visible card where the screen shows its number.
func TestClick(t *testing.T) {
	statuses := map[string]string{}
	for i := range 20 {
		statuses[fmt.Sprintf("P-%03d a project", i+1)] = []string{"backlog", "active"}[i%2]
	}
	opened := ""
	m, _ := newBoard(t, statuses, Options{Open: func(p project.Project, _ bool) (string, error) {
		opened = p.Name
		return "", nil
	}})
	m = press(m, "G") // scrolled to the end
	clicked := 0
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		for x := range line {
			if y < m.headerHeight() || y >= m.headerHeight()+m.bodyHeight() || !strings.HasPrefix(line[x:], "P-0") {
				continue
			}
			clicked++
			click := tea.MouseClickMsg{X: ansi.StringWidth(line[:x]), Y: y, Button: tea.MouseLeft}
			number := line[x : x+5]
			on := m
			if on.selected().Name[:5] != number {
				on = update(on, click)
			}
			if got := on.selected().Name[:5]; got != number || opened != "" {
				t.Fatalf("click on %s selects %s, opens %q", number, got, opened)
			}
			// The card stays under the pointer, so that a second click opens it.
			on = update(on, click)
			_, cmd := on.Update(tea.MouseReleaseMsg(click))
			if cmd == nil {
				t.Fatalf("second click on %s does nothing", number)
			}
			if cmd(); opened[:5] != number {
				t.Fatalf("second click on %s opens %s", number, opened)
			}
			opened = ""
		}
	}
	if clicked < 8 {
		t.Errorf("only %d cards were visible", clicked)
	}
}

func TestFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active", "P-003 c": "waiting"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked"}, "s3": {State: "idle"}}})
	shown := func() int { return len(slices.Concat(m.cards...)) }
	if m.filter != everything || shown() != 3 {
		t.Fatalf("starts with filter %d, which shows %d", m.filter, shown())
	}

	m = press(m, "tab")
	if m.filter != open || shown() != 2 {
		t.Fatalf("tab: filter %d shows %d", m.filter, shown())
	}
	m = press(m, "H") // moves a card while others are hidden
	if m = press(m, "tab"); m.filter != blocked || shown() != 1 || m.selected().Name != "P-001 a" {
		t.Fatalf("skipping an empty filter: %d shows %d", m.filter, shown())
	}
	if len(m.all) != 3 {
		t.Fatalf("%d projects are left after moving a card", len(m.all))
	}
	all := m.chips()[everything]
	if m = update(m, tea.MouseClickMsg{X: all.x + 1, Y: m.chipRow(), Button: tea.MouseLeft}); shown() != 3 {
		t.Errorf("clicking All shows %d", shown())
	}
	m = press(m, "shift+tab")
	m = update(m, panesMsg{})
	if m.filter != everything || shown() != 3 {
		t.Errorf("a filter with nothing left stays: %d shows %d", m.filter, shown())
	}
}

func TestAnswerButton(t *testing.T) {
	opened := false
	m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active"}, Options{
		Open: func(project.Project, bool) (string, error) { opened = true; return "", nil },
	})
	for i := range m.all {
		m.all[i].Session = m.all[i].Name
	}
	m = update(m, panesMsg{panes: map[string]rex.Pane{"P-001 a": {State: "blocked", Message: "ok?"}}})
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if x := strings.Index(line, answerButton); x >= 0 {
			click := tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft}
			_, cmd := update(m, click).Update(tea.MouseReleaseMsg(click))
			if cmd == nil {
				t.Fatal("one click on the button does nothing")
			}
			cmd()
		}
	}
	if !opened {
		t.Error("the button did not open the project")
	}
}

func TestPlainQuestionNeedsYou(t *testing.T) {
	for state, want := range map[string]string{
		"done": "blocked", "idle": "blocked", "working": "working", "error": "error",
	} {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Panes: func() (map[string]rex.Pane, error) { return map[string]rex.Pane{"s1": {State: state}}, nil },
			Activity: func(string) claude.Activity {
				return claude.Activity{Text: "Want the rest?", Asks: true}
			},
		})
		m.all[0].Session = "s1"
		m.place(m.all)
		m = update(m, m.loadPanes()())
		if got := m.panes["s1"].State; got != want {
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
		"done": commitReady, "idle": commitReady, "": commitReady, "working": "working", "blocked": "blocked",
	} {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Panes:    func() (map[string]rex.Pane, error) { return map[string]rex.Pane{"s1": {State: state}}, nil },
			Activity: func(string) claude.Activity { return said },
		})
		m.all[0].Session = "s1"
		m.place(m.all)
		m = update(m, m.loadPanes()())
		if got := m.panes["s1"].State; got != want {
			t.Errorf("%q: got %q, want %q", state, got, want)
		}
	}

	made := false
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Panes:     func() (map[string]rex.Pane, error) { return map[string]rex.Pane{"s1": {State: "done"}}, nil },
		Activity:  func(string) claude.Activity { return said },
		Committed: func(c claude.Commit) bool { return made && c.Title == said.Commit.Title },
	})
	m.all[0].Session = "s1"
	m.place(m.all)
	if m = update(m, m.loadPanes()()); m.panes["s1"].State != commitReady {
		t.Errorf("before the commit: state %q", m.panes["s1"].State)
	}
	made = true
	if m = update(m, m.loadPanes()()); m.panes["s1"].State != "idle" {
		t.Errorf("after the commit: state %q", m.panes["s1"].State)
	}

	opened := false
	asks := said
	asks.Asks = true
	m, _ = newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) {
			return map[string]rex.Pane{"s1": {State: "done"}, "s2": {State: "done"}}, nil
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
	m = update(m, m.loadPanes()())
	if got := m.panes["s2"].State; got != "blocked" {
		t.Errorf("a question with a commit: state %q", got)
	}
	if n := m.count(blocked); n != 2 {
		t.Errorf("%d cards need the user, want 2", n)
	}
	m = press(onProjects(m), "n", "l")
	for _, want := range []string{"P-001 a", "P-002 b"} {
		if m = press(m, "n"); m.selected().Name != want {
			t.Errorf("n selects %s, want %s", m.selected().Name, want)
		}
	}
	out := ansi.Strip(m.render())
	for _, want := range []string{"$ commit ready", "2 sessions open   ! needs you 2 ", "fix: Say why", " 2 needs you ", commitButton} {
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

func TestLooseSessions(t *testing.T) {
	var opened project.Project
	panes := map[string]rex.Pane{
		"s1": {State: "done"},
		"s2": {State: "blocked", Label: "A2 - Fix the login", Message: "approve Bash: ls"},
		"s3": {State: "working"},
	}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) { return panes, nil },
		Open:  func(p project.Project, _ bool) (string, error) { opened = p; return "", nil },
	})
	m.all[0].Session = "s1"
	m = onProjects(update(m, panesMsg{panes: panes}))
	if got := len(m.cards[sessions]); got != 2 {
		t.Fatalf("%d sessions, want the 2 that belong to no project", got)
	}
	if n := m.count(everything); n != 3 {
		t.Errorf("All counts %d", n)
	}

	m = press(m, "n")
	if m.column != sessions || m.selected().Session != "s2" {
		t.Fatalf("n selects %+v", m.selected())
	}
	m.setFilter(everything)
	out := ansi.Strip(m.render())
	for _, want := range []string{"SESSIONS 2", "A2  Fix the login", "! needs you", "approve Bash: ls", "Claude session"} {
		if !strings.Contains(out, want) {
			t.Errorf("the board lacks %q:\n%s", want, out)
		}
	}
	for _, k := range []string{"H", "L", "J", "K", "f"} {
		if m = press(m, k); m.column != sessions || m.selected().Session != "s2" || m.message == "" {
			t.Errorf("%s: column %d, %+v, message %q", k, m.column, m.selected(), m.message)
		}
		if k != "f" && !strings.Contains(m.message, "proj record NUMBER") {
			t.Errorf("%s: %q does not say how to link the session", k, m.message)
		}
	}
	_, cmd := m.press("enter")
	if cmd(); opened.Session != "s2" {
		t.Errorf("enter opens %+v", opened)
	}

	m = press(m, "l", "l", "l")
	m = press(m, "H", "H", "H", "H")
	if m.column != unsorted || m.selected().Name != "P-001 a" {
		t.Errorf("a project moved left ends in column %d", m.column)
	}

	m.all[0].Session = "s2"
	if m = update(m, panesMsg{panes: panes}); slices.ContainsFunc(m.cards[sessions], func(p project.Project) bool { return p.Session == "s2" }) {
		t.Error("a session linked to a project stays in Sessions")
	}
	if m = update(m, panesMsg{}); len(m.cards[sessions]) != 0 {
		t.Error("closed sessions stay")
	}
}

func TestCardNamesItsFolder(t *testing.T) {
	panes := map[string]rex.Pane{
		"s1": {State: "working"},
		"s2": {State: "done", Label: "A2 - Fix the login"},
		"s3": {State: "done", Label: "api"},
	}
	did := map[string]claude.Activity{
		"s1": {Dir: "/work/elsewhere", Branch: "moved"},
		"s2": {Dir: "/work/web", Branch: "fix/login"},
		"s3": {Dir: "/work/API", Branch: "v2"},
		"s5": {Dir: "/work/lab"},
	}
	panes["s5"], panes["s6"] = rex.Pane{State: "idle", Label: "bench"}, rex.Pane{State: "idle"}
	m, root := newBoard(t, map[string]string{"P-001 open": "active", "P-002 closed": "active", "P-003 home": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) { return panes, nil },
	})
	for i, p := range m.all {
		switch p.Name {
		case "P-001 open":
			// Where the session started outlasts where its latest step was.
			m.all[i].Session, m.all[i].Cwd = "s1", "/work/repo/"
		case "P-002 closed":
			m.all[i].Cwd = "/work/tool"
		case "P-003 home":
			m.all[i].Session, m.all[i].Cwd = "s6", filepath.Join(root, "P-003 home")
		}
	}
	did["s6"] = claude.Activity{Dir: filepath.Join(root, "P-003 home"), Branch: "own"}
	m = onProjects(update(m, panesMsg{panes: panes, did: did}))
	out := ansi.Strip(m.render())
	lines := strings.Split(out, "\n")
	// The folder has the line under the name, and starts under it.
	// The branch follows the folder. A session that left the folder where it started names
	// none, and one whose title is its folder names the branch alone.
	for name, folder := range map[string]string{
		"P-001  open": "repo/ ", "P-002 closed": "tool/ ", "A2  Fix the login": "web/ @ fix/login ",
		"bench": "lab/ ", "api": "@ v2 ",
	} {
		at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, name) })
		if at < 0 || at+1 >= len(lines) {
			t.Errorf("the board lacks %q:\n%s", name, out)
			continue
		}
		under := name
		if _, title, cut := strings.Cut(name, "  "); cut {
			under = title
		}
		column := strings.Index(lines[at], under)
		if name == "P-002 closed" {
			column = strings.Index(lines[at], name)
		}
		if got := strings.Index(lines[at+1], folder); got != column {
			t.Errorf("under %q, %q starts at %d, want %d:\n%s", name, folder, got, column, out)
		}
	}
	for _, not := range []string{"home/", "api/", "API/", "elsewhere/", "@ moved", "@ own", "lab/ @"} {
		if strings.Contains(out, not) {
			t.Errorf("the board has %q:\n%s", not, out)
		}
	}
}

func TestProjectCardNamesItsPosition(t *testing.T) {
	for _, c := range []struct{ name, label, want string }{
		{"P-001 a plan", "K1 - Something else", " K1  P-001  a plan "},
		{"P-001 a plan", "Something else", " P-001  a plan "},
	} {
		m, _ := newBoard(t, map[string]string{c.name: "active"}, Options{})
		m.all[0].Session, m.all[0].Cwd = "s1", "/work/repo"
		m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "done", Label: c.label}}})
		lines := strings.Split(ansi.Strip(m.renderCard(*m.selected(), 40, false)), "\n")
		if !strings.HasPrefix(lines[0], c.want) {
			t.Errorf("in the pane %q the bar is %q, want %q", c.label, lines[0], c.want)
		}
		if got, want := strings.Index(lines[1], "repo/"), strings.Index(lines[0], "a plan"); got != want {
			t.Errorf("in the pane %q the folder starts at %d, want %d", c.label, got, want)
		}
	}
}

func TestRuleSetsSessionsApart(t *testing.T) {
	panes := map[string]rex.Pane{"s1": {State: "done"}, "s2": {State: "working", Label: "A2 - Fix the login"}}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "backlog"}, Options{
		Panes: func() (map[string]rex.Pane, error) { return panes, nil },
	})
	m.all[0].Session = "s1"
	m = onProjects(update(m, panesMsg{panes: panes}))
	lanes := m.lanes()
	if lanes[0].column != sessions || len(lanes) < 2 {
		t.Fatalf("the lanes are %+v", lanes)
	}
	at := lanes[1].x - columnGap
	// The rule starts under the bar of shares, a line above the one that names the two groups.
	body := strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight()-3:]
	body = body[:m.bodyHeight()+3]
	title := []rune(body[1])
	if !strings.HasPrefix(body[1], "SESSIONS 1") || !strings.HasPrefix(string(title[min(len(title), lanes[1].x):]), "PROJECTS 2") {
		t.Errorf("the line of the groups is %q, want SESSIONS 1 and PROJECTS 2 from column %d", body[1], lanes[1].x)
	}
	if strings.TrimSpace(body[0]) != rule || strings.TrimSpace(body[2]) != rule {
		t.Errorf("the lines around that of the groups are %q and %q, want only the rule", body[0], body[2])
	}
	if strings.Contains(strings.Join(body[2:], "\n"), "SESSIONS") {
		t.Errorf("the column repeats the heading of the header:\n%s", strings.Join(body, "\n"))
	}
	m.did = map[string]claude.Activity{"s2": {Model: "Fable 5.2"}}
	if out := ansi.Strip(m.render()); !strings.Contains(out, "A2  Fix the login") || !strings.Contains(out, "* working  Fable 5.2") {
		t.Errorf("the card lacks its name in the bar, or the state and the model under it:\n%s", out)
	}
	for y, line := range body {
		cells := []rune(line)
		if len(cells) <= at || string(cells[at]) != rule {
			t.Fatalf("line %d has no rule in column %d:\n%s", y, at, strings.Join(body, "\n"))
		}
		if n := strings.Count(line, rule); n != 1 {
			t.Errorf("line %d has %d rules, want the one after Sessions: %q", y, n, line)
		}
	}
	if w, h := lipgloss.Size(ansi.Strip(m.render())); w > m.width || h > m.height {
		t.Errorf("rendered %dx%d in %dx%d", w, h, m.width, m.height)
	}

	// The card under the pointer is the same on either side of the rule.
	if column, card, _ := m.at(at-1, m.headerHeight()+2); column != sessions || card != 0 {
		t.Errorf("left of the rule is column %d, card %d", column, card)
	}
	if column, _, _ := m.at(lanes[1].x, m.headerHeight()+2); column != lanes[1].column {
		t.Errorf("right of the rule is column %d, want %d", column, lanes[1].column)
	}

	plain, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if out := ansi.Strip(plain.render()); strings.Contains(out, rule) {
		t.Errorf("a board without sessions has a rule:\n%s", out)
	}
}

func TestPickedCardStandsOut(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, Options{})
	bar := bold.Reverse(true)
	for _, key := range []string{"g", "j"} {
		m = press(m, key)
		title := m.selected().Name
		out := m.render()
		if !strings.Contains(out, bar.Render(title)) {
			t.Errorf("the title of the selected %s is not inverted", title)
		}
		if n := strings.Count(out, bar.Render("P-001 a")) + strings.Count(out, bar.Render("P-002 b")); n != 1 {
			t.Errorf("%d titles are inverted, want 1", n)
		}
	}
}

func TestPickedCardKeepsColors(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m = update(m, tea.BackgroundColorMsg{Color: lipgloss.Color("#121620")})
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked", Message: "ok?"}}})
	p := *m.selected()
	bar := func(picked bool) string {
		first, _, _ := strings.Cut(m.renderCard(p, 40, picked), "\n")
		return first
	}
	if bar(true) != bar(false) {
		t.Errorf("the title bar changes when picked:\n%s\n%s", bar(false), bar(true))
	}
	if ask := bold.Foreground(m.ink(yellow)).Reverse(true).Render("ok?"); !strings.Contains(m.renderCard(p, 40, true), ask) {
		t.Error("what Claude asks for loses its color")
	}
}

// The filter of what needs the user keeps a card whose session was answered out, and goes with
// the selected card when that one needs the user no more.
func TestNeedsYouFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	at := func(first string) panesMsg {
		return panesMsg{panes: map[string]rex.Pane{"s1": {State: first}, "s2": {State: "working"}, "s3": {State: commitReady}}}
	}
	m = update(m, at("blocked"))
	if m.setFilter(blocked); m.filter != blocked || order(m) != "c a" {
		t.Fatalf("filter %d shows %q", m.filter, order(m))
	}
	m = press(m, "g")
	if m = update(m, at("working")); m.filter != blocked || order(m) != "c" {
		t.Errorf("after an answer: filter %d shows %q", m.filter, order(m))
	}
	gone := at("working")
	gone.panes["s3"] = rex.Pane{State: "done"}
	// The selected card's commit was made, so the view goes with it to where it is now.
	if m = update(update(m, gone), gone); m.filter != open || m.selected().Name != "P-003 c" {
		t.Errorf("with nothing left to wait for: filter %d, selected %s", m.filter, m.selected().Name)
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
			Panes: func() (map[string]rex.Pane, error) { return nil, nil },
			Open:  func(project.Project, bool) (string, error) { return "", nil },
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
	at := func(states map[string]rex.Pane) panesMsg {
		panes := map[string]rex.Pane{}
		for _, session := range []string{"s1", "s2", "s3", "s4", "s5"} {
			panes[session] = rex.Pane{State: "idle"}
		}
		maps.Copy(panes, states)
		return panesMsg{panes: panes}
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
		{"one to commit", map[string]string{"s4": commitReady, "s3": "done", "s2": "working"}, "P-004 d"},
		{"one that failed", map[string]string{"s4": "error", "s3": "done", "s2": "working"}, "P-004 d"},
		{"none needs you", map[string]string{"s3": "done", "s2": "working"}, "P-003 c"},
		{"none is unread", map[string]string{"s2": "working"}, "P-002 b"},
		{"all are at rest", nil, "P-001 a"},
	} {
		states := map[string]rex.Pane{}
		for session, state := range step.states {
			states[session] = rex.Pane{State: state, Since: since}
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
	busy := at(map[string]rex.Pane{"s2": {State: "blocked", Since: since}})
	m := update(board("", false), panesMsg{panes: map[string]rex.Pane{}})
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
	if bare = update(bare, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked"}}}); bare.view != projectsView || bare.filter != everything {
		t.Errorf("a board without a look at the sessions opens on view %d, under filter %d", bare.view, bare.filter)
	}

	// The board that floats opens on the unread session, and closes when it opens it. The next
	// one is a new board, which finds that session at rest with the other four.
	unread := func(tabUp bool) panesMsg {
		return at(map[string]rex.Pane{"s3": {State: "done", Since: since, Active: tabUp}})
	}
	file := filepath.Join(t.TempDir(), "seen.json")
	m = update(board(file, true), unread(false))
	if out := ansi.Strip(m.render()); !up(m, "P-003 c") || !strings.Contains(out, "+ unread 1") {
		t.Fatalf("one unread: view %d with %+v selected:\n%s", m.view, m.selected(), out)
	}
	if _, closed := enter(m); !closed {
		t.Fatal("Once: the board stays after it opened the session")
	}
	m = update(board(file, true), unread(true))
	if out := ansi.Strip(m.render()); !up(m, "P-001 a") || strings.Contains(out, "+ unread") || !strings.Contains(out, "o idle 5") {
		t.Errorf("a new board after the session was opened: view %d with %+v selected:\n%s", m.view, m.selected(), out)
	}
	// A board that stays keeps the session selected, among those at rest.
	m, closed := enter(update(board(filepath.Join(t.TempDir(), "seen.json"), false), unread(false)))
	if m = update(m, unread(true)); closed || !up(m, "P-003 c") || strings.Contains(ansi.Strip(m.render()), "+ unread") {
		t.Errorf("a board that stays: closed %v, view %d, %+v selected:\n%s", closed, m.view, m.selected(), ansi.Strip(m.render()))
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
	at := func(first, second string) panesMsg {
		panes := map[string]rex.Pane{"s1": {State: first, Message: "ok?"}, "s2": {State: second}, "s3": {State: "blocked"}}
		if first == "closed" {
			delete(panes, "s1")
		}
		return panesMsg{panes: panes}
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
		{"its turn is over", "done", finished, "a"},
		{"nothing changed", "done", finished, "a"},
		{"it asks", "blocked", blocked, "c a"},
		{"it offers a commit, which the filter has too", commitReady, blocked, "c a"},
		{"it fails, which the filter has too", "error", blocked, "c a"},
		{"it works", "working", working, "b a"},
		{"it rests, which only the open ones have", "idle", open, "c b a"},
		{"Rex has no report of it", "", open, "c b a"},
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
	panes := panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked", Message: "ok?"}, "s2": {State: "blocked"}}}
	m = update(m, panes)
	m.setFilter(blocked)
	m.picked = key(m.all[0])
	if m.filter != blocked || m.selected().Name != "P-001 a" {
		t.Fatalf("filter %d, selected %s", m.filter, m.selected().Name)
	}
	m = press(m, clearKey)
	for _, what := range []string{"right after", "at the next look", "and the one after"} {
		if m.filter != blocked || m.selected().Name != "P-001 a" || !m.set["s1"] || order(m) != "b a" {
			t.Errorf("%s: filter %d shows %q with %s selected", what, m.filter, order(m), m.selected().Name)
		}
		m = update(m, panes)
	}
	// It leaves the filter with the selection, and n goes on with what does need you.
	if m = update(press(m, "n"), panes); m.selected().Name != "P-002 b" || order(m) != "b" {
		t.Errorf("after n: %s selected, %q shown", m.selected().Name, order(m))
	}
	// The last one that needs you: the view goes with it to what is unread.
	m = press(m, clearKey)
	for _, what := range []string{"right after", "at the next look"} {
		if m.filter != finished || m.selected().Name != "P-002 b" || order(m) != "b a" || m.count(blocked) != 0 {
			t.Errorf("the last one cleared, %s: filter %d shows %q with %s selected", what, m.filter, order(m), m.selected().Name)
		}
		m = update(m, panes)
	}
	// Taking one back there leaves the view with the other unread card.
	if m = press(m, clearKey); m.filter != finished || m.selected().Name != "P-002 b" || m.count(blocked) != 1 {
		t.Errorf("one taken back: filter %d, %s selected, %d need you", m.filter, m.selected().Name, m.count(blocked))
	}
	// Taking back the last unread one takes the view along, to what needs you.
	m.setFilter(finished)
	m = press(m, clearKey)
	if m.filter != blocked || m.selected().Name != "P-001 a" || m.count(blocked) != 2 {
		t.Errorf("the last one taken back: filter %d, %s selected, %d need you", m.filter, m.selected().Name, m.count(blocked))
	}
}

// A filter that lets nothing through gives way to the nearest one on its left that has cards,
// and to all cards at the end. The view that follows the selected card comes first.
func TestEmptiedFilterGoesToTheOneOnItsLeft(t *testing.T) {
	board := func(states map[string]string) (model, func(states map[string]string) panesMsg) {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active", "P-004 d": "active"}, Options{})
		for i := range m.all {
			m.all[i].Session = "s" + m.all[i].Name[4:5]
		}
		at := func(states map[string]string) panesMsg {
			panes := map[string]rex.Pane{}
			for session, state := range states {
				panes[session] = rex.Pane{State: state, Message: "ok?"}
			}
			return panesMsg{panes: panes}
		}
		m = update(m, at(states))
		m.setFilter(blocked)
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
	// One session in each state, under the filter of the one that needs you. Each step
	// closes the session of the selected card, which no filter then has, so nothing follows.
	m, at := board(map[string]string{"s1": "blocked", "s2": "done", "s3": "working", "s4": "idle"})
	if m.filter != blocked || m.selected().Name != "P-001 a" {
		t.Fatalf("starts with filter %d, %s selected", m.filter, m.selected().Name)
	}
	for _, step := range []struct {
		what     string
		states   map[string]string
		filter   filter
		selected string
	}{
		{"needs you empties", map[string]string{"s2": "done", "s3": "working", "s4": "idle"}, finished, "P-002 b"},
		{"unread empties", map[string]string{"s3": "working", "s4": "idle"}, working, "P-003 c"},
		{"working empties", map[string]string{"s4": "idle"}, open, "P-004 d"},
		{"open empties", map[string]string{}, everything, "P-004 d"},
	} {
		if m = update(m, at(step.states)); m.filter != step.filter || m.selected().Name != step.selected {
			t.Errorf("%s: filter %d with %s selected, want filter %d with %s", step.what, m.filter, m.selected().Name, step.filter, step.selected)
		}
	}
	// It passes over a filter that has nothing either.
	m, at = board(map[string]string{"s1": "blocked", "s4": "idle"})
	if m = update(m, at(map[string]string{"s4": "idle"})); m.filter != open || m.selected().Name != "P-004 d" {
		t.Errorf("with nothing unread or at work: filter %d with %s selected", m.filter, m.selected().Name)
	}
	// The selected card stays selected when the filter on the left has it: here one that
	// was cleared, and is unread, when the last other one that needs you is answered.
	m, at = board(map[string]string{"s1": "blocked", "s2": "blocked", "s3": "done"})
	m = press(pick(m, "P-001 a"), clearKey)
	if m.filter != blocked || m.selected().Name != "P-001 a" {
		t.Fatalf("cleared with another left: filter %d, %s selected", m.filter, m.selected().Name)
	}
	if m = update(m, at(map[string]string{"s1": "blocked", "s2": "working", "s3": "done"})); m.filter != finished || m.selected().Name != "P-001 a" || order(m) != "c a" {
		t.Errorf("the other one was answered: filter %d shows %q with %s selected", m.filter, order(m), m.selected().Name)
	}
	// Following the selected card comes first: it goes to where the card is, past what is unread.
	m, at = board(map[string]string{"s1": "blocked", "s2": "done", "s3": "working"})
	if m = update(m, at(map[string]string{"s1": "working", "s2": "done", "s3": "working"})); m.filter != working || m.selected().Name != "P-001 a" {
		t.Errorf("the selected card was answered: filter %d with %s selected", m.filter, m.selected().Name)
	}
	// A filter that the user picks while it has nothing gives way the same.
	m, _ = board(map[string]string{"s1": "blocked", "s3": "working"})
	if m.setFilter(finished); m.filter != working {
		t.Errorf("picking what is unread, with nothing unread: filter %d", m.filter)
	}
}

func TestNextBlockedBehindAFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked"}, "s2": {State: "working"}}})
	m.setFilter(working)
	if m = press(m, "n"); m.selected().Name != "P-001 a" {
		t.Errorf("selected %s, message %q", m.selected().Name, m.message)
	}
}

// typed sends text as the terminal does.
func typed(m model, text string) model {
	for _, r := range text {
		m = update(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestFind(t *testing.T) {
	opened := ""
	m, _ := newBoard(t, map[string]string{
		"P-002 Two gardens": "", "P-012 Rust 2 notes": "backlog", "P-020 Garden shed": "active", "P-021 Bread": "active",
	}, Options{Open: func(p project.Project, _ bool) (string, error) { opened = p.Name; return "", nil }})
	m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return p.Name == "P-021 Bread" })].Session = "s"
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s": {State: "working"}}})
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

// A click that selects a card must leave it under the pointer, for the second one of a double
// click.
func TestColumnsStayUnderThePointer(t *testing.T) {
	statuses := map[string]string{}
	for i := range 20 {
		statuses[fmt.Sprintf("P-%03d a project", i+1)] = []string{"", "backlog", "active", "waiting", "done"}[i%5]
	}
	m, _ := newBoard(t, statuses, Options{Panes: func() (map[string]rex.Pane, error) { return nil, nil }})
	m = onProjects(update(m, panesMsg{panes: map[string]rex.Pane{"loose": {Label: "notes"}}}))
	for _, width := range []int{60, 92, 110} {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		for start := range columns {
			from := m
			from.column = start
			from.selectCard(0)
			from.settle()
			for _, l := range from.lanes() {
				on := update(from, tea.MouseClickMsg{X: l.x + 2, Y: from.headerHeight() + 2, Button: tea.MouseLeft})
				if on.column != l.column || !slices.Equal(on.lanes(), from.lanes()) {
					t.Errorf("width %d, from column %d: a click on column %d moves %v to %v",
						width, start, l.column, from.lanes(), on.lanes())
				}
			}
		}
	}
}

func TestEdgesLeadToHiddenColumns(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "", "P-002 b": "backlog", "P-003 c": "active", "P-004 d": "done"}, Options{})
	m = update(m, tea.WindowSizeMsg{Width: 60, Height: 30})
	m = press(m, "l", "l") // to Done
	heading := func() string { return strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight()] }
	if !strings.HasPrefix(heading(), "< ") || strings.Contains(heading(), ">") {
		t.Fatalf("at the right end: %q", heading())
	}
	m = update(m, tea.MouseClickMsg{X: 0, Y: m.headerHeight(), Button: tea.MouseLeft})
	m = update(m, tea.MouseClickMsg{X: 0, Y: m.headerHeight(), Button: tea.MouseLeft})
	if m.column != unsorted || strings.HasPrefix(heading(), "< ") {
		t.Fatalf("the left edge leads to column %d: %q", m.column, heading())
	}
	x := strings.Index(heading(), ">")
	if x < 0 {
		t.Fatalf("no mark on the right: %q", heading())
	}
	if m = update(m, tea.MouseClickMsg{X: x, Y: m.headerHeight(), Button: tea.MouseLeft}); m.column <= backlog {
		t.Errorf("the right edge leads to column %d", m.column)
	}
}

func TestColumnsKeepTheirPlace(t *testing.T) {
	m, _ := newBoard(t, map[string]string{
		"P-001 a": "", "P-002 b": "", "P-003 c": "", "P-004 d": "active", "P-005 e": "done",
	}, Options{})
	m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return p.Name == "P-004 d" })].Session = "s4"
	m.place(m.all)
	for _, step := range []struct{ key, want string }{
		{"h", "P-003 c"}, // over the empty Backlog
		{"G", "P-001 a"},
		{"l", "P-004 d"},
		{"h", "P-001 a"},
		{"h", "P-001 a"}, // nothing further left
		{"l", "P-004 d"},
		{"l", "P-005 e"}, // over the empty Waiting
		{"l", "P-005 e"},
	} {
		if m = press(m, step.key); m.selected().Name != step.want {
			t.Fatalf("%s: selected %s, want %s", step.key, m.selected().Name, step.want)
		}
	}
	m.started = true // by the keys above, on a board that runs
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s4": {}}})
	if m = press(m, "tab"); m.selected().Name != "P-004 d" {
		t.Fatalf("the filter shows %s", m.selected().Name)
	}
	if m = press(m, "tab"); m.filter != everything || m.selected().Name != "P-005 e" {
		t.Errorf("after the filter: %s", m.selected().Name)
	}
}

func TestWheelScrollsUnderThePointer(t *testing.T) {
	statuses := map[string]string{"P-100 z": "active"}
	for i := range 20 {
		statuses[fmt.Sprintf("P-%03d a project", i+1)] = "backlog"
	}
	m, _ := newBoard(t, statuses, Options{})
	at := func(text string) (x, y int) {
		for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if before, _, found := strings.Cut(line, text); found {
				return ansi.StringWidth(before), y
			}
		}
		t.Fatalf("no %q on screen", text)
		return 0, 0
	}
	x, y := at("P-019")
	wheel := func(b tea.MouseButton) { m = update(m, tea.MouseWheelMsg{X: x, Y: y, Button: b}) }
	wheel(tea.MouseWheelDown)
	wheel(tea.MouseWheelDown)
	if m.selected().Name != "P-100 z" || m.first[backlog] != 2 {
		t.Fatalf("selected %s, first %d", m.selected().Name, m.first[backlog])
	}
	click := func(text string) {
		x, y := at(text)
		m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	click("P-018")
	wheel(tea.MouseWheelDown)
	if m.selected().Name != "P-017 a project" {
		t.Errorf("the selection left the screen: %s", m.selected().Name)
	}
	before := m.first[backlog]
	click("more below")
	if m.first[backlog] < before+3 {
		t.Errorf("a click on \"more below\" scrolls from %d to %d", before, m.first[backlog])
	}
	for range 30 {
		click("more above")
		if m.first[backlog] == 0 {
			break
		}
	}
	if m.first[backlog] != 0 {
		t.Errorf("clicks on \"more above\" end at %d", m.first[backlog])
	}
	click("P-100")
	x, y = at("P-100")
	m = update(m, tea.MouseClickMsg{X: x, Y: m.height - 4, Button: tea.MouseLeft})
	if m.selected().Name != "P-100 z" {
		t.Errorf("a click on nothing selects %s", m.selected().Name)
	}
}

func TestFooterNamesThePickedCard(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m = update(m, tea.WindowSizeMsg{Width: 92, Height: 30})
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if len(lines) != 30 {
		t.Fatalf("rendered %d lines in 30", len(lines))
	}
	if floorLine := lines[26]; floorLine != strings.Repeat(floor, 92) {
		t.Errorf("the line above the footer is %q, want a line across", floorLine)
	}
	// The number stands on a tag of its own, apart from the title.
	if strings.TrimRight(lines[27], " ") != " P-001  a" {
		t.Errorf("the selection reads %q", lines[27])
	}
	if lines[28] != "" {
		t.Errorf("the line between the selection and the keys reads %q, want it empty", lines[28])
	}
	// Its band runs across the board, which sets it apart from the keys.
	if w := lipgloss.Width(lines[27]); w != 92 {
		t.Errorf("the selection is %d wide, want the whole 92", w)
	}
	if !strings.HasPrefix(lines[29], "hjkl gG select"+keyGap+"HJKL move") {
		t.Errorf("the keys read %q", lines[29])
	}
}

func TestTellsTheTerminalWhenSomethingNeedsYou(t *testing.T) {
	panes := map[string]rex.Pane{"s1": {State: "working"}}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) { return panes, nil },
	})
	m.all[0].Session = "s1"
	m = update(m, panesMsg{panes: panes})
	if m.reported != "\x1b]7501;state=idle:app=proj\x1b\\" {
		t.Errorf("at work, the board reports %q", m.reported)
	}
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked"}}})
	want := "\x1b]7501;state=blocked:kind=question:app=proj:msg=" + base64.StdEncoding.EncodeToString([]byte("1 need you")) + "\x1b\\"
	if m.reported != want {
		t.Errorf("with a session that needs you, the board reports %q", m.reported)
	}
	if m = update(m, panesMsg{panes: panes}); m.reported != "\x1b]7501;state=idle:app=proj\x1b\\" {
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
		Panes:  func() (map[string]rex.Pane, error) { return nil, nil },
		Notify: func(n Notice) error { got = append(got, n); return nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	// send gives the board a look at the panes, and runs the notices it then asks for.
	send := func(states map[string]string) {
		m.panes = map[string]rex.Pane{}
		for session, state := range states {
			m.panes[session] = rex.Pane{State: state, Message: "approve Bash: ls"}
		}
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
		Panes:  func() (map[string]rex.Pane, error) { return nil, nil },
		Notify: func(n Notice) error { got = append(got, fmt.Sprintf("%s %d", n.Name, n.Count)); return nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	// look gives the board the panes, and returns the notices that it then gives.
	look := func(s1, s2 rex.Pane) []string {
		m.panes = map[string]rex.Pane{"s1": s1, "s2": s2}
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
	works, asks := rex.Pane{State: "working"}, rex.Pane{State: "blocked"}
	front := rex.Pane{State: "blocked", Active: true, Front: true}
	// A tab that is up in a session that no app shows is not in front.
	unwatched := rex.Pane{State: "blocked", Active: true}
	for _, step := range []struct {
		what   string
		s1, s2 rex.Pane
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
		{"it fails in front", rex.Pane{State: "error", Front: true}, works, nil},
		{"and offers a commit there", rex.Pane{State: commitReady, Front: true}, works, nil},
		{"which it then leaves", rex.Pane{State: commitReady}, works, []string{"P-001 a 1"}},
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
		if help := m.help(); lipgloss.Width(help) > width || !strings.Contains(help, "enter open") || !strings.HasSuffix(help, "q quit") {
			t.Errorf("width %d: %q", width, help)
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
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "working"}}})
	m.setFilter(working)
	m = update(m, tea.WindowSizeMsg{Width: 60, Height: minChipsHeight - 1})
	if out := ansi.Strip(m.render()); !strings.Contains(out, "only Working 1") {
		t.Errorf("the filter is not named:\n%s", out)
	}
}

// A terminal too low for the header keeps the filters, on one line, where a click reaches them.
func TestLowTerminalKeepsTheFilters(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) { return nil, nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	m = onProjects(update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "working"}, "s2": {State: "blocked"}, "s3": {State: "working"}}}))
	m.setFilter(blocked)
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if len(lines) != 20 {
		t.Fatalf("rendered %d lines in 20", len(lines))
	}
	// Nothing is unread, so that filter has no chip. The one of what needs you is on.
	if got := strings.TrimRight(lines[0], " "); got != " All 3   Open 3   Working 2   1 needs you" {
		t.Errorf("the first line reads %q", got)
	}
	if !strings.Contains(lines[1], "SESSIONS") || !strings.Contains(lines[1], "ACTIVE") || strings.Contains(lines[19], "only") {
		t.Errorf("under the filters come the headings, and the footer names no filter:\n%s", strings.Join(lines, "\n"))
	}
	tap := func(m model, text string) model {
		t.Helper()
		x := strings.Index(strings.Split(ansi.Strip(m.render()), "\n")[0], text)
		if x < 0 {
			t.Fatalf("no %q among the filters", text)
		}
		return update(m, tea.MouseClickMsg{X: x + 1, Y: 0, Button: tea.MouseLeft})
	}
	if m = tap(m, "Working"); m.filter != working || len(slices.Concat(m.cards...)) != 2 {
		t.Errorf("a click on Working: filter %d, %d cards", m.filter, len(slices.Concat(m.cards...)))
	}
	if m = tap(m, "needs you"); m.filter != blocked || len(slices.Concat(m.cards...)) != 1 {
		t.Errorf("a click on needs you: filter %d, %d cards", m.filter, len(slices.Concat(m.cards...)))
	}
	// A card is where it is drawn, under the filters.
	m = tap(m, "All")
	y := slices.IndexFunc(strings.Split(ansi.Strip(m.render()), "\n"), func(line string) bool { return strings.Contains(line, "P-002") })
	x := strings.Index(strings.Split(ansi.Strip(m.render()), "\n")[y], "P-002")
	if m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); m.selected().Name != "P-002 b" {
		t.Errorf("a click on P-002 selects %s", m.selected().Name)
	}
	// On a phone there is no room for all of them: what needs you stays, with the filter that is on.
	m = update(m, tea.WindowSizeMsg{Width: 30, Height: 20})
	if got := strings.TrimRight(strings.Split(ansi.Strip(m.render()), "\n")[0], " "); got != " All 3   1 needs you" {
		t.Errorf("in 30 columns the first line reads %q", got)
	}
	if m = tap(m, "needs you"); m.filter != blocked {
		t.Errorf("a click on needs you in 30 columns: filter %d", m.filter)
	}
	// With a little more room, the chips nearest to those come back first.
	m = update(m, tea.WindowSizeMsg{Width: 36, Height: 20})
	if got := strings.TrimRight(strings.Split(ansi.Strip(m.render()), "\n")[0], " "); got != " All 3   Working 2   1 needs you" {
		t.Errorf("in 36 columns the first line reads %q", got)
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
		Panes: func() (map[string]rex.Pane, error) { return nil, nil },
		Open: func(p project.Project, fresh bool) (string, error) {
			opened = append(opened, fmt.Sprintf("%s %v", p.Name, fresh))
			return "", nil
		},
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = onProjects(update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked", Message: "ok?"}, "s2": {State: "working"}}}))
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

	if m, _ = tap(m, "n needs you"); m.filter != blocked || m.selected().Name != "P-001 a" {
		t.Errorf("n: filter %d, selected %s", m.filter, m.selected().Name)
	}
	if m, _ = tap(m, "tab filter"); m.filter != everything {
		t.Errorf("tab: filter %d", m.filter)
	}
	m = pick(m, "P-001 a")
	if m, _ = tap(m, "c clear"); !m.set["s1"] {
		t.Errorf("c: the card is not cleared, and the board says %q", m.message)
	}
	if m, _ = tap(m, "c needs you again"); m.set["s1"] {
		t.Error("c on a cleared card: it is still cleared")
	}
	for hint, want := range map[string]string{"enter open": "P-001 a false", "f fresh": "P-001 a true"} {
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
	for _, text := range []string{"hjkl gG select", "HJKL move"} {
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
	if m, _ = tap(m, "/ find"); !m.finding {
		t.Fatal("/ does not start a search")
	}
	if next, cmd := tap(m, "arrows select"); cmd != nil || !next.finding {
		t.Error("a click on the arrows does something")
	}
	if m, _ = tap(m, "esc back to the board"); m.finding {
		t.Error("esc does not end the search")
	}
	m, _ = tap(m, "/ find")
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
	m = update(m, tea.WindowSizeMsg{Width: 16, Height: 30})
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if last := lines[len(lines)-1]; last != "enter open   ..." {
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
	all := m.chips()[everything]
	if on := update(typed(m, "/2"), tea.MouseClickMsg{X: all.x + 1, Y: m.chipRow(), Button: tea.MouseLeft}); on.finding || len(slices.Concat(on.cards...)) != 2 {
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

func TestSelectionFollowsARenamedFolder(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{})
	m = press(m, "j", "j")
	if err := os.Rename(m.selected().Dir, filepath.Join(root, "P-001 z")); err != nil {
		t.Fatal(err)
	}
	projects, err := project.Current(root)
	if err != nil {
		t.Fatal(err)
	}
	m.place(projects)
	if m.selected().Name != "P-001 z" {
		t.Errorf("selected %s", m.selected().Name)
	}
}

func TestDraggingACard(t *testing.T) {
	m, root := newBoard(t, map[string]string{
		"P-001 a": "backlog", "P-002 b": "backlog", "P-003 c": "backlog", "P-004 d": "active", "P-005 e": "done",
	}, Options{Open: func(p project.Project, _ bool) (string, error) {
		t.Errorf("a drag opened %s", p.Name)
		return "", nil
	}})
	at := func(text string) (int, int) {
		t.Helper()
		for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if x := strings.Index(line, text); x >= 0 && y >= m.headerHeight() {
				return ansi.StringWidth(line[:x]), y
			}
		}
		t.Fatalf("%s is not on the board", text)
		return 0, 0
	}
	drag := func(from, to string) {
		t.Helper()
		x, y := at(from)
		m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		x, y = at(to)
		m = update(m, tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
		next, cmd := m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		if cmd != nil {
			cmd()
		}
		m = next.(model)
	}
	names := func(column int) string {
		var all []string
		for _, p := range m.cards[column] {
			all = append(all, p.Name[4:5])
		}
		return strings.Join(all, "")
	}
	drag("P-003", "P-001")
	if names(backlog) != "213" {
		t.Errorf("down: %s", names(backlog))
	}
	drag("P-003", "P-002")
	if names(backlog) != "321" {
		t.Errorf("up: %s", names(backlog))
	}
	drag("P-003", "P-004")
	if p, err := project.Load(filepath.Join(root, "P-003 c")); err != nil || p.Status != "active" {
		t.Errorf("to another column: %q, %v", p.Status, err)
	}
	drag("P-001", "P-001")
	drag("P-003", "P-005")
	if names(backlog) != "21" || names(len(columns)-1) != "53" {
		t.Errorf("at the end: %s, %s", names(backlog), names(len(columns)-1))
	}
}

func TestComingBackAfterAMoveSelectsTheNextCard(t *testing.T) {
	m, _ := newBoard(t, map[string]string{
		"P-005 e": "", "P-004 d": "", "P-003 c": "", "P-002 b": "", "P-001 a": "backlog",
	}, Options{})
	m = press(m, "h", "g")
	for _, want := range []string{"P-004 d", "P-003 c", "P-002 b"} {
		if m = press(m, "L", "h"); m.selected().Name != want {
			t.Errorf("selected %s, want %s", m.selected().Name, want)
		}
	}
	m, _ = newBoard(t, map[string]string{"P-003 c": "", "P-002 b": "", "P-001 a": "active"}, Options{})
	if m = press(m, "h", "G", "L", "L", "h"); m.selected().Name != "P-003 c" {
		t.Errorf("after the last card: selected %s", m.selected().Name)
	}
}

func TestMovingBackToUnsortedRestoresTheStatus(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "someday"}, Options{})
	press(m, "L", "L", "H", "H")
	p, err := project.Load(filepath.Join(root, "P-001 a"))
	if err != nil || p.Status != "someday" {
		t.Errorf("status = %q, %v", p.Status, err)
	}
}

func TestLimits(t *testing.T) {
	const day = 24 * time.Hour
	resets := time.Now().Add(4*day + 4*time.Hour + 48*time.Minute + 30*time.Second) // 40% of the week is over
	limits := claude.Limits{At: time.Now(), Each: []claude.Limit{
		{Name: "All models", Used: 20, Resets: resets, Window: 7 * day},
		{Name: "Fable", Used: 35, Resets: resets, Window: 7 * day},
	}}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Limits: func(time.Duration) claude.Limits { return limits },
	})
	top := func() string {
		m = update(m, panesMsg{limits: m.opts.Limits(oldLimits)})
		return strings.Join(strings.Split(ansi.Strip(m.render()), "\n")[:maxMeters], "\n")
	}
	bar := func(used, later int) string {
		return strings.Repeat("\u2501", used) + strings.Repeat("\u2504", later) + strings.Repeat("\u2500", meterWidth-used-later)
	}
	out := top()
	for i, want := range []string{
		"PROJECTS",
		"Weekly limit, resets " + resets.Format("Mon 3 PM") + "  ",
		"All models  " + bar(4, 6) + "   20%  (~50% at reset)",
		"Fable       " + bar(7, 11) + "   35%  (~87% at reset)",
	} {
		if got := strings.Split(out, "\n")[i]; !strings.Contains(got, want) {
			t.Errorf("no %q in line %d of:\n%s", want, i, out)
		}
	}
	for i, end := range []string{"  4d 4h left", "(~50% at reset)", "(~87% at reset)"} {
		if line := strings.Split(out, "\n")[i+1]; !strings.HasSuffix(line, end+metersMargin) || ansi.StringWidth(line) != 130 {
			t.Errorf("line %d does not end at the margin with %q:\n%s", i+1, end, out)
		}
	}
	if strings.Contains(out, "ago") {
		t.Errorf("an age of fresh limits:\n%s", out)
	}

	limits.At = time.Now().Add(-25 * time.Minute)
	if out := top(); strings.Count(out, "25m ago   Weekly") != 1 {
		t.Errorf("no age in:\n%s", out)
	}
	limits.Each[1].Resets = time.Now().Add(-time.Second)
	if out := top(); strings.Contains(out, "Fable") {
		t.Errorf("after the reset of one:\n%s", out)
	}
	limits.Each[1].Resets = resets
	limits.Each = append([]claude.Limit{{Name: "5h", Used: 95, Resets: time.Now().Add(time.Hour), Window: 5 * time.Hour}}, limits.Each...)
	if lines := strings.Split(top(), "\n"); !strings.Contains(lines[0], "5h  ") || !strings.Contains(lines[0], "  resets ") || !strings.Contains(lines[1], "Weekly") {
		t.Errorf("the limit of 5 hours does not come first, with its own reset:\n%s", strings.Join(lines, "\n"))
	}
	limits.Each = append(limits.Each, limits.Each...)
	for _, width := range []int{200, minWordsWidth, minWordsWidth - 1, minMetersWidth, minMetersWidth - 1} {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		out := top()
		for line := range strings.Lines(out) {
			if ansi.StringWidth(strings.TrimSuffix(line, "\n")) > width {
				t.Errorf("wider than %d:\n%s", width, out)
			}
		}
		if got := strings.Contains(out, "%"); got != (width >= minMetersWidth) || !strings.Contains(out, "All 1") {
			t.Errorf("at %d, meters %v:\n%s", width, got, out)
		}
	}
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: minRoomyHeight})
	for _, tt := range []struct {
		each []claude.Limit
		want []string // on every line above the bar
	}{
		{limits.Each[1:3], []string{"", "PROJECTS|Weekly", "0 sessions", "All models", "All 1|Fable", ""}},
		{limits.Each[:3], []string{"5h", "PROJECTS|Weekly", "0 sessions", "All models", "All 1|Fable", ""}},
		{limits.Each[1:2], []string{"", "PROJECTS|Weekly", "0 sessions", "All models", "All 1", ""}},
		{nil, []string{"", "PROJECTS", "0 sessions", "", "All 1", ""}},
	} {
		limits.Each = tt.each
		top()
		lines := strings.Split(ansi.Strip(m.render()), "\n")
		for i, want := range tt.want {
			for part := range strings.SplitSeq(want, "|") {
				if !strings.Contains(lines[i], part) || want == "" && strings.TrimSpace(lines[i]) != "" {
					t.Errorf("roomy, line %d is %q, want %q", i, lines[i], want)
				}
			}
		}
		if !strings.Contains(lines[roomyLines], "\u2584") || !strings.Contains(lines[m.headerHeight()], "ACTIVE") {
			t.Errorf("the bar or the headings are not where the header ends:\n%s", strings.Join(lines[:m.headerHeight()+1], "\n"))
		}
		clicked := update(m, tea.MouseClickMsg{X: m.chips()[0].x + 1, Y: m.chipRow(), Button: tea.MouseLeft})
		if clicked.filter != m.chips()[0].filter {
			t.Error("a click on a filter misses it")
		}
	}
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 30})
	limits = claude.Limits{}
	if out := top(); strings.Contains(out, "%") || strings.Contains(out, "ago") || strings.Contains(out, "Weekly") {
		t.Errorf("without limits:\n%s", out)
	}
}

func TestOutlook(t *testing.T) {
	const day = 24 * time.Hour
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local) // a Friday
	m := model{background: color.Black}
	for name, tt := range map[string]struct {
		used   int
		passed time.Duration
		words  string
		color  hue
	}{
		"will last":         {20, 2 * day, "  (~70% at reset)", green},
		"will be close":     {25, 2 * day, "  (~87% at reset)", yellow},
		"will run out":      {60, 3 * day, "  (runs out Sun 12 PM)", red},
		"nearly used up":    {90, 6*day + 20*time.Hour, "  (~92% at reset)", red},
		"used up":           {100, 6 * day, "  (used up)", red},
		"too early to tell": {9, 12 * time.Hour, "", green},
		"not used":          {0, 3 * day, "", green},
	} {
		l := claude.Limit{Used: tt.used, Resets: now.Add(7*day - tt.passed), Window: 7 * day}
		got := ""
		for _, s := range m.outlook(l, now) {
			got += s.text
		}
		if got != tt.words {
			t.Errorf("%s: %q, want %q", name, got, tt.words)
		}
		if got := verdict(l, now); got != tt.color {
			t.Errorf("%s: color %v, want %v", name, got, tt.color)
		}
		// The number has the color of what is used, and the forecast only one that warns.
		full := m.ink(tt.color)
		if meter := m.meter(l, now); meter[0].style.GetForeground() != full || meter[3].style.GetForeground() != full {
			t.Errorf("%s: the bar and the number are not both %v", name, full)
		}
		if warns := m.forecastStyle(l, now).GetForeground() == full; warns != (tt.color != green) {
			t.Errorf("%s: the forecast is in full color: %v", name, warns)
		}
	}
}

func TestLimitsRefresh(t *testing.T) {
	calls := 0
	m := newModel(Options{RefreshLimits: func() error { calls++; return errors.New("signed out") }})
	m.limits.Looked = time.Now()
	if m.refreshLimits() != nil {
		t.Error("new limits are refreshed")
	}
	// The numbers of the status line are new, but lack the limits of single models.
	m.limits.At, m.limits.Looked = time.Now(), time.Now().Add(-refreshAfter)
	cmd := m.refreshLimits()
	if cmd == nil {
		t.Fatal("old limits are not refreshed")
	}
	m.asked = time.Time{}
	if m.refreshLimits() != nil {
		t.Error("two refreshes run at once")
	}
	m.asked = time.Now()
	if m = update(m, cmd()); calls != 1 || m.message != "" || m.refreshLimits() != nil {
		t.Errorf("after one that failed: %d calls, message %q, or another follows at once", calls, m.message)
	}
	if m.asked = time.Now().Add(-refreshAfter); m.refreshLimits() == nil {
		t.Error("no other try follows later")
	}
}

// atWork returns background tasks that run, by name.
func atWork(names ...string) []rex.Task {
	var tasks []rex.Task
	for _, name := range names {
		tasks = append(tasks, rex.Task{Name: name, State: "working"})
	}
	return tasks
}

// A session whose turn is over is at work while something that it started still runs, unless
// it waits for the user.
func TestBackgroundTasksKeepASessionAtWork(t *testing.T) {
	tasks := atWork("npm run dev", "go test ./...", "watch the log")
	said := claude.Activity{Text: "The server is up.", Steps: []claude.Step{{Text: "Edit old.go"}, {Said: true, Text: "The server is up."}}}
	asks, commits := said, said
	asks.Asks = true
	commits.Commit = claude.Commit{Title: "fix: Say why"}
	for name, tt := range map[string]struct {
		state string
		did   claude.Activity
		want  string
	}{
		"finished":               {"done", said, "working"},
		"idle":                   {"idle", said, "working"},
		"no report":              {"", said, "working"},
		"at work":                {"working", said, "working"},
		"failed":                 {"error", said, "error"},
		"asks for an approval":   {"blocked", said, "blocked"},
		"asks in plain text":     {"done", asks, "blocked"},
		"has a commit to make":   {"done", commits, commitReady},
		"finished, with no task": {"done", said, "done"},
	} {
		t.Run(name, func(t *testing.T) {
			pane := rex.Pane{State: tt.state, Tasks: tasks}
			if name == "finished, with no task" {
				pane.Tasks = nil
			}
			m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
				Panes:    func() (map[string]rex.Pane, error) { return map[string]rex.Pane{"s1": pane}, nil },
				Activity: func(string) claude.Activity { return tt.did },
			})
			m.all[0].Session = "s1"
			m.place(m.all)
			m = onProjects(update(m, m.loadPanes()()))
			if got := m.panes["s1"].State; got != tt.want {
				t.Fatalf("state %q, want %q", got, tt.want)
			}
			card := ansi.Strip(m.render())
			if pane.Tasks == nil {
				if strings.Contains(card, taskMark) {
					t.Errorf("a task on a card that has none:\n%s", card)
				}
				return
			}
			// Two lines at most: the first task, and a count of the rest.
			for _, want := range []string{taskMark + "npm run dev", taskMark + "2 more in the background"} {
				if !strings.Contains(card, want) {
					t.Errorf("no %q on the card:\n%s", want, card)
				}
			}
			if strings.Contains(card, "go test ./...") {
				t.Errorf("a third line of tasks:\n%s", card)
			}
			if tt.want != "working" {
				return
			}
			// The steps of a turn that is over are not what the session does now.
			note, step := spinner[0]+" in the background", true
			if tt.state == "working" {
				note, step = spinner[0]+" at work", false
			}
			if !strings.Contains(card, note) || strings.Contains(card, "Edit old.go") == step {
				t.Errorf("want %q, and the turn's last step left out: %v\n%s", note, step, card)
			}
		})
	}

	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "working", Tasks: tasks[:2]}}})
	card := ansi.Strip(m.render())
	if !strings.Contains(card, taskMark+"npm run dev") || !strings.Contains(card, taskMark+"go test ./...") {
		t.Errorf("two tasks have a line each:\n%s", card)
	}
	if m.count(working) != 1 || m.count(finished) != 0 {
		t.Errorf("working %d, finished %d", m.count(working), m.count(finished))
	}
}

// A background task that waits is named before the ones at work and says what it waits for.
// One that rests has no line. Neither keeps a session at work, and neither makes it wait.
func TestBackgroundTasksThatWaitOrRest(t *testing.T) {
	waiting := rex.Task{Name: "beta", State: "blocked", Note: "approve push"}
	resting := rex.Task{Name: "gamma", State: "idle"}
	show := func(pane rex.Pane) (model, string) {
		t.Helper()
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Panes: func() (map[string]rex.Pane, error) { return map[string]rex.Pane{"s1": pane}, nil },
		})
		m.all[0].Session = "s1"
		m.place(m.all)
		m = onProjects(update(m, m.loadPanes()()))
		return m, ansi.Strip(m.render())
	}

	m, card := show(rex.Pane{State: "done", Tasks: []rex.Task{waiting, resting}})
	if got := m.panes["s1"].State; got != "done" {
		t.Errorf("a session whose tasks wait or rest has the state %q, want done:\n%s", got, card)
	}
	if m.count(working) != 0 || m.count(blocked) != 0 {
		t.Errorf("working %d, needs you %d, want neither", m.count(working), m.count(blocked))
	}

	tasks := append(atWork("alpha", "delta"), resting, waiting)
	m, card = show(rex.Pane{State: "done", Tasks: tasks})
	if got := m.panes["s1"]; got.State != "working" || got.Kind != background {
		t.Errorf("a session with tasks at work has the state %q of the kind %q", got.State, got.Kind)
	}
	for _, want := range []string{taskMark + "beta" + waitsNote + ": approve push", taskMark + "2 more in the background"} {
		if !strings.Contains(card, want) {
			t.Errorf("no %q on the card:\n%s", want, card)
		}
	}
	if strings.Contains(card, "gamma") {
		t.Errorf("a task that rests has a line:\n%s", card)
	}

	waiting.Note = ""
	_, card = show(rex.Pane{State: "working", Tasks: []rex.Task{resting, waiting}})
	if !strings.Contains(card, taskMark+"beta"+waitsNote+"\n") && !strings.Contains(card, taskMark+"beta"+waitsNote+" ") {
		t.Errorf("no task that waits on the card:\n%s", card)
	}
	if strings.Contains(card, "in the background") {
		t.Errorf("a count of tasks where one has a line:\n%s", card)
	}

	// A query finds a card by any of its tasks.
	if said := m.says(m.all[0]); !strings.Contains(said, "gamma") || !strings.Contains(said, "beta") {
		t.Errorf("the card says %q, without its tasks that wait or rest", said)
	}
}

// The button says what a blocked session waits for, and opens the session all the same.
func TestButtonNamesWhatIsAsked(t *testing.T) {
	for kind, want := range map[string]string{
		"permission": approveButton, "question": answerButton, "auth": signInButton, "": answerButton, "other": answerButton,
	} {
		opened := false
		m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active"}, Options{
			Open: func(project.Project, bool) (string, error) { opened = true; return "", nil },
		})
		for i := range m.all {
			m.all[i].Session = m.all[i].Name
		}
		m = update(m, panesMsg{panes: map[string]rex.Pane{"P-001 a": {State: "blocked", Kind: kind, Message: "approve Bash: ls"}}})
		for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if x := strings.Index(line, want); x >= 0 {
				click := tea.MouseClickMsg{X: x + lipgloss.Width(want) - 1, Y: y, Button: tea.MouseLeft}
				if _, cmd := update(m, click).Update(tea.MouseReleaseMsg(click)); cmd != nil {
					cmd()
				}
			}
		}
		if !opened {
			t.Errorf("kind %q: no %q button that opens the session", kind, want)
		}
	}
	// A kind names the button of a blocked session only.
	if got := buttonOf(rex.Pane{State: "error", Kind: "permission"}); got != failedButton {
		t.Errorf("a failed session has the button %q", got)
	}
	if got := buttonOf(rex.Pane{State: "working", Kind: background}); got != "" {
		t.Errorf("a session at work has the button %q", got)
	}
}

// A query also finds a card by what the card tells of its open session.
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
	m = update(m, panesMsg{
		panes: map[string]rex.Pane{
			"s1":    {State: "done", Label: "K1 - Newsletter form"},
			"s2":    {State: "blocked", Message: "approve Bash: go test ./oven"},
			"s3":    {State: "working", Tasks: atWork("npm run dev")},
			"loose": {State: "done", Label: "scratch"},
		},
		did: map[string]claude.Activity{
			"s1":    {Text: "The subscribe page is live."},
			"s3":    {Text: "Planting the tomatoes.", Dir: "/work/Greenhouse", Branch: "raised-beds"},
			"s4":    {Text: "Nobody sees this: the session is not open."},
			"loose": {Text: "Counted the spoons.", Dir: "/work/Kitchen"},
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
		"spoons":          "scratch",       // a session without a project
		"kitchen":         "scratch",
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

// A recap is shown on the card of a session whose turn is over, and changes nothing else:
// what it says is next never makes a session need the user.
func TestRecapIsOnlyShown(t *testing.T) {
	about, next, said := "Painting the boat for the regatta.", "Tell me which colour you want?", "The hull is dry."
	recapped := claude.Activity{Text: said, About: about, Next: next}
	stale := claude.Activity{Text: said, About: about}
	for name, tt := range map[string]struct {
		state      string
		did        claude.Activity
		want, lack []string
	}{
		"finished":                 {"done", recapped, []string{about, nextLabel + next}, []string{said}},
		"idle":                     {"idle", recapped, []string{about, nextLabel + next}, []string{said}},
		"no report":                {"", recapped, []string{about, nextLabel + next}, []string{said}},
		"finished, said since":     {"done", stale, []string{about, said}, []string{nextLabel}},
		"finished, only a step":    {"done", claude.Activity{Text: said, Next: next}, []string{nextLabel + next}, []string{said}},
		"finished, without recaps": {"done", claude.Activity{Text: said}, []string{said}, []string{nextLabel}},
		"at work":                  {"working", recapped, []string{said}, []string{about, nextLabel}},
		"asks for an approval":     {"blocked", recapped, nil, []string{about, nextLabel}},
		"failed":                   {"error", recapped, nil, []string{about, nextLabel}},
	} {
		t.Run(name, func(t *testing.T) {
			notices := 0
			m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
				Panes:    func() (map[string]rex.Pane, error) { return map[string]rex.Pane{"s1": {State: tt.state}}, nil },
				Activity: func(string) claude.Activity { return tt.did },
				Notify:   func(Notice) error { notices++; return nil },
			})
			m.all[0].Session = "s1"
			m.place(m.all)
			m = update(m, m.loadPanes()())
			if got := m.panes["s1"].State; got != tt.state {
				t.Errorf("state %q, want it left at %q", got, tt.state)
			}
			if isOver(tt.state) && (m.count(blocked) != 0 || notices != 0) {
				t.Errorf("a recap made a session need the user: %d counted, %d notices", m.count(blocked), notices)
			}
			card := ansi.Strip(onProjects(m).render())
			for _, want := range tt.want {
				if !strings.Contains(card, want) {
					t.Errorf("no %q on the card:\n%s", want, card)
				}
			}
			for _, lack := range tt.lack {
				if strings.Contains(card, lack) {
					t.Errorf("%q on the card:\n%s", lack, card)
				}
			}
		})
	}
}

// A long recap takes two lines for what the session is about and two for the next step.
func TestRecapIsCutOff(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 60))
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, panesMsg{
		panes: map[string]rex.Pane{"s1": {State: "done"}},
		did:   map[string]claude.Activity{"s1": {Text: "said", About: long, Next: long}},
	})
	m.setFilter(everything)
	about, next := 0, 0
	for _, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		switch {
		case !strings.Contains(line, "word"):
		case next > 0 || strings.Contains(line, nextLabel):
			next++
		default:
			about++
		}
	}
	if about != maxAboutLines || next != maxNextLines {
		t.Errorf("%d lines of what it is about and %d of the next step", about, next)
	}
}
