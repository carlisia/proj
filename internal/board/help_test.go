package board

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// allLines returns the lines of the listing, without their groups.
func allLines() []explainer {
	var lines []explainer
	for _, group := range explained {
		lines = append(lines, group.lines...)
	}
	return lines
}

// handledKeys returns the keys that the code of the board compares a key with, in the cases of
// a switch or with ==, whatever they do, and where the first of each is.
func handledKeys(t *testing.T) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	// The imports are left out, which costs the types that come from them and no constant of
	// the board's own.
	info := types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Error: func(error) {}}
	_, _ = conf.Check("board", fset, files, &info)

	keys := map[string]string{}
	isKey := func(e ast.Expr) bool {
		name, ok := e.(*ast.Ident)
		return ok && name.Name == "key"
	}
	add := func(e ast.Expr) {
		at := fset.Position(e.Pos()).String()
		value := info.Types[e].Value
		if value == nil || value.Kind() != constant.String {
			t.Errorf("%s: a key is compared with what is no constant", at)
			return
		}
		if name := constant.StringVal(value); keys[name] == "" {
			keys[name] = at
		}
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SwitchStmt:
				if n.Tag == nil || !isKey(n.Tag) {
					break
				}
				for _, c := range n.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						add(e)
					}
				}
			case *ast.BinaryExpr:
				if n.Op == token.EQL && isKey(n.X) {
					add(n.Y)
				}
			}
			return true
		})
	}
	return keys
}

// Every key that the board handles has a line in the listing, and every key of the listing is
// one that the board handles.
func TestEveryKeyHasItsLine(t *testing.T) {
	handled, listed := handledKeys(t), map[string]bool{}
	for _, e := range allLines() {
		if e.press() == "" || e.text(sessionsView)+e.text(projectsView) == "" {
			t.Errorf("a line without its keys or without what they do: %+v", e)
		}
		for _, key := range e.keys {
			listed[key] = true
			// The board has an arrow by the name of the letter that does the same.
			if handled[key] == "" && handled[keyName(key)] == "" {
				t.Errorf("the listing has %q, which the board does not handle", key)
			}
		}
	}
	for key, at := range handled {
		if !listed[key] {
			t.Errorf("%s: the board handles %q, which has no line in explained", at, key)
		}
	}
	for _, key := range []string{openKey, backStateKey, moveToKey, stopKey, eraseKey, helpKey, leftArrow} {
		if handled[key] == "" {
			t.Errorf("%q is not among the keys that were found in the code", key)
		}
	}
}

// What the help line of a view names is not shown in the listing as a key of the other view.
func TestTheListingHasTheHintsOfItsView(t *testing.T) {
	for v, hints := range map[view][]shortcut{
		sessionsView: append(slices.Clone(listKeys), leadKeys[1:]...),
		projectsView: append(slices.Clone(projectsKeys), leadKeys...),
	} {
		for _, hint := range hints {
			keys := []string{hint.press}
			if _, one := taps[hint.press]; !one {
				keys = strings.Split(strings.ReplaceAll(hint.press, " ", ""), "")
			}
			for _, key := range keys {
				if !slices.ContainsFunc(allLines(), func(e explainer) bool { return slices.Contains(e.keys, key) && e.text(v) != "" }) {
					t.Errorf("the help line of the %s has %q, and their listing does not", viewWords[v], key)
				}
			}
		}
	}
}

// A key that the listing gives to the projects alone does nothing in the list of sessions but
// say so, and one that it gives to the sessions alone does nothing among the projects.
func TestMarkedKeysDoNothingInTheList(t *testing.T) {
	m := helpBoards(t)["sessions"]
	var marked []string
	for _, e := range allLines() {
		if e.text(projectsView) == "" {
			for _, key := range e.keys {
				on := helpBoards(t)["projects"]
				if next, cmd := on.press(key); cmd != nil || next.render() != on.render() {
					t.Errorf("%q is marked in the listing of the projects, and does something there", key)
				}
			}
		}
		if e.text(sessionsView) != "" {
			continue
		}
		for _, key := range e.keys {
			marked = append(marked, key)
			next, cmd := m.press(key)
			if next.hush(); cmd != nil || next.render() != m.render() {
				t.Errorf("%q is marked in the listing of the sessions, and does something there", key)
			}
		}
	}
	if got := strings.Join(marked, " "); got != "h l left right H L m x f F" {
		t.Errorf("the marked keys are %s", got)
	}
}

// openedHelp returns a board with the listing up, by the key as the terminal sends it.
func openedHelp(t *testing.T, m model) model {
	t.Helper()
	m = update(m, tea.KeyPressMsg{Code: '/', ShiftedCode: '?', Mod: tea.ModShift, Text: "?"})
	if !m.helping {
		t.Fatal("? does not put the listing up")
	}
	return m
}

var (
	escPress   = tea.KeyPressMsg{Code: tea.KeyEscape}
	enterPress = tea.KeyPressMsg{Code: tea.KeyEnter}
)

func TestTheListingTakesEveryKey(t *testing.T) {
	for name, board := range helpBoards(t) {
		board = update(board, tea.WindowSizeMsg{Width: 160, Height: 40})
		up := openedHelp(t, board)
		open, under := up.render(), board.render()
		for _, press := range []tea.KeyPressMsg{
			{Code: 'x', Text: "x"}, {Code: 'm', Text: "m"}, enterPress, {Code: 'r', Mod: tea.ModShift, Text: "R"}, {Code: 'c', Text: "c"},
			{Code: 'l', Mod: tea.ModShift, Text: "L"}, {Code: 'p', Text: "p"}, {Code: '/', Text: "/"}, {Code: 'n', Text: "n"}, {Code: 'f', Text: "f"}, {Code: 'f', Mod: tea.ModShift, Text: "F"},
			{Code: 'j', Text: "j"}, {Code: 'k', Text: "k"}, {Code: tea.KeyDown}, {Code: tea.KeyTab},
		} {
			next, cmd := up.handle(press)
			if cmd != nil || !next.helping || next.render() != open {
				t.Errorf("%s: %q does something while the listing is up", name, press)
			}
			// What is under the listing is as it was.
			if next.helping = false; next.render() != under {
				t.Errorf("%s: %q changed the board under the listing", name, press)
			}
		}
		// The mouse acts on nothing either, wherever it is.
		for y := 0; y < up.height-1; y += 3 {
			for x := 1; x < up.width; x += 26 {
				next, cmd := up.handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				next, then := next.handle(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
				if next.helping = false; cmd != nil || then != nil || next.render() != under {
					t.Fatalf("%s: a click at %d, %d does something while the listing is up", name, x, y)
				}
			}
		}
		for _, press := range []tea.KeyPressMsg{escPress, {Code: 'q', Text: "q"}, {Code: '?', Text: "?"}, {Code: '/', Mod: tea.ModShift}} {
			next, cmd := up.handle(press)
			if cmd != nil || next.helping || next.render() != under {
				t.Errorf("%s: %q does not take the listing away and leave the board as it was", name, press)
			}
		}
	}
}

// The listing keeps no one in the board: ctrl+c quits it from there too.
func TestStopQuitsFromTheListing(t *testing.T) {
	_, cmd := openedHelp(t, helpBoards(t)["sessions"]).handle(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c does nothing while the listing is up")
	}
	if _, quit := cmd().(tea.QuitMsg); !quit {
		t.Error("ctrl+c does not quit the board while the listing is up")
	}
}

// A click on the hint puts the listing up, and one on the hint that closes it takes it away.
func TestTheListingTakesClicksOnItsHints(t *testing.T) {
	for name, board := range helpBoards(t) {
		board = update(board, tea.WindowSizeMsg{Width: 80, Height: 24})
		click := func(m model, hint string) model {
			t.Helper()
			x := strings.Index(helpLine(m), hint)
			if x < 0 {
				t.Fatalf("%s: no %q in %q", name, hint, helpLine(m))
			}
			return update(m, tea.MouseClickMsg{X: x, Y: m.height - 1, Button: tea.MouseLeft})
		}
		m := click(board, "? keys")
		if !m.helping || helpLine(m) != "esc close   jk scroll" {
			t.Fatalf("%s: after a click on the hint the help line is %q", name, helpLine(m))
		}
		if m = click(m, "esc close"); m.helping {
			t.Errorf("%s: a click on esc leaves the listing up", name)
		}
	}
}

// A card that the pointer holds when the listing comes up is not opened by the release.
func TestTheListingLetsGoOfACard(t *testing.T) {
	m := update(helpBoards(t)["projects"], tea.WindowSizeMsg{Width: 160, Height: 40})
	m.held.key, m.held.x, m.held.y = m.picked, 1, 1
	m = openedHelp(t, m)
	if _, cmd := m.handle(tea.MouseReleaseMsg{X: 1, Y: 1, Button: tea.MouseLeft}); cmd != nil || m.held.key != "" {
		t.Error("the card is still held")
	}
}

// The board goes on under the listing: what a look finds shows around it, and is there when
// it is closed.
func TestTheBoardGoesOnUnderTheListing(t *testing.T) {
	m := openedHelp(t, update(helpBoards(t)["sessions"], tea.WindowSizeMsg{Width: 160, Height: 40}))
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {Label: "B1 - P-001 Garden shed", State: "idle"}}})
	if out := ansi.Strip(m.render()); !m.helping || !strings.Contains(out, " SESSIONS 1 ") || !strings.Contains(out, "Keys of the sessions") {
		t.Errorf("after a look the board is\n%s", out)
	}
	// The marks that move go on beside it, and are drawn as in a board that is drawn whole.
	m = update(update(m, listLook()), tea.WindowSizeMsg{Width: 200, Height: 40})
	first := m.draw()
	for range 2 * len(spinner) {
		m = update(m, spinMsg{})
		if m.draw() != m.render() {
			t.Fatalf("at frame %d the board is not drawn as it is", m.frame)
		}
	}
	if m = update(m, spinMsg{}); m.draw() == first {
		t.Error("no mark moves beside the listing")
	}
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "idle"}}})
	if m = update(m, escPress); len(m.rows) != 1 {
		t.Errorf("%d rows after the listing closed, want 1", len(m.rows))
	}
}

// A search takes ? as a part of what it looks for.
func TestASearchTakesTheKeyOfTheListing(t *testing.T) {
	m := typed(helpBoards(t)["projects"], "/?")
	if m.helping || m.query != "?" {
		t.Errorf("the listing is up: %v; the query is %q", m.helping, m.query)
	}
}

// The listing has every line of its own on one line from 80 columns on, a rule between two
// groups, all of them at once at 160x40, and its frame is over the board, which shows on both
// sides.
func TestTheListingIsDrawnOverTheBoard(t *testing.T) {
	var lines []explainer
	for i, group := range explained {
		if i > 0 {
			lines = append(lines, explainer{})
		}
		lines = append(lines, group.lines...)
	}
	lines = slices.DeleteFunc(lines, func(e explainer) bool { return e.floating })
	for name, board := range helpBoards(t) {
		wide := update(board, tea.WindowSizeMsg{Width: 160, Height: 40})
		up := openedHelp(t, wide)
		if got := len(up.helpLines()); got != len(lines) {
			t.Errorf("%s: the listing takes %d lines for %d", name, got, len(lines))
		}
		out := ansi.Strip(up.render())
		between := dim.Render(strings.Repeat(floor, helpWidth-4))
		for i, line := range up.helpLines() {
			if apart := lines[i].press() == ""; apart || line == between {
				if !apart || line != between {
					t.Errorf("%s: line %d is %q, where the listing has %q", name, i, line, lines[i].press())
				}
				continue
			}
			// The keys and the words of every line are as bright, and the mark alone is quiet.
			mark := ""
			if lines[i].text(up.view) == "" {
				mark = viewWords[up.other()]
			}
			if _, quiet, _ := strings.Cut(line, "\x1b[2m"); ansi.Strip(quiet) != mark {
				t.Errorf("%s: %q is faint, want %q, in %q", name, ansi.Strip(quiet), mark, line)
			}
			line = strings.TrimSpace(ansi.Strip(line))
			if !strings.Contains(out, line) || !strings.Contains(line, lines[i].press()) || !strings.Contains(line, lines[i].text(up.view)) {
				t.Errorf("%s: the line for %q is %q in\n%s", name, lines[i].press(), line, out)
			}
		}
		if helpLine(up) != "esc close" {
			t.Errorf("%s: the help line is %q where all of the listing shows", name, helpLine(up))
		}
		under, over := strings.Split(ansi.Strip(wide.render()), "\n"), strings.Split(out, "\n")
		side := (160 - helpWidth) / 2
		for i := range len(under) - 1 {
			for _, part := range [][2]int{{0, side}, {160 - side, 160}} {
				was, is := ansi.Cut(under[i], part[0], part[1]), ansi.Cut(over[i], part[0], part[1])
				if strings.TrimRight(was, " ") != strings.TrimRight(is, " ") {
					t.Errorf("%s: line %d beside the listing is %q, want %q", name, i, is, was)
				}
			}
		}
	}
}

// Where the listing is longer than its room, j and k scroll it, and so does the wheel, down to
// the smallest terminal that the board fits in.
func TestTheListingScrolls(t *testing.T) {
	t.Parallel()
	at := update(helpBoards(t)["projects"], tea.WindowSizeMsg{Width: 80, Height: 24})
	if out := ansi.Strip(openedHelp(t, at).render()); !strings.Contains(out, "1-20 of 35 ") {
		t.Errorf("the heading does not tell which lines show:\n%s", out)
	}
	boards, _, _ := hideBoards(t)
	for name, board := range helpBoards(t) {
		boards[name+" in a tab"] = board
	}
	for name, board := range boards {
		for _, size := range [][2]int{{80, 24}, {62, 18}, {61, 18}, {30, 12}, {27, 5}} {
			t.Run(fmt.Sprintf("%s at %v", name, size), func(t *testing.T) {
				t.Parallel()
				m := openedHelp(t, update(onItsOwn(board), tea.WindowSizeMsg{Width: size[0], Height: size[1]}))
				all := m.helpLines()
				top := m.render()
				seen := map[string]bool{}
				room, _ := m.helpRoom()
				for i := range all {
					// A page at a time shows them all.
					if i%room == 0 {
						out := m.render()
						if w, h := lipgloss.Size(out); w > size[0] || h != size[1] || !strings.Contains(out, "\u2514") {
							t.Fatalf("%s at %v: drawn %dx%d, or without the end of its frame:\n%s", name, size, w, h, ansi.Strip(out))
						}
						for _, line := range strings.Split(ansi.Strip(out), "\n") {
							seen[strings.Trim(unbarred(line), "\u2502 ")] = true
						}
					}
					m, _ = m.handle(tea.KeyPressMsg{Code: 'j', Text: "j"})
				}
				for _, line := range all {
					if line = strings.TrimSpace(ansi.Strip(line)); !seen[line] || strings.HasSuffix(line, cutMark) {
						t.Errorf("%s at %v: %q never shows, or not all of it", name, size, line)
					}
				}
				// One k goes back from the end, however often j was pressed there.
				end := m.render()
				if m = update(m, tea.KeyPressMsg{Code: 'k', Text: "k"}); m.render() == end {
					t.Errorf("%s at %v: k does nothing at the end", name, size)
				}
				if m = update(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown}); m.render() != end {
					t.Errorf("%s at %v: the wheel does not scroll down", name, size)
				}
				if again := openedHelp(t, update(m, escPress)); again.render() != top {
					t.Errorf("%s at %v: the listing does not come up again from its top", name, size)
				}
				for range all {
					m, _ = m.handle(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
				}
				if m.render() != top {
					t.Errorf("%s at %v: the wheel does not scroll back to the top", name, size)
				}
			})
		}
	}
}
