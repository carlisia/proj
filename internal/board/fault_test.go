package board

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

func TestFailedLookKeepsSessions(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
	})
	sessions := map[string]sessions.OpenSession{"s": {Pane: "b", Label: "no project", State: "working"}}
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

// A look that has had no answer for half a minute has a line in the footer, after what is selected,
// with how long it is. The line goes when the look answers.
func TestTheFooterSaysThatALookDoesNotAnswer(t *testing.T) {
	atOneMoment(t, func(t *testing.T) {
		board, _ := listBoard(t)
		board = update(board, tea.WindowSizeMsg{Width: 160, Height: 40})
		for what, look := range map[string]struct{ starts, answers tea.Msg }{
			"projects": {loadProjectsMsg{}, projectsMsg{projects: board.all, edits: board.edits}},
			"sessions": {loadSessionsMsg{}, listLook()},
		} {
			m := update(board, look.starts)
			time.Sleep(29 * time.Second)
			if said := footerSays(m); said != nil {
				t.Errorf("%s: after 29s the footer says %q", what, said)
			}
			for _, waited := range []string{"30s", "1m"} {
				time.Sleep(time.Second)
				if said := footerSays(m); len(said) != 1 || !strings.HasSuffix(said[0], "   "+what+" not read for "+waited) || !strings.HasPrefix(said[0], m.name(*m.selected())) {
					t.Errorf("%s: the footer says %q, want that it was not read for %s", what, said, waited)
				}
				time.Sleep(29 * time.Second)
			}
			if said := footerSays(update(m, look.answers)); said != nil {
				t.Errorf("%s: after the answer the footer says %q", what, said)
			}
		}
	})
}

// The first look can be the one that never answers. The terminal gets what the footer says of it, and
// how long it has been, with nothing else to draw the board for.
func TestALookThatNeverAnswersShows(t *testing.T) {
	atOneMoment(t, func(t *testing.T) {
		up, _ := listBoard(t)
		first := func() model {
			return update(newModel(up.opts), tea.WindowSizeMsg{Width: 130, Height: 30})
		}
		for what, tt := range map[string]struct {
			board func() model
			want  string
		}{
			"the first at the projects": {func() model { return update(first(), listLook()) }, "projects"},
			"the first at the sessions": {func() model { return update(first(), projectsMsg{projects: up.all}) }, "sessions"},
			"both first ones":           {first, "projects"},
			"both later ones":           {func() model { return update(update(up, loadProjectsMsg{}), loadSessionsMsg{}) }, "projects"},
		} {
			m := tt.board()
			for waited := slowLook / 3; waited <= 2*slowLook; waited += slowLook / 3 {
				_ = m.View()
				time.Sleep(slowLook / 3)
				m = update(m, slowMsg{})
				if again := m.drawn.text == ""; again != (waited >= slowLook) {
					t.Errorf("%s: a wait of %s has the board drawn again: %v", what, waited, again)
				}
				shows := strings.Contains(ansi.Strip(m.View().Content), tt.want+" not read for "+age(waited))
				if shows != (waited >= slowLook) {
					t.Errorf("%s, after %s: %v, want %v", what, waited, shows, !shows)
				}
			}
		}
	})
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
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
		Notify:   func(n Notice) error { got = append(got, n); return nil },
	})
	m.all[0].Session = "s1"
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "working"}}})
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "error", Message: "API error"}}})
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
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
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
		m.meet(map[string]sessions.OpenSession{"s1": {State: state}}, nil)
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
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
	})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = onProjects(update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {}, "s2": {State: "paused\x1b[2J for a quota that is gone"}, "s3": {State: "idle"}}}))
	out := aboveFloor(m)
	for _, want := range []string{"? no report", "? paused for a ..."} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is not on the board", want)
		}
	}
	if got, want := viewsText(m), "SESSIONS 3  ! 0  * 0  + 0  o 1  \u2502  PROJECTS 3  ! 0  * 0  + 0  o 1"; got != want {
		t.Errorf("the counts are %q, want %q", got, want)
	}
	if n := strings.Count(out, "o idle"); n != 1 {
		t.Errorf("idle is on the board %d times, want the card of the one that is", n)
	}
}

// What a session does is not known without a report, or with a state that the board does not know,
// so the stripe of its card is that of a session that is idle, selected or not.
func TestNoReportHasAGrayStripe(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.background = color.Black
	for _, picked := range []bool{false, true} {
		side := func(state string) (cells []cell) {
			m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: state}}})
			for _, line := range screenCells(m.renderCard(*m.selected(), 40, picked)) {
				cells = append(cells, line[0])
			}
			return cells
		}
		idle := side("idle")
		for _, state := range []string{"", "paused"} {
			if got := side(state); !slices.Equal(got, idle) {
				t.Errorf("selected %v, a card of a session that reports %q has the left side %+v, want %+v", picked, state, got, idle)
			}
		}
		if slices.Equal(side("done"), idle) {
			t.Errorf("selected %v, an unread session has the stripe of one that is idle", picked)
		}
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
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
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
	asks := sessions.OpenSession{State: "blocked", Message: "approve Bash: ls"}
	m.meet(map[string]sessions.OpenSession{"s1": asks, "s2": asks}, nil)
	give()
	m.place(loaded.all)
	give()
	if len(got) != 0 {
		t.Errorf("the projects load after the sessions: notices for %q", got)
	}
	m.meet(map[string]sessions.OpenSession{"s1": asks, "s2": asks, "s3": {State: "blocked", Label: "C1 - new"}}, nil)
	if give(); !slices.Equal(got, []string{"C1 - new"}) {
		t.Errorf("a session asks after that: notices for %q", got)
	}
}

// The error of what the user did comes back once the errors of the looks and loads that came over
// it are gone, and as an error. The next key takes it down.
func TestAnErrorOutlastsThoseThatNoKeyLedTo(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m = update(m, openedMsg{err: errors.New("no checkpoint")})
	m = update(m, sessionsMsg{err: errors.New("rex ls: timed out")})
	if !m.failed || m.message != "rex ls: timed out" {
		t.Fatalf("while the look fails: %q, failed = %v", m.message, m.failed)
	}
	m = update(m, projectsMsg{err: errors.New("no folder"), edits: m.edits})
	m = update(m, sessionsMsg{})
	if m.message != "no folder" {
		t.Fatalf("while the load fails: %q", m.message)
	}
	m = update(m, m.loadProjects()())
	if !m.failed || m.message != "no checkpoint" {
		t.Errorf("after both succeed: %q, failed = %v; want the error of the key", m.message, m.failed)
	}
	if m = press(m, "j"); m.failed || m.message != "" {
		t.Errorf("after a key: %q, failed = %v", m.message, m.failed)
	}
}

// An error of the user's own that reads like the one of the last look stays when a look succeeds.
func TestTheSameErrorFromAKeyStays(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	fault := errors.New("rex: timed out")
	m = update(update(m, sessionsMsg{err: fault}), openedMsg{err: fault})
	if m = update(m, sessionsMsg{}); !m.failed || m.message != fault.Error() {
		t.Errorf("%q, failed = %v; want the error of the key", m.message, m.failed)
	}
}
