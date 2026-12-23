package board

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

func TestMoveWritesStatus(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "", "P-002 b": "active"}, Options{})
	if got := m.selected().Name; got != "P-002 b" {
		t.Fatalf("starts on %s", got)
	}
	m = press(m, "h", "h", "H")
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
			return claude.Activity{Text: "All done.", Steps: []claude.Step{{Command: true, Text: "go test"}}}
		},
	})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, m.loadPanes()())
	if out := ansi.Strip(m.render()); !strings.Contains(out, "Which color?") || strings.Contains(out, "All done.") {
		t.Errorf("blocked:\n%s", out)
	}
	m.panes["s1"] = rex.Pane{State: "working", Message: "Which color?"}
	if out := ansi.Strip(m.render()); strings.Contains(out, "Which color?") || !strings.Contains(out, "$ go test") {
		t.Errorf("working:\n%s", out)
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
	for _, want := range []string{"P-003 c", "P-001 a", "P-003 c"} {
		if m = press(m, "n"); m.selected().Name != want {
			t.Fatalf("selected %s, want %s", m.selected().Name, want)
		}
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
			if y < m.headerHeight() || y >= m.height-2 || !strings.HasPrefix(line[x:], "P-0") {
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
			_, cmd := on.Update(click)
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
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked"}, "s3": {State: "done"}}})
	shown := func() int { return len(slices.Concat(m.cards...)) }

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
	if m = update(m, tea.MouseClickMsg{X: all.x + 1, Y: chipRow, Button: tea.MouseLeft}); shown() != 3 {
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
			_, cmd := m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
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
	m = update(m, panesMsg{panes: panes})
	m.setFilter(everything)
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
	out := ansi.Strip(m.render())
	for _, want := range []string{"SESSIONS 2", "A2  ! needs you", "Fix the login", "approve Bash: ls", "Claude session"} {
		if !strings.Contains(out, want) {
			t.Errorf("the board lacks %q:\n%s", want, out)
		}
	}
	for _, k := range []string{"H", "L", "J", "K", "f"} {
		if m = press(m, k); m.column != sessions || m.selected().Session != "s2" || m.message == "" {
			t.Errorf("%s: column %d, %+v, message %q", k, m.column, m.selected(), m.message)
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
	if ask := bold.Foreground(yellow.text).Reverse(true).Render("ok?"); !strings.Contains(m.renderCard(p, 40, true), ask) {
		t.Error("what Claude asks for loses its color")
	}
}

func TestStartsOnWorking(t *testing.T) {
	statuses := map[string]string{"P-001 a": "backlog", "P-002 b": "active"}
	busy := panesMsg{panes: map[string]rex.Pane{"s1": {State: "working"}}}
	idle := panesMsg{panes: map[string]rex.Pane{"s1": {State: "idle"}}}
	board := func() model {
		m, _ := newBoard(t, statuses, Options{})
		for i := range m.all {
			m.all[i].Session = "s" + m.all[i].Name[4:5]
		}
		return m
	}

	m := update(board(), busy)
	if m.filter != working || m.selected() == nil || m.selected().Name != "P-001 a" {
		t.Errorf("panes last: filter %d, selected %+v", m.filter, m.selected())
	}
	if m = update(press(m, "shift+tab", "shift+tab"), busy); m.filter != everything {
		t.Errorf("the next look at the sessions changes the filter to %d", m.filter)
	}

	loaded := board().all
	m = update(newModel(Options{}), tea.WindowSizeMsg{Width: 130, Height: 30})
	m = update(update(m, busy), projectsMsg{projects: loaded})
	if m.filter != working || m.selected() == nil || m.selected().Name != "P-001 a" {
		t.Errorf("projects last: filter %d, selected %+v", m.filter, m.selected())
	}

	if m = update(update(board(), idle), busy); m.filter != everything {
		t.Errorf("work that begins later changes the filter to %d", m.filter)
	}
	m = update(board(), tea.KeyPressMsg{Code: 'j', Text: "j"})
	if m = update(m, busy); m.filter != everything {
		t.Errorf("the filter changes to %d after a key press", m.filter)
	}
}
