package board

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

func TestFailedLookKeepsSessions(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) { return nil, nil },
	})
	panes := map[string]rex.Pane{"s": {ID: "b", Label: "loose", State: "working"}}
	m = update(m, panesMsg{panes: panes})
	m = update(m, panesMsg{err: errors.New("rex ls: timed out")})
	if len(m.panes) != 1 || !m.failed {
		t.Errorf("panes = %v, failed = %v; want the last known sessions and an error", m.panes, m.failed)
	}
	m = update(m, panesMsg{panes: panes})
	if m.failed || m.message != "" {
		t.Errorf("%q still shows after the next look succeeded", m.message)
	}
}

func TestRecoveredLookKeepsOtherErrors(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m = update(m, openedMsg{err: errors.New("no checkpoint")})
	m = update(m, panesMsg{})
	m = update(m, m.loadProjects()())
	if m.message != "no checkpoint" {
		t.Errorf("message = %q", m.message)
	}
}

func TestUnreadableProjectLeavesTheOthers(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "done"}, Options{})
	if err := os.Chmod(filepath.Join(root, "P-002 b", "README.md"), 0); err != nil {
		t.Fatal(err)
	}
	p := project.Project{Dir: filepath.Join(root, "P-001 a")}
	if err := p.SetStatus(project.Waiting); err != nil {
		t.Fatal(err)
	}
	m = update(m, m.loadProjects()())
	if len(m.cards[waiting]) != 1 || !m.failed {
		t.Errorf("waiting = %v, failed = %v; want the change and an error", m.cards[waiting], m.failed)
	}
}

// Holds: a move onto a folder that was archived meanwhile fails, says so, and changes nothing.
func TestMoveOfArchivedProject(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if err := os.Rename(filepath.Join(root, "P-001 a"), filepath.Join(root, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	m = press(m, "L")
	if !m.failed || len(m.cards[active]) != 1 {
		t.Errorf("message = %q, cards = %v", m.message, m.cards)
	}
	if _, err := os.Stat(filepath.Join(root, "P-001 a")); err == nil {
		t.Error("the old folder came back")
	}
}

// Holds: a load that began before a move does not undo it on screen.
func TestSlowLoadAfterMove(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	slow := m.loadProjects()()
	m = update(press(m, "L"), slow)
	if len(m.cards[waiting]) != 1 {
		t.Errorf("cards = %v", m.cards)
	}
}
