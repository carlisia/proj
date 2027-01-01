package board

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

func TestMoveWritesStatus(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "", "P-002 b": "active"}, Options{})
	if got := m.selected().Name; got != "P-002 b" {
		t.Fatalf("starts on %s", got)
	}
	m = press(m, "h", "H")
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

func TestBadge(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "blocked"}}})
	if out := aboveFloor(m); !strings.Contains(out, "! asks") {
		t.Errorf("no badge in:\n%s", out)
	}
}

func TestReorder(t *testing.T) {
	m, _ := newBoard(t, map[string]string{
		"P-001 a": "backlog", "P-002 b": "backlog", "P-003 c": "backlog", "P-004 d": "backlog",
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
	m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "backlog", "P-002 c": "backlog"}, Options{})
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
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {State: "blocked", Message: "Which color?"}}, nil
		},
		Activity: func(string) claude.Activity {
			return claude.Activity{Text: "All done.", Steps: []claude.Step{
				{Command: true, Text: "go test"}, {Said: true, Text: "All done."}, {Command: true, Note: "Run the linter", Text: "golangci-lint run"},
			}}
		},
	})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = onProjects(update(m, m.loadSessions()()))
	if out := ansi.Strip(m.render()); !strings.Contains(out, "Which color?") || strings.Contains(out, "All done.") {
		t.Errorf("blocked:\n%s", out)
	}
	m.meet(map[string]sessions.OpenSession{"s1": {State: "working", Message: "Which color?"}}, map[string]claude.Activity{"s1": m.looked["s1"].did})
	out := ansi.Strip(m.render())
	if strings.Contains(out, "Which color?") || !strings.Contains(out, "All done.") {
		t.Errorf("working:\n%s", out)
	}
	// What it does step by step is in the list, and not on the card.
	if strings.Contains(out, "Run the linter") || strings.Contains(out, "go test") {
		t.Errorf("the card has a step:\n%s", out)
	}
	m.meet(nil, nil)
	if out := ansi.Strip(m.render()); strings.Contains(out, "All done.") {
		t.Errorf("closed:\n%s", out)
	}
}

func TestEmptyColumnsFold(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "backlog"}, Options{})
	m = update(m, tea.WindowSizeMsg{Width: 90, Height: 20})
	lanes := m.lanes()
	if len(lanes) != len(columns)-1 { // Unsorted has no card
		t.Fatalf("%d columns fit in 90: %+v", len(lanes), lanes)
	}
	for _, l := range lanes {
		if empty := len(m.cards[l.column]) == 0; empty != (l.width < minColumnWidth) {
			t.Errorf("column %d, empty %v, is %d wide", l.column, empty, l.width)
		}
	}
}

// Three columns are empty between a card and the next column, at every width, and the last column
// goes to the edge of the board. Where a column has no room, its mark has.
func TestColumnsStandApart(t *testing.T) {
	t.Parallel()
	every, _ := everyState(t)
	every.background = color.Black
	folded := every
	folded.cards = slices.Clone(every.cards)
	folded.cards[active], folded.column = nil, backlog
	for what, m := range map[string]model{"cards in all": every, "a folded one": folded} {
		for width := 26; width <= 220; width++ {
			m.width, m.from = width, 0
			lines := screenCells(m.render())[m.headerHeight() : m.headerHeight()+m.bodyHeight()]
			lanes := m.lanes()
			for i, l := range lanes {
				end := l.x + l.width - columnGap
				if last := i == len(lanes)-1; end > width || !last && lanes[i+1].x != end+3 {
					t.Fatalf("%s, %d columns: %+v", what, width, lanes)
				}
				for y, line := range lines {
					for x := end; x < min(end+3, len(line)); x++ {
						if y > 0 && line[x] != (cell{text: " "}) {
							t.Errorf("%s, %d columns: %+v is beside column %d in line %d", what, width, line[x], l.column, y)
						}
					}
				}
			}
			var heading strings.Builder
			for _, c := range lines[0] {
				heading.WriteString(c.text)
			}
			if _, after := m.beyond(); after >= 0 != strings.HasSuffix(strings.TrimRight(heading.String(), " "), moreRight) {
				t.Errorf("%s, %d columns: column %d is beyond %q", what, width, after, heading.String())
			}
		}
	}
}

// TestClick clicks every visible card where the screen shows its title.
func TestClick(t *testing.T) {
	statuses := map[string]string{}
	for i := range 20 {
		statuses[fmt.Sprintf("P-%03d no%03d", i+1, i+1)] = []string{"backlog", "active"}[i%2]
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
			if y < m.headerHeight() || y >= m.headerHeight()+m.bodyHeight() || !strings.HasPrefix(line[x:], "no0") {
				continue
			}
			clicked++
			click := tea.MouseClickMsg{X: ansi.StringWidth(line[:x]), Y: y, Button: tea.MouseLeft}
			number := "P-" + line[x+2:x+5]
			on := m
			if on.selected().Name[:5] != number {
				on = update(on, click)
			}
			if got := on.selected().Name[:5]; got != number || opened != "" {
				t.Fatalf("click on %s selects %s, opens %q", number, got, opened)
			}
			// The card stays under the pointer, so that a second click opens it.
			on = update(on, click)
			_, cmd := on.Update(tea.MouseReleaseMsg(click))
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

func TestAnswerButton(t *testing.T) {
	opened := false
	m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active"}, Options{
		Open: func(project.Project, bool) (string, error) { opened = true; return "", nil },
	})
	for i := range m.all {
		m.all[i].Session = m.all[i].Name
	}
	m = pick(t, update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"P-001 a": {State: "blocked", Message: "ok?"}}}), "a")
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if x := strings.Index(line, answerButton); x >= 0 {
			click := tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft}
			_, cmd := update(m, click).Update(tea.MouseReleaseMsg(click))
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

func TestCardNamesItsFolder(t *testing.T) {
	open := map[string]sessions.OpenSession{
		"s1": {State: "working"},
		"s2": {State: "done", Label: "A2 - Fix the login"},
		"s3": {State: "done", Label: "api"},
	}
	did := map[string]claude.Activity{
		"s1": {Dir: "/work/elsewhere", Branch: "moved"},
		"s2": {Dir: "/work/web", Branch: "fix/login"},
		"s3": {Dir: "/work/API", Branch: "v2"},
		"s5": {Dir: "/work/lab"},
	}
	open["s5"], open["s6"] = sessions.OpenSession{State: "idle", Label: "bench"}, sessions.OpenSession{State: "idle"}
	m, root := newBoard(t, map[string]string{"P-001 open": "active", "P-002 closed": "active", "P-003 home": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return open, nil },
	})
	for i, p := range m.all {
		switch p.Name {
		case "P-001 open":
			// Where the session started outlasts where its latest step was.
			m.all[i].Session, m.all[i].Cwd = "s1", "/work/repo/"
		case "P-002 closed":
			m.all[i].Cwd = "/work/tool"
		case "P-003 home":
			m.all[i].Session, m.all[i].Cwd = "s6", filepath.Join(root, "P-003 home")
		}
	}
	did["s6"] = claude.Activity{Dir: filepath.Join(root, "P-003 home"), Branch: "own"}
	m = update(m, sessionsMsg{sessions: open, did: did})
	rows := listText(m)
	m = onProjects(m)
	out := ansi.Strip(m.render())
	lines := strings.Split(out, "\n")
	// The folder has the last line of the card, and starts under the name. The line of a project
	// without an open session has none.
	if strings.Contains(out, "tool/") {
		t.Errorf("a closed project tells its folder:\n%s", out)
	}
	for name, folder := range map[string]string{" open ": " repo/ "} {
		at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, name) && !strings.Contains(l, "Open") })
		if at < 0 {
			t.Errorf("the board lacks %q:\n%s", name, out)
			continue
		}
		column := strings.Index(lines[at], name)
		last := at + slices.IndexFunc(lines[at:], func(l string) bool { return strings.Contains(l, folder) })
		if got := strings.Index(lines[last], folder); got != column || last-at > 3 {
			t.Errorf("under %q, %q starts at %d, want %d:\n%s", name, folder, got, column, out)
		}
	}
	// A row of the list has it, from one column on. The branch follows the folder. A session that
	// left the folder where it started names none, and one whose title is its folder names
	// the branch alone.
	starts := map[int]bool{}
	for name, want := range map[string]string{"open": "repo/", "Fix the login": "web/ @ fix/login", "bench": "lab/", "api": "@ v2"} {
		found := false
		for line := range strings.SplitSeq(rows, "\n") {
			_, row, _ := strings.Cut(line, " ")
			if before, _, has := strings.Cut(line, "   "+want); has && strings.HasPrefix(row, name+"  ") {
				found, starts[lipgloss.Width(before)] = true, true
			}
		}
		if !found {
			t.Errorf("the list lacks a row of %q that has %q:\n%s", name, want, rows)
		}
	}
	if len(starts) != 1 {
		t.Errorf("the folders of the rows start at the columns %v, want one column:\n%s", starts, rows)
	}
	for _, not := range []string{"home/", "api/", "API/", "elsewhere/", "@ moved", "@ own", "lab/ @"} {
		if strings.Contains(out, not) || strings.Contains(rows, not) {
			t.Errorf("the board has %q:\n%s\n%s", not, out, rows)
		}
	}
}

func TestProjectCardNamesItsPosition(t *testing.T) {
	for _, c := range []struct{ name, label, want string }{
		{"P-001 a plan", "K1 - Something else", "\u2502 K1  repo/ "},
		{"P-001 a plan", "Something else", "\u2502 repo/ "},
	} {
		m, _ := newBoard(t, map[string]string{c.name: "active"}, Options{})
		m.all[0].Session, m.all[0].Cwd = "s1", "/work/repo"
		m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "done", Label: c.label}}})
		lines := strings.Split(ansi.Strip(m.renderCard(*m.selected(), 40, false)), "\n")
		if last := lines[len(lines)-2]; !strings.HasPrefix(lines[1], "\u2502 a plan ") || !strings.HasPrefix(last, c.want) {
			t.Errorf("under the label %q the card goes from %q to %q, want %q", c.label, lines[1], last, c.want)
		}
	}
}

// A click that selects a card must leave it under the pointer, for the second one of a double
// click.
func TestColumnsStayUnderThePointer(t *testing.T) {
	statuses := map[string]string{}
	for i := range 20 {
		statuses[fmt.Sprintf("P-%03d a project", i+1)] = []string{"", "backlog", "active", "waiting", "done"}[i%5]
	}
	m, _ := newBoard(t, statuses, Options{Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }})
	m = onProjects(update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"none": {Label: "notes"}}}))
	for _, width := range []int{60, 92, 110} {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		for start := range columns {
			from := m
			from.column = start
			from.selectCard(0)
			from.settle()
			for _, l := range from.lanes() {
				on := update(from, tea.MouseClickMsg{X: l.x + 2, Y: from.headerHeight() + 2, Button: tea.MouseLeft})
				if on.column != l.column || !slices.Equal(on.lanes(), from.lanes()) {
					t.Errorf("width %d, from column %d: a click on column %d moves %v to %v",
						width, start, l.column, from.lanes(), on.lanes())
				}
			}
		}
	}
}

func TestEdgesLeadToHiddenColumns(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "", "P-002 b": "backlog", "P-003 c": "active", "P-004 d": "done"}, Options{})
	m = update(m, tea.WindowSizeMsg{Width: 60, Height: 30})
	m = press(m, "l", "l") // to Done
	heading := func() string { return strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight()] }
	if !strings.HasPrefix(heading(), "< ") || strings.Contains(heading(), ">") {
		t.Fatalf("at the right end: %q", heading())
	}
	for range 3 {
		m = update(m, tea.MouseClickMsg{X: 0, Y: m.headerHeight(), Button: tea.MouseLeft})
	}
	if m.column != unsorted || strings.HasPrefix(heading(), "< ") {
		t.Fatalf("the left edge leads to column %d: %q", m.column, heading())
	}
	x := strings.Index(heading(), ">")
	if x < 0 {
		t.Fatalf("no mark on the right: %q", heading())
	}
	if m = update(m, tea.MouseClickMsg{X: x, Y: m.headerHeight(), Button: tea.MouseLeft}); m.column <= backlog {
		t.Errorf("the right edge leads to column %d", m.column)
	}
}

func TestColumnsKeepTheirPlace(t *testing.T) {
	m, _ := newBoard(t, map[string]string{
		"P-001 a": "", "P-002 b": "", "P-003 c": "", "P-004 d": "active", "P-005 e": "done",
	}, Options{})
	m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return p.Name == "P-004 d" })].Session = "s4"
	m.place(m.all)
	for _, step := range []struct{ key, want string }{
		{"h", "P-003 c"}, // over the empty Backlog
		{"G", "P-001 a"},
		{"l", "P-004 d"},
		{"h", "P-001 a"},
		{"h", "P-001 a"}, // nothing further left
		{"l", "P-004 d"},
		{"l", "P-005 e"}, // over the empty Waiting
		{"l", "P-005 e"},
	} {
		if m = press(m, step.key); m.selected().Name != step.want {
			t.Fatalf("%s: selected %s, want %s", step.key, m.selected().Name, step.want)
		}
	}
	m.started = true // by the keys above, on a board that runs
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s4": {State: "idle"}}})
	if m = press(m, stateKey); m.selected().Name != "P-004 d" {
		t.Fatalf("the filter shows %s", m.selected().Name)
	}
	if m = press(m, stateKey); m.filter != everything || m.selected().Name != "P-005 e" {
		t.Errorf("after the filter: %s", m.selected().Name)
	}
}

func TestWheelScrollsUnderThePointer(t *testing.T) {
	statuses := map[string]string{"P-100 z": "active"}
	for i := range 40 {
		statuses[fmt.Sprintf("P-%03d no%03d", i+1, i+1)] = "backlog"
	}
	m, _ := newBoard(t, statuses, Options{})
	at := func(text string) (x, y int) {
		for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if before, _, found := strings.Cut(line, text); found {
				return ansi.StringWidth(before), y
			}
		}
		t.Fatalf("no %q on screen", text)
		return 0, 0
	}
	x, y := at("no039")
	wheel := func(b tea.MouseButton) { m = update(m, tea.MouseWheelMsg{X: x, Y: y, Button: b}) }
	wheel(tea.MouseWheelDown)
	wheel(tea.MouseWheelDown)
	if m.selected().Name != "P-100 z" || m.first[backlog] != 2 {
		t.Fatalf("selected %s, first %d", m.selected().Name, m.first[backlog])
	}
	click := func(text string) {
		x, y := at(text)
		m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	click("no038")
	wheel(tea.MouseWheelDown)
	if m.selected().Name != "P-037 no037" {
		t.Errorf("the selection left the screen: %s", m.selected().Name)
	}
	before := m.first[backlog]
	click("more below")
	if m.first[backlog] < before+3 {
		t.Errorf("a click on \"more below\" scrolls from %d to %d", before, m.first[backlog])
	}
	for range 30 {
		click("more above")
		if m.first[backlog] == 0 {
			break
		}
	}
	if m.first[backlog] != 0 {
		t.Errorf("clicks on \"more above\" end at %d", m.first[backlog])
	}
	click("  z")
	x, y = at("  z")
	m = update(m, tea.MouseClickMsg{X: x, Y: m.height - 4, Button: tea.MouseLeft})
	if m.selected().Name != "P-100 z" {
		t.Errorf("a click on nothing selects %s", m.selected().Name)
	}
}

func TestSelectionFollowsARenamedFolder(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active", "P-003 c": "active"}, Options{})
	m = press(m, "j", "j")
	if err := os.Rename(m.selected().Dir, filepath.Join(root, "P-001 z")); err != nil {
		t.Fatal(err)
	}
	projects, err := project.Current(root)
	if err != nil {
		t.Fatal(err)
	}
	m.place(projects)
	if m.selected().Name != "P-001 z" {
		t.Errorf("selected %s", m.selected().Name)
	}
}

// A folder whose name changes in its letter case alone is still found by the name it had, where the
// disk takes no notice of the case. The selection follows it all the same, and so does the category
// that is up, so the next key is for the project that was selected.
func TestSelectionFollowsAChangeOfLetterCase(t *testing.T) {
	for name, rename := range map[string][2]string{
		"the project":  {"work/P-002 two b", "work/P-002 Two b"},
		"its category": {"work", "Work"},
	} {
		m, root := filedBoard(t, Options{}, "home/P-001 one a", "work/P-001 first d", "work/P-002 two b", "work/P-003 three c")
		m.goToCategory("work")
		for range 3 {
			if m.selected().Name == "P-002 two b" {
				break
			}
			m = press(m, "j")
		}
		if m.selected().Name != "P-002 two b" {
			t.Fatalf("%s: selected %s", name, m.selected().Name)
		}
		if err := os.Rename(filepath.Join(root, rename[0]), filepath.Join(root, rename[1])); err != nil {
			t.Fatal(err)
		}
		m = press(reload(m), moveRightKey)
		want := filepath.Join(root, rename[1])
		if name == "its category" {
			want = filepath.Join(want, "P-002 two b")
		}
		if p, err := project.Load(want); err != nil || p.Status != project.Waiting || !strings.HasSuffix(m.selected().Name, "wo b") {
			t.Errorf("%s: %s is selected in %q, and its status is %q, %v; the board says %q", name, m.selected().Name, m.category, p.Status, err, m.message)
		}
	}
}

func TestComingBackAfterAMoveSelectsTheNextCard(t *testing.T) {
	m, _ := newBoard(t, map[string]string{
		"P-005 e": "", "P-004 d": "", "P-003 c": "", "P-002 b": "", "P-001 a": "backlog",
	}, Options{})
	m = press(m, "h", "g")
	for _, want := range []string{"P-004 d", "P-003 c", "P-002 b"} {
		if m = press(m, "L", "h"); m.selected().Name != want {
			t.Errorf("selected %s, want %s", m.selected().Name, want)
		}
	}
	m, _ = newBoard(t, map[string]string{"P-003 c": "", "P-002 b": "", "P-001 a": "active"}, Options{})
	if m = press(m, "h", "G", "L", "L", "h"); m.selected().Name != "P-003 c" {
		t.Errorf("after the last card: selected %s", m.selected().Name)
	}
}

func TestMovingBackToUnsortedRestoresTheStatus(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "someday"}, Options{})
	press(m, "L", "L", "H", "H")
	p, err := project.Load(filepath.Join(root, "P-001 a"))
	if err != nil || p.Status != "someday" {
		t.Errorf("status = %q, %v", p.Status, err)
	}
}

// A worker that waits is named before the ones at work and says what it waits for.
// An idle one is counted and has no line. Neither keeps a session at work, and neither makes it wait.
func TestWorkersThatWaitOrRest(t *testing.T) {
	waiting := sessions.Worker{Name: "beta", State: "blocked", Note: "approve push"}
	resting := sessions.Worker{Name: "gamma", State: "idle"}
	show := func(session sessions.OpenSession) (model, string) {
		t.Helper()
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Sessions: func() (map[string]sessions.OpenSession, error) {
				return map[string]sessions.OpenSession{"s1": session}, nil
			},
		})
		m.all[0].Session = "s1"
		m.place(m.all)
		m = onProjects(update(m, m.loadSessions()()))
		return m, ansi.Strip(m.render())
	}

	m, card := show(sessions.OpenSession{State: "done", Workers: []sessions.Worker{waiting, resting}})
	if got := m.looked["s1"].state; got != "done" {
		t.Errorf("a session whose workers wait or rest has the state %q, want done:\n%s", got, card)
	}
	if m.count(working) != 0 || m.count(needsYou) != 0 {
		t.Errorf("working %d, needs you %d, want neither", m.count(working), m.count(needsYou))
	}

	workers := append(atWork("alpha", "delta"), resting, waiting)
	m, card = show(sessions.OpenSession{State: "done", Workers: workers})
	if got := m.looked["s1"]; got.state != "working" || got.kind != onlyWorkers {
		t.Errorf("a session with workers at work has the state %q of the kind %q", got.state, got.kind)
	}
	for _, want := range []string{workerMark + "beta" + waitsNote + ": approve push", workerMark + "3 more workers"} {
		if !strings.Contains(card, want) {
			t.Errorf("no %q on the card:\n%s", want, card)
		}
	}
	if strings.Contains(card, "gamma") {
		t.Errorf("an idle worker has a line:\n%s", card)
	}

	waiting.Note = ""
	_, card = show(sessions.OpenSession{State: "working", Workers: []sessions.Worker{resting, waiting}})
	if !strings.Contains(card, workerMark+"beta"+waitsNote+"\n") && !strings.Contains(card, workerMark+"beta"+waitsNote+" ") {
		t.Errorf("no worker that waits on the card:\n%s", card)
	}
	if strings.Contains(card, "in the background") {
		t.Errorf("a count of workers where one has a line:\n%s", card)
	}

	// A query finds a card by any of its workers.
	if said := m.looked["s1"].says(); !strings.Contains(said, "gamma") || !strings.Contains(said, "beta") {
		t.Errorf("the card says %q, without its workers that wait or rest", said)
	}
}

// The button says what a blocked session waits for, and opens the session all the same.
func TestButtonNamesWhatIsAsked(t *testing.T) {
	for kind, want := range map[string]string{
		"permission": approveButton, "question": answerButton, "auth": signInButton, "": answerButton, "other": answerButton,
	} {
		opened := false
		m, _ := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "active"}, Options{
			Open: func(project.Project, bool) (string, error) { opened = true; return "", nil },
		})
		for i := range m.all {
			m.all[i].Session = m.all[i].Name
		}
		m = pick(t, update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"P-001 a": {State: "blocked", Kind: kind, Message: "approve Bash: ls"}}}), "a")
		for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if x := strings.Index(line, want); x >= 0 {
				click := tea.MouseClickMsg{X: x + lipgloss.Width(want) - 1, Y: y, Button: tea.MouseLeft}
				if _, cmd := update(m, click).Update(tea.MouseReleaseMsg(click)); cmd != nil {
					cmd()
				}
			}
		}
		if !opened {
			t.Errorf("kind %q: no %q button that opens the session", kind, want)
		}
	}
	// A kind names the button of a blocked session only.
	if got := (session{state: "error", kind: "permission"}).button(); got != openButton {
		t.Errorf("a failed session has the button %q", got)
	}
	if got := (session{state: "working", kind: onlyWorkers}).button(); got != "" {
		t.Errorf("a session at work has the button %q", got)
	}
}

// A recap is shown on the card of a session whose turn is over, and changes nothing else:
// what it says is next never makes a session need the user.
func TestRecapIsOnlyShown(t *testing.T) {
	goal, next, said := "Painting the boat for the regatta.", "Tell me which colour you want?", "The hull is dry."
	recapped := claude.Activity{Text: said, Goal: goal, Next: next}
	stale := claude.Activity{Text: said, Goal: goal, StaleNext: next, Stale: true}
	const goalLead, nextLead = "Goal: ", "Next: "
	for name, tt := range map[string]struct {
		state      string
		did        claude.Activity
		want, lack []string
	}{
		"unread":                 {"done", recapped, []string{goalLead + goal, nextLead + next}, []string{said}},
		"idle":                   {"idle", recapped, []string{goalLead + goal, nextLead + next}, []string{said}},
		"no report":              {"", recapped, []string{goalLead + goal, nextLead + next}, []string{said}},
		"unread, said since":     {"done", stale, []string{goalLead + goal, nextLead + staleNext + " " + next}, []string{said}},
		"unread, no next step":   {"done", claude.Activity{Text: said, Goal: goal, Stale: true}, []string{goalLead + goal, said}, []string{nextLead}},
		"unread, a goal so said": {"done", claude.Activity{Text: said, Goal: "Goal: paint the boat."}, []string{goalLead + "Paint the boat."}, []string{"Goal: Goal"}},
		"unread, one old step":   {"done", claude.Activity{Text: said, StaleNext: next, Stale: true}, []string{nextLead + staleNext + " " + next}, []string{said, goalLead}},
		"unread, only a step":    {"done", claude.Activity{Text: said, Next: next}, []string{nextLead + next}, []string{said}},
		"unread, without recaps": {"done", claude.Activity{Text: said}, []string{said}, []string{nextLead}},
		"at work":                {"working", recapped, []string{said}, []string{goal, nextLead}},
		"asks for an approval":   {"blocked", recapped, nil, []string{goal, nextLead}},
		"failed":                 {"error", recapped, nil, []string{goal, nextLead}},
	} {
		t.Run(name, func(t *testing.T) {
			notices := 0
			m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
				Sessions: func() (map[string]sessions.OpenSession, error) {
					return map[string]sessions.OpenSession{"s1": {State: tt.state}}, nil
				},
				Activity: func(string) claude.Activity { return tt.did },
				Notify:   func(Notice) error { notices++; return nil },
			})
			m.all[0].Session = "s1"
			m.place(m.all)
			m = update(m, m.loadSessions()())
			if got := m.looked["s1"].state; got != state(tt.state) {
				t.Errorf("state %q, want it left at %q", got, tt.state)
			}
			if state(tt.state).isOver() && (m.count(needsYou) != 0 || notices != 0) {
				t.Errorf("a recap made a session need the user: %d counted, %d notices", m.count(needsYou), notices)
			}
			card := ansi.Strip(onProjects(m).render())
			for _, want := range tt.want {
				if !strings.Contains(card, want) {
					t.Errorf("no %q on the card:\n%s", want, card)
				}
			}
			for _, lack := range tt.lack {
				if strings.Contains(card, lack) {
					t.Errorf("%q on the card:\n%s", lack, card)
				}
			}
		})
	}
}

// A long recap takes two lines for the goal of the session and two for the next step.
func TestRecapIsCutOff(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 60))
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	m = update(m, sessionsMsg{
		sessions: map[string]sessions.OpenSession{"s1": {State: "done"}},
		did:      map[string]claude.Activity{"s1": {Text: "said", Goal: long, Next: long}},
	})
	m.setFilter(everything)
	goal, next := 0, 0
	for _, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		switch {
		case !strings.Contains(line, "word"):
		case next > 0 || strings.Contains(line, nextLabel+":"):
			next++
		default:
			goal++
		}
	}
	// The labels alone are in bold, on the selected card.
	var strong []string
	for _, line := range m.sessionLines(m.looked["s1"], 40, true) {
		for _, part := range line {
			if part.style.GetBold() {
				strong = append(strong, part.text)
			}
		}
	}
	if want := []string{goalLabel + ":", nextLabel + ":"}; !slices.Equal(strong, want) {
		t.Errorf("%q is in bold on the card, want %q", strong, want)
	}
	if goal != maxGoalLines || next != maxNextLines {
		t.Errorf("%d lines of the goal and %d of the next step", goal, next)
	}
}

// The name of a folder, of a category and a status come from outside, and reach the terminal without
// what it would act on. The project itself keeps them, since they lead to the folder.
func TestNamesHaveNothingForATerminal(t *testing.T) {
	m, _ := listBoard(t)
	const mark = "\x1b]2;"
	m.categories = []string{"wo" + mark + "rk", "home"}
	m.category = m.categories[0]
	for i := range m.all {
		p := &m.all[i]
		p.Name, p.Category = p.Name+"\n"+mark+"x", m.categories[0]
		if p.Session == "" {
			p.Status = "od\n" + mark + "d"
		}
	}
	m = update(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	for _, m := range []model{m, onProjects(m), press(onProjects(m), "m")} {
		m.place(m.all)
		m.settle()
		for range 6 {
			lines := strings.Split(m.render(), "\n")
			if strings.Contains(m.render(), mark) || len(lines) != 40 {
				t.Fatalf("%d lines, with what the terminal acts on: %v", len(lines), strings.Contains(m.render(), mark))
			}
			m = press(m, "l", "j")
		}
	}
	if !strings.Contains(m.all[0].Name, mark) {
		t.Error("the project lost its name")
	}
}
