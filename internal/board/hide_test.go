package board

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// hideBoards returns the boards of helpBoards with Options.Hide, which counts its calls and
// returns *err.
func hideBoards(t *testing.T) (boards map[string]model, calls *int, err *error) {
	t.Helper()
	boards, calls, err = helpBoards(t), new(int), new(error)
	for name, m := range boards {
		m.opts.Hide = func() error { *calls++; return *err }
		boards[name] = update(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	}
	return boards, calls, err
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, quit := cmd().(tea.QuitMsg)
	return quit
}

// esc hides the board and leaves it as it was, for the key that shows it again. The other keys
// that leave the board quit it.
func TestEscHidesTheBoard(t *testing.T) {
	boards, calls, _ := hideBoards(t)
	boards["filter"] = press(boards["projects"], filterKey, downKey)
	for name, m := range boards {
		*calls = 0
		before := m.render()
		m, cmd := m.handle(escPress)
		if cmd == nil || *calls != 0 {
			t.Fatalf("%s: esc gives the command %v, and called Rex %d times itself", name, cmd != nil, *calls)
		}
		// Another press, before Rex has answered the first.
		m, second := m.handle(escPress)
		if second != nil {
			t.Errorf("%s: a second esc does something while the first is under way", name)
		}
		msg := cmd()
		if _, quit := msg.(tea.QuitMsg); quit || *calls != 1 {
			t.Fatalf("%s: esc gives %T after %d calls of Hide", name, msg, *calls)
		}
		if m, cmd = m.handle(msg); cmd != nil || m.render() != before {
			t.Errorf("%s: the board is not as it was before esc", name)
		}
		if _, cmd = m.handle(escPress); cmd == nil {
			t.Errorf("%s: esc hides the board only once", name)
		}
		for _, key := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: 'c', Mod: tea.ModCtrl}} {
			if _, cmd := m.handle(key); !quits(cmd) {
				t.Errorf("%s: %q does not quit the board", name, key)
			}
		}
	}
}

// A board that nothing hides, as one outside Rex, stays up as it is.
func TestEscDoesNothingWithoutHide(t *testing.T) {
	for name, m := range helpBoards(t) {
		if next, cmd := m.handle(escPress); cmd != nil || next.render() != m.render() {
			t.Errorf("%s: esc does something", name)
		}
	}
}

// Where esc ends something, it hides nothing.
func TestEscEndsOneThing(t *testing.T) {
	boards, _, _ := hideBoards(t)
	boards["question"] = press(boards["projects"], inactiveKey)
	if boards["question"].aimed.key == "" {
		t.Fatal("nothing is asked")
	}
	for name, m := range boards {
		up := map[string]model{"search": typed(m, "/a"), "listing": openedHelp(t, m)}
		if name == "question" {
			up = map[string]model{"question": m}
		}
		for what, m := range up {
			m, cmd := m.handle(escPress)
			if cmd != nil || m.finding || m.helping || m.aimed.key != "" {
				t.Errorf("%s: esc does not end the %s alone", name, what)
			}
			if _, cmd = m.handle(escPress); cmd == nil || quits(cmd) {
				t.Errorf("%s: the next esc after the %s does not hide the board", name, what)
			}
		}
	}
}

// When Rex cannot hide the board, the footer says why, and esc tries again.
func TestEscTellsWhyTheBoardStays(t *testing.T) {
	boards, calls, err := hideBoards(t)
	for name, m := range boards {
		*calls, *err = 0, errors.New("rex api: timed out")
		m, cmd := m.handle(escPress)
		if cmd == nil {
			t.Fatalf("%s: esc does nothing", name)
		}
		m, cmd = m.handle(cmd())
		if cmd != nil || !m.failed || !strings.Contains(footerText(m), "rex api: timed out") {
			t.Errorf("%s: the footer is %q", name, footerText(m))
		}
		*err = nil
		if m, cmd = m.handle(escPress); cmd == nil {
			t.Fatalf("%s: esc does not try again", name)
		}
		if m, _ = m.handle(cmd()); *calls != 2 || m.failed || m.message != "" {
			t.Errorf("%s: after %d tries the footer is %q", name, *calls, footerText(m))
		}
	}
}

// The listing says what esc does to a floating board, whatever the size, and offers it on no
// other. What it says of esc in a search and in the listing itself is on both.
func TestTheListingTellsOfEsc(t *testing.T) {
	const hides = "hide the board; the key that opened it brings it back as it was"
	boards, _, _ := hideBoards(t)
	for name, tab := range helpBoards(t) {
		for _, width := range []int{160, 80, 62, 58, 57, 30, 27} {
			told := func(m model) string {
				t.Helper()
				lines := openedHelp(t, update(m, tea.WindowSizeMsg{Width: width, Height: 40})).helpLines()
				return strings.Join(strings.Fields(ansi.Strip(strings.Join(lines, " "))), " ")
			}
			floats, tabbed := told(boards[name]), told(tab)
			if !strings.Contains(floats, "esc "+hides) || strings.Replace(floats, " esc "+hides, "", 1) != tabbed {
				t.Errorf("%s in %d columns: the listing of a floating board is\n%s\nand in a tab\n%s", name, width, floats, tabbed)
			}
			for _, want := range []string{" q quit the board ", "esc leave the search, and keep what is selected", "? these keys; ?, q or esc closes them"} {
				if !strings.Contains(tabbed, want) {
					t.Errorf("%s in %d columns: no %q in\n%s", name, width, want, tabbed)
				}
			}
		}
		// All of it shows at once in a window of this size.
		if _, more := openedHelp(t, boards[name]).helpRoom(); more != 0 {
			t.Errorf("%s: %d lines of the listing do not show at 160x40", name, more)
		}
	}
}
