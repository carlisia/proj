package board

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

func TestFailedLookKeepsSessions(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]rex.OpenSession, error) { return nil, nil },
	})
	sessions := map[string]rex.OpenSession{"s": {Pane: "b", Label: "no project", State: "working"}}
	m = update(m, sessionsMsg{sessions: sessions})
	m = update(m, sessionsMsg{err: errors.New("rex ls: timed out")})
	if len(m.sessions) != 1 || !m.failed {
		t.Errorf("sessions = %v, failed = %v; want the last known sessions and an error", m.sessions, m.failed)
	}
	m = update(m, sessionsMsg{sessions: sessions})
	if m.failed || m.message != "" {
		t.Errorf("%q still shows after the next look succeeded", m.message)
	}
}

func TestRecoveredLookKeepsOtherErrors(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m = update(m, openedMsg{err: errors.New("no checkpoint")})
	m = update(m, sessionsMsg{})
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

// A session that failed can go no further without the user, as one that asks.
func TestFailedSessionNeedsYou(t *testing.T) {
	var got []Notice
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]rex.OpenSession, error) { return nil, nil },
		Notify:   func(n Notice) error { got = append(got, n); return nil },
	})
	m.all[0].Session = "s1"
	m = update(m, sessionsMsg{sessions: map[string]rex.OpenSession{"s1": {State: "working"}}})
	m = update(m, sessionsMsg{sessions: map[string]rex.OpenSession{"s1": {State: "error", Message: "API error"}}})
	if cmd := m.notify(); cmd != nil {
		cmd()
	}
	// Update gave the notice already, as a command that this test has not run.
	if n := m.count(needsYou); n != 1 {
		t.Errorf("%d sessions need you, want the one that failed", n)
	}
	if !m.told["s1/error"] {
		t.Errorf("no notice was due for it: %v", m.told)
	}
	if m = press(m, "n"); m.message == "nothing needs you" {
		t.Error("n finds nothing that needs you")
	}
	if !strings.Contains(m.reported, "state=blocked") {
		t.Errorf("the board reports %q", m.reported)
	}
	if !strings.Contains(m.render(), "Open") {
		t.Error("the card has no button")
	}
}

// A notice whose command failed is given again, and no more once it went through.
func TestFailedNoticeIsGivenAgain(t *testing.T) {
	was := retryAfter
	retryAfter = 0
	t.Cleanup(func() { retryAfter = was })
	calls, down := 0, true
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]rex.OpenSession, error) { return nil, nil },
		Notify: func(Notice) error {
			if calls++; down {
				return errors.New("network is down")
			}
			return nil
		},
	})
	m.all[0].Session = "s1"
	// look gives the board the sessions, and runs the notice it then asks for. The answer goes
	// to handle, since Update would ask for the next notice and leave it for the program to run.
	look := func(state string) {
		m.meet(map[string]rex.OpenSession{"s1": {State: state}}, nil)
		if cmd := m.notify(); cmd != nil {
			m, _ = m.handle(cmd())
		}
	}
	look("working")
	look("blocked")
	if calls != 1 || !m.failed {
		t.Fatalf("%d calls, failed = %v; want one call and its error", calls, m.failed)
	}
	if look("blocked"); calls < 2 {
		t.Fatalf("%d calls; the notice that failed was not given again", calls)
	}
	down = false
	look("blocked")
	sent := calls
	if look("blocked"); calls != sent {
		t.Errorf("%d calls after the notice went through, want %d", calls, sent)
	}

	// It gives up after notifyTries, and a session that needs nothing has none to give.
	calls, down = 0, true
	look("working")
	for range notifyTries + 3 {
		look("blocked")
	}
	if calls != notifyTries {
		t.Errorf("%d calls for a command that keeps failing, want %d", calls, notifyTries)
	}
}

// A session without a report, or with a state that the board does not know, may need the
// user, so its card must not say that it is idle.
func TestUnknownStateIsNotOpen(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{
		Sessions: func() (map[string]rex.OpenSession, error) { return nil, nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = onProjects(update(m, sessionsMsg{sessions: map[string]rex.OpenSession{"s1": {}, "s2": {State: "paused\x1b[2J for a quota that is gone"}, "s3": {State: "idle"}}}))
	out := ansi.Strip(m.render())
	for _, want := range []string{"? no report", "? paused for a ...", "? unknown 2"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is not on the board", want)
		}
	}
	if n := strings.Count(out, "o idle"); n != 2 {
		t.Errorf("idle is on the board %d times, want the card of the one that is and its count", n)
	}
}

// What a session without a report does is not known, so its card has no bar of a color, as a
// card without a session has none. The gray bar is for a session that reports that it rests.
func TestNoReportHasNoBar(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m = update(m, tea.BackgroundColorMsg{Color: lipgloss.Color("#121620")})
	title := func(sessions map[string]rex.OpenSession) string {
		m = update(m, sessionsMsg{sessions: sessions})
		first, _, _ := strings.Cut(m.renderCard(*m.selected(), 40, false), "\n")
		return first
	}
	closed := title(nil)
	if got := title(map[string]rex.OpenSession{"s1": {}}); got != closed {
		t.Errorf("a card without a report has a bar:\n%s\n%s", got, closed)
	}
	if got := title(map[string]rex.OpenSession{"s1": {State: "paused"}}); got != closed {
		t.Errorf("a card with a state that is not known has a bar:\n%s\n%s", got, closed)
	}
	if title(map[string]rex.OpenSession{"s1": {State: "idle"}}) == closed {
		t.Error("a session at rest has no bar")
	}
}

// A board that has its sessions before its projects gives no notice for what needed the user
// all along: what it counts from is the first look with both.
func TestNoNoticeUntilAllIsLoaded(t *testing.T) {
	var got []string
	loaded, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	loaded.all[0].Session = "s1"
	m := newModel(Options{
		Load:     func() ([]project.Project, error) { return loaded.all, nil },
		Sessions: func() (map[string]rex.OpenSession, error) { return nil, nil },
		Notify:   func(n Notice) error { got = append(got, n.Name); return nil },
	})
	give := func() {
		if cmd := m.notify(); cmd != nil {
			if several, ok := cmd().(tea.BatchMsg); ok {
				for _, c := range several {
					c()
				}
			}
		}
	}
	asks := rex.OpenSession{State: "blocked", Message: "approve Bash: ls"}
	m.meet(map[string]rex.OpenSession{"s1": asks, "s2": asks}, nil)
	give()
	m.place(loaded.all)
	give()
	if len(got) != 0 {
		t.Errorf("the projects load after the sessions: notices for %q", got)
	}
	m.meet(map[string]rex.OpenSession{"s1": asks, "s2": asks, "s3": {State: "blocked", Label: "C1 - new"}}, nil)
	if give(); !slices.Equal(got, []string{"C1 - new"}) {
		t.Errorf("a session asks after that: notices for %q", got)
	}
}
