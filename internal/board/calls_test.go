package board

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// lates has what a board that ended gave Options.Late, as "text/error".
type lates []string

func (l *lates) add(text string, err error) { *l = append(*l, fmt.Sprintf("%s/%v", text, err)) }

// A board that quits waits for what it is opening, and hands on the outcome that it never showed.
func TestQuittingWaitsForWhatIsBeingOpened(t *testing.T) {
	for want, answer := range map[string]struct {
		text string
		err  error
	}{"opened/<nil>": {"opened", nil}, "/no tab": {"", errors.New("no tab")}} {
		begun, goOn := make(chan struct{}), make(chan struct{})
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{Open: func(project.Project, bool) (string, error) {
			close(begun)
			<-goOn
			return answer.text, answer.err
		}})
		m, open := m.press(openKey)
		go open()
		<-begun
		if _, quit := m.press(quitKey); quit == nil {
			t.Fatal("q does not quit")
		}
		time.AfterFunc(20*time.Millisecond, func() { close(goOn) })
		var got lates
		if m.calls.wait(got.add); !slices.Equal(got, lates{want}) {
			t.Errorf("the caller hears %q, want %q", got, want)
		}
	}
}

// What the board showed is not said again, and what had not begun when it quit does not begin.
func TestQuittingLeavesTheRest(t *testing.T) {
	opened := 0
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{Open: func(project.Project, bool) (string, error) {
		opened++
		return "opened", nil
	}})
	m, open := m.press(openKey)
	m = update(m, open())
	m, open = m.press(openKey)
	var got lates
	if m.calls.wait(got.add); len(got) != 0 {
		t.Errorf("the caller hears %q again", got)
	}
	if msg := open(); msg != nil || opened != 1 {
		t.Errorf("after the end %d were opened, with %v", opened, msg)
	}
}

// A board that closes because it opened something takes its footer with it, so the caller says it.
func TestClosingOnceOpenedHandsOnTheText(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{Once: true, Open: func(project.Project, bool) (string, error) { return "opened", nil }})
	m, open := m.press(openKey)
	m, quit := m.handle(open())
	if quit == nil {
		t.Fatal("the board stays")
	}
	var got lates
	if m.calls.wait(got.add); !slices.Equal(got, lates{"opened/<nil>"}) {
		t.Errorf("the caller hears %q", got)
	}
}

// An answer that never comes holds the terminal for callsEnd and no longer, and is reported.
func TestQuittingGivesUpOnWhatHangs(t *testing.T) {
	was := callsEnd
	callsEnd = 20 * time.Millisecond
	t.Cleanup(func() { callsEnd = was })
	c, begun, goOn := &calls{}, make(chan struct{}), make(chan struct{})
	defer close(goOn)
	go c.do(func() (string, error) { close(begun); <-goOn; return "", nil })
	<-begun
	var failed []error
	c.wait(func(_ string, err error) { failed = append(failed, err) })
	if len(failed) != 1 || failed[0] == nil {
		t.Errorf("the caller hears %v, want one error", failed)
	}
}

// A project that is being made when the board quits comes with the line that says how to link it.
func TestQuittingWaitsForAProjectThatIsMade(t *testing.T) {
	for want, answer := range map[string]struct {
		p    project.Project
		said string
		err  error
	}{
		"P-009 x is made, without its session/<nil>": {project.Project{Name: "P-009 x", Dir: "/w/P-009 x"}, "P-009 x is made, without its session", errors.New("read-only")},
		"/no room": {project.Project{}, "", errors.New("no room")},
	} {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
			Create:   func(New) (project.Project, string, error) { return answer.p, answer.said, answer.err },
		})
		m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s9": {Label: "loose", State: "idle"}}})
		m.naming = naming{key: key(m.sessions[0].target), claude: m.sessions[0].claude, from: "loose", title: "x"}
		m, create := m.nameKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		if create == nil {
			t.Fatal("enter makes nothing")
		}
		create()
		var got lates
		if m.calls.wait(got.add); !slices.Equal(got, lates{want}) {
			t.Errorf("the caller hears %q, want %q", got, want)
		}
	}
}

// Neither way to quit cuts off a project that is being made: stopKey, or an earlier open that ends on
// a board that closes once it has opened something.
func TestNeitherQuitCutsOffAProject(t *testing.T) {
	for name, end := range map[string]tea.Msg{
		"the key":  tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl},
		"the open": openedMsg{text: "opened"},
	} {
		begun, goOn := make(chan struct{}), make(chan struct{})
		m, _ := newProjects(t, func(New) (project.Project, string, error) {
			close(begun)
			<-goOn
			return project.Project{Name: "P-050 x", Dir: "/w/P-050 x"}, "P-050 x: linked.", nil
		})
		m.opts.Once, m.opens = true, 1
		m, create := press(onTab(t, m, "A1"), newKey).nameKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		go create()
		<-begun
		if _, quit := m.Update(end); quit == nil {
			t.Fatalf("%s does not end the board", name)
		}
		time.AfterFunc(20*time.Millisecond, func() { close(goOn) })
		var got lates
		if m.calls.wait(got.add); !slices.Equal(got, lates{"P-050 x: linked./<nil>"}) {
			t.Errorf("%s: the caller hears %q", name, got)
		}
	}
}

// A board that waits for longer than a moment says so once, before the outcomes. One that has nothing
// to wait for does not.
func TestQuittingSaysThatItWaits(t *testing.T) {
	const says = "finishing what was opened, made or closed; Ctrl-C stops that/<nil>"
	was := callsSlow
	callsSlow = 20 * time.Millisecond
	t.Cleanup(func() { callsSlow = was })
	for _, slow := range []bool{true, false} {
		c, goOn := &calls{}, make(chan struct{})
		for range 2 {
			begun := make(chan struct{})
			go c.do(func() (string, error) { close(begun); <-goOn; return "opened", nil })
			<-begun
		}
		want := lates{"opened/<nil>", "opened/<nil>"}
		if slow {
			want = append(lates{says}, want...)
			time.AfterFunc(10*callsSlow, func() { close(goOn) })
		} else {
			close(goOn)
			for _, one := range c.all {
				<-one.over
			}
		}
		var got lates
		if c.wait(got.add); !slices.Equal(got, want) {
			t.Errorf("slow is %v: the caller hears %q, want %q", slow, got, want)
		}
	}
}
