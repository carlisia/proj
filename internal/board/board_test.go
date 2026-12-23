package board

import (
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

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
		next, _ := m.press(k)
		m = next.(model)
	}
	return m
}

func TestMoveWritesStatus(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "", "P-002 b": "active"}, Options{})
	if got := m.selected().Name; got != "P-002 b" {
		t.Fatalf("starts on %s", got)
	}
	m = press(m, "h", "h", "H")
	if m.column != 0 || m.selected().Name != "P-001 a" {
		t.Fatalf("selected column %d", m.column)
	}
	stale := m.loadProjects()()
	m = press(m, "L", "L", "L")
	m = update(m, stale)
	if m.column != 3 || m.selected().Name != "P-001 a" {
		t.Errorf("after moving: column %d, %+v", m.column, m.selected())
	}
	p, err := project.Load(filepath.Join(root, "P-001 a"))
	if err != nil || p.Status != project.Waiting {
		t.Errorf("status on disk = %q, %v", p.Status, err)
	}
	m = press(m, "L", "L", "H", "H", "H", "H", "H")
	p, err = project.Load(filepath.Join(root, "P-001 a"))
	if err != nil || m.column != 0 || p.Status != "" {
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
	if m.column != 4 || m.selected().Name != "P-001 a" {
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
	next, cmd := m.press("enter")
	next, quit := next.Update(cmd())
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
	m.cards[2][0].Session = "s1"
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "blocked"}}})
	if out := ansi.Strip(m.render()); !strings.Contains(out, "! needs you") {
		t.Errorf("no badge in:\n%s", out)
	}
}

func TestSelectedCardKeepsBadgeColor(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.cards[2][0].Session = "s1"
	m = update(m, panesMsg{panes: map[string]rex.Pane{"s1": {State: "done"}}})
	m = update(m, tea.BackgroundColorMsg{Color: color.Black})
	want := badges["done"].color.Background(m.tint).Render("+ finished")
	if out := m.render(); m.tint == nil || !strings.Contains(out, want) {
		t.Errorf("no %q in:\n%q", want, out)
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
