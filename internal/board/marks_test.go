package board

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// inRex is what the calls of Options.Mark left in Rex, and each of them, as "pane unread".
type inRex struct {
	calls []string
	err   error
}

func (r *inRex) mark(pane string, unread bool) error {
	r.calls = append(r.calls, fmt.Sprint(pane, " ", unread))
	return r.err
}

// pressed presses clearKey, runs the command that comes with it, and returns the calls that this made.
func (r *inRex) pressed(t *testing.T, m model) (model, []string) {
	t.Helper()
	r.calls = nil
	m, cmd := m.press(clearKey)
	if len(r.calls) > 0 {
		t.Errorf("the key itself waits for %q", r.calls)
	}
	if cmd != nil {
		if msg := cmd(); msg != nil {
			m = update(m, msg)
		}
	}
	m.settle()
	slices.Sort(r.calls)
	return m, r.calls
}

// Every press that marks a session has Rex mark its pane alike, in both views and from the button.
func TestAMarkGoesToRex(t *testing.T) {
	for _, up := range []view{projectsView, sessionsView} {
		w, r := newMarkWorld(t, "done"), &inRex{}
		w.on.Pane, w.opts.Mark = "p1", r.mark
		m := w.board(up)
		for _, want := range []string{"p1 false", "p1 true", "p1 false"} {
			var got []string
			if m, got = r.pressed(t, m); !slices.Equal(got, []string{want}) {
				t.Errorf("view %d: Rex got %q, want %q", up, got, want)
			}
		}
	}

	w, r := newMarkWorld(t, "done"), &inRex{}
	w.on.Pane, w.opts.Mark = "p1", r.mark
	m := w.board(sessionsView)
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if before, _, found := strings.Cut(line, "c Mark read"); found && y < m.height-1 {
			m, _ = m.click(ansi.StringWidth(before), y)
			if _, cmd := m.release(ansi.StringWidth(before), y); cmd != nil {
				cmd()
			}
			break
		}
	}
	if !slices.Equal(r.calls, []string{"p1 false"}) {
		t.Errorf("after a click Rex got %q", r.calls)
	}
}

// Clearing goes to the pane of each tab that shares the wait, and so does taking that back. A commit
// with a question behind it leaves the panes as they are until that is cleared too.
func TestAClearingGoesToEachPaneInRex(t *testing.T) {
	both := func(unread bool) []string { return []string{fmt.Sprint("p1 ", unread), fmt.Sprint("p2 ", unread)} }
	for name, tt := range map[string]struct {
		commit, asks bool
		want         [][]string // after each press
	}{
		"a commit":                {commit: true, want: [][]string{both(false), both(true)}},
		"a question":              {asks: true, want: [][]string{both(false), both(true)}},
		"a commit and a question": {commit: true, asks: true, want: [][]string{nil, both(false), both(true), nil}},
	} {
		w, r := newOfferWorld(t), &inRex{}
		if w.made = !tt.commit; tt.asks {
			w.asking()
		}
		one, other := w.open["s1"], w.open["s1"]
		one.Pane, other.Pane, other.Label = "p1", "p2", "B2 - a"
		w.open = map[string]sessions.OpenSession{"s1": one, "p2": other}
		m := w.board(t, sessionsView)
		m.opts.Mark = r.mark
		for i, want := range tt.want {
			var got []string
			if m, got = r.pressed(t, m); !slices.Equal(got, want) {
				t.Errorf("%s, press %d: Rex got %q, want %q", name, i+1, got, want)
			}
		}
	}
}

// A mark is for the selected tab alone, and a session that the user saw in its tab is marked on the
// board alone. A key that changes nothing, a session on no pane and a board without Rex make no call.
func TestWhatDoesNotGoToRex(t *testing.T) {
	r := &inRex{}
	for _, state := range []string{"working", "error", ""} {
		w := newMarkWorld(t, state)
		w.on.Pane, w.opts.Mark = "p1", r.mark
		if _, got := r.pressed(t, w.board(projectsView)); len(got) > 0 {
			t.Errorf("%q: Rex got %q", state, got)
		}
	}
	w := newMarkWorld(t, "done")
	w.opts.Mark = r.mark
	m, got := r.pressed(t, w.board(projectsView))
	if w.is("on no pane", m, stateIdle); len(got) > 0 {
		t.Errorf("on no pane: Rex got %q", got)
	}
	w.on.Pane, w.opts.Mark = "p1", nil
	w.opts.SeenFile = ""
	m, cmd := w.board(projectsView).press(clearKey)
	if w.is("without Rex", m, stateIdle); cmd != nil {
		t.Error("a board without Rex has a command to run")
	}

	w.opts.Mark, r.calls = r.mark, nil
	m = w.board(projectsView)
	w.on.Active = false
	m = w.look(m)
	w.on.Active = true
	if w.is("seen", w.look(m), stateIdle); len(r.calls) > 0 {
		t.Errorf("seen in its tab: Rex got %q", r.calls)
	}

	two := map[string]sessions.OpenSession{
		"s1": {Pane: "p1", Claude: "s1", Label: "B1 - a", State: "done", Since: time.Now()},
		"p2": {Pane: "p2", Claude: "s1", Label: "B2 - a", State: "done", Since: time.Now()},
	}
	m, _ = clearBoard(t, Options{Mark: r.mark, Sessions: func() (map[string]sessions.OpenSession, error) { return maps.Clone(two), nil }})
	m = update(m, m.loadSessions()())
	for tab, want := range map[string]string{"B1": "p1 false", "B2": "p2 false"} {
		if _, got := r.pressed(t, onTab(t, m, tab)); !slices.Equal(got, []string{want}) {
			t.Errorf("marked on %s: Rex got %q, want %q", tab, got, want)
		}
	}
}

// Rex is left with the last press, in whatever order the commands of the presses run, and also when
// one of them is in Rex while the next key comes. No key waits for that.
func TestRexGetsTheLastMark(t *testing.T) {
	for _, order := range [][]int{{0, 1}, {1, 0}} {
		w, r := newMarkWorld(t, "done"), &inRex{}
		w.on.Pane, w.opts.Mark = "p1", r.mark
		m := w.board(projectsView)
		cmds := make([]tea.Cmd, 2)
		for i := range cmds {
			if m, cmds[i] = m.press(clearKey); cmds[i] == nil {
				t.Fatal("the key has no command")
			}
		}
		for _, i := range order {
			cmds[i]()
		}
		if !slices.Equal(r.calls, []string{"p1 true"}) {
			t.Errorf("in the order %v Rex got %q", order, r.calls)
		}
	}

	w := newMarkWorld(t, "done")
	begun, goOn, calls := make(chan struct{}, 2), make(chan struct{}), make(chan string, 2)
	w.on.Pane = "p1"
	w.opts.Mark = func(pane string, unread bool) error {
		begun <- struct{}{}
		<-goOn
		calls <- fmt.Sprint(pane, " ", unread)
		return nil
	}
	m, first := w.board(projectsView).press(clearKey)
	if first == nil {
		t.Fatal("the key has no command")
	}
	over := make(chan struct{}, 2)
	go func() { first(); over <- struct{}{} }()
	<-begun
	m, second := m.press(clearKey)
	w.is("while Rex is at the first", m, stateUnread)
	go func() { second(); over <- struct{}{} }()
	select {
	case <-begun:
		t.Error("two calls are in Rex at once")
	case <-time.After(20 * time.Millisecond):
	}
	close(goOn)
	<-over
	<-over
	if a, b := <-calls, <-calls; a != "p1 false" || b != "p1 true" {
		t.Errorf("Rex got %q and then %q", a, b)
	}
}

// The mark stands whatever Rex says. Its error is in the footer once, over what the key said, until
// a call succeeds or fails in another way.
func TestAMarkStandsWithoutRex(t *testing.T) {
	w, r := newMarkWorld(t, "done"), &inRex{err: errors.New("rex do: Error: unknown action")}
	w.on.Pane, w.opts.Mark = "p1", r.mark
	m, _ := r.pressed(t, w.board(projectsView))
	w.is("marked", m, stateIdle)
	if !m.failed || !strings.Contains(m.message, "unknown action") {
		t.Errorf("the footer says %q", m.message)
	}
	if m.uncover(); !strings.Contains(m.message, "marked as read") {
		t.Errorf("under the error is %q", m.message)
	}
	m, _ = r.pressed(t, m)
	if w.is("marked again", w.look(m), stateUnread); m.failed {
		t.Errorf("the same error shows again: %q", m.message)
	}
	r.err = nil
	m, _ = r.pressed(t, m)
	r.err = errors.New("rex do: Error: unknown action")
	if m, _ = r.pressed(t, m); !m.failed {
		t.Errorf("after a call that went well the footer says %q", m.message)
	}
}

// A board that ends hands Rex the marks that it still owes, and waits a second at most.
func TestTheLastMarkOutlivesTheBoard(t *testing.T) {
	w, r := newMarkWorld(t, "done"), &inRex{}
	w.on.Pane, w.opts.Mark = "p1", r.mark
	m, cmd := w.board(projectsView).press(clearKey)
	if m.marks.wait(); !slices.Equal(r.calls, []string{"p1 false"}) {
		t.Errorf("a board that ended left Rex with %q", r.calls)
	}
	if cmd == nil || cmd() != nil || len(r.calls) != 1 {
		t.Errorf("after the end Rex got %q", r.calls)
	}

	hangs := make(chan struct{})
	defer close(hangs)
	m.opts.Mark = func(string, bool) error { <-hangs; return nil }
	m, _ = m.press(clearKey)
	began := time.Now()
	if m.marks.wait(); time.Since(began) > 5*time.Second {
		t.Errorf("a Rex that hangs held the board for %s", time.Since(began))
	}
}
