package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// textAt returns the cell of the second letter of a text in the footer.
func textAt(t *testing.T, m model, text string) (x, y int) {
	t.Helper()
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	for y = len(lines) - 1; y >= m.headerHeight()+m.bodyHeight(); y-- {
		if before, _, found := strings.Cut(lines[y], text); found {
			return ansi.StringWidth(before) + 1, y
		}
	}
	t.Fatalf("the footer has no %q:\n%s", text, strings.Join(lines, "\n"))
	return 0, 0
}

// saysNow returns what the footer has over the keys on one line, or "" where it has the keys alone.
func saysNow(m model) string { return strings.Join(footerSays(m), " ") }

func clickedAt(m model, x, y int) model {
	m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	return update(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// A click on a question answers it only on one of its keys. The second click of two on the hint that
// brings the question up lands beside those.
func TestAClickOnAQuestionLeavesItUp(t *testing.T) {
	list, _ := closeBoard(t)
	list = update(onTab(t, list, "B1"), tea.WindowSizeMsg{Width: 170, Height: 30})
	filed, _ := filedBoard(t, Options{}, "personal/P-001 a", "work/P-007 c")
	for hint, m := range map[string]model{closeKey + " close the tab": list, inactiveKey + " inactive": filed, moveToKey + " move to": filed} {
		t.Run(hint, func(t *testing.T) {
			x, y := textAt(t, m, hint)
			m := clickedAt(m, x, y)
			asks := saysNow(m)
			if m.input() != aimInput || !strings.Contains(asks, "?") {
				t.Fatalf("a click on the hint says %q", asks)
			}
			if twice := clickedAt(m, x, y); saysNow(twice) != asks {
				t.Errorf("a second click there leaves %q", saysNow(twice))
			}
			x, y = textAt(t, m, "?")
			if on := clickedAt(m, x, y); saysNow(on) != asks {
				t.Errorf("a click on the question leaves %q", saysNow(on))
			}
			x, y = textAt(t, m, escKey+" leave it")
			if left := clickedAt(m, x, y); left.input() != viewInput {
				t.Errorf("a click on %s leaves %q", escKey, saysNow(left))
			}
			if beside := clickedAt(m, 5, m.headerHeight()+1); beside.input() != viewInput {
				t.Errorf("a click on the board leaves %q", saysNow(beside))
			}
		})
	}
}

// The footer can have a command to copy, which a click on it must not take away.
func TestAClickOnAMessageLeavesItUp(t *testing.T) {
	m, _ := listBoard(t)
	m.report("closed the tab; to resume its session:\nclaude --resume s5", nil)
	m.settle()
	says := saysNow(m)
	x, y := textAt(t, m, "claude")
	if m = clickedAt(m, x, y); saysNow(m) != says {
		t.Errorf("a click on %q leaves %q", says, saysNow(m))
	}
	if m = press(m, downKey); strings.Contains(saysNow(m), "claude --resume") {
		t.Error("the next key does not take the message down")
	}
}

// A look or the wheel can take the selection from what a question is about. Its keys go with it, and
// the footer has what became of it. enter does nothing to what is selected then.
func TestAQuestionGoesWithItsKeys(t *testing.T) {
	check := func(t *testing.T, m model, says, key string) {
		t.Helper()
		if got := saysNow(m); got != says {
			t.Errorf("the footer says %q, and not %q", got, says)
		}
		if got := helpLine(m); strings.Contains(got, key) || !strings.Contains(got, findKey+" search") {
			t.Errorf("the keys are %q", got)
		}
	}
	t.Run("the session has ended", func(t *testing.T) {
		m, r := closeBoard(t)
		m = pressed(t, onTab(t, m, "B1"), closeKey)
		for id, s := range r.open {
			if s.Pane == "b1" {
				delete(r.open, id)
			}
		}
		m = update(m, m.loadSessions()())
		check(t, m, "P-001 Garden shed is not in that tab any more, so nothing was closed", "close the tab   ")
		if m = pressed(t, m, openKey); len(r.closed) != 0 || m.input() != viewInput {
			t.Errorf("enter closed %q", r.closed)
		}
	})
	t.Run("another session is selected", func(t *testing.T) {
		m, _ := closeBoard(t)
		m = pressed(t, onTab(t, m, "B1"), closeKey)
		m.choose(m.row() + 1)
		check(t, m, "another session is selected now, so nothing was closed", "close the tab   ")
	})
	t.Run("the card has gone", func(t *testing.T) {
		m, root := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-007 c")
		m = press(m, inactiveKey)
		if err := os.RemoveAll(filepath.Join(root, "personal", m.card().Name)); err != nil {
			t.Fatal(err)
		}
		check(t, reload(m), "personal/P-002 b is not there any more, so nothing was moved", "make it inactive")
	})
	t.Run("the project to start fresh has gone", func(t *testing.T) {
		m, root := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-007 c")
		m = press(m, freshKey)
		if err := os.RemoveAll(filepath.Join(root, "personal", m.card().Name)); err != nil {
			t.Fatal(err)
		}
		check(t, reload(m), "personal/P-002 b is not there any more, so nothing was started", "start fresh")
	})
	t.Run("another card is selected", func(t *testing.T) {
		m, _ := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-007 c")
		m = press(m, inactiveKey)
		m.selectCard(m.index() + 1)
		check(t, m, "another card is selected now, so nothing was moved", "make it inactive")
	})
}

// A command that takes several rows is copied as the one line that it is, on a board of any width and
// in either view.
func TestADragCopiesTheCommandInAMessage(t *testing.T) {
	const command = "cd '/Users/someone/code/src/github.com/someone/project' && claude --resume 0b6e9a52-6d0c-4c1e-9d3f-3a1f6f0c8f11"
	for _, width := range []int{80, 100, 132, 180} {
		for _, v := range []view{sessionsView, projectsView} {
			var copied string
			var fails error
			m, _ := listBoard(t)
			m.opts.Copy = func(text string) error { copied = text; return fails }
			m = update(m, tea.WindowSizeMsg{Width: width, Height: 40})
			m.show(v)
			m.report("closed the tab of a; to resume its session:\n"+command, nil)
			m.settle()
			x, y := textAt(t, m, "cd ")
			drag := func() model {
				on := update(m, tea.MouseClickMsg{X: x - 1, Y: y, Button: tea.MouseLeft})
				on = update(on, tea.MouseMotionMsg{X: width - 1, Y: m.height - 1, Button: tea.MouseLeft})
				if !strings.Contains(on.render(), "\x1b[7m") {
					t.Errorf("at %d columns the drag marks nothing", width)
				}
				on, cmd := on.handle(tea.MouseReleaseMsg{X: width - 1, Y: m.height - 1, Button: tea.MouseLeft})
				return carriedOut(on, cmd)
			}
			if on := drag(); copied != command || saysNow(on) != "copied 1 line" {
				t.Errorf("at %d columns the drag copied %q and says %q", width, copied, saysNow(on))
			}
			fails = os.ErrPermission
			if on := press(drag(), escKey); !strings.Contains(saysNow(on), "claude --resume") {
				t.Errorf("at %d columns a copy that failed leaves %q", width, saysNow(on))
			}
		}
	}
}
