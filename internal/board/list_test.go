package board

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

// listLook is what Rex and Claude Code tell of eight open sessions: three of projects, and
// five of none. Three need the user, one is unread, two work, one is idle, and one has
// reported nothing.
func listLook() panesMsg {
	return panesMsg{
		panes: map[string]rex.Pane{
			"s1": {Label: "B1 - P-001 Garden shed", State: "blocked", Kind: "question", Message: "Paint it green?"},
			"s2": {Label: "A2 - P-002 Bread", State: "working"},
			"s4": {Label: "A10 - P-004 Kiln", State: "done"},
			"s5": {Label: "A1 - tax forms", State: "idle"},
			"s6": {
				Label: "AA1 - seed list", State: "working",
				Tasks: append(atWork("watch the tray", "npm run dev"),
					rex.Task{Name: "count the seeds", State: "blocked", Note: "approve Bash: ls"},
					rex.Task{Name: "sort the packets", State: "idle"}),
			},
			"s7": {Label: "C1 - fence quote", State: "error", Message: "API Error: 529"},
			"s8": {Label: "D1 - recipe book", State: commitReady, Message: "feat: Add the index"},
			"s9": {Label: "E1 - old notes"},
		},
		did: map[string]claude.Activity{
			"s1": {Text: "Paint it green?", About: "We're building the shed from the kit.", Said: []string{
				"## The shed", "", "The kit has two paints:", "", "| paint | coats |", "| green | 2 |", "",
				"```", "paint --color green --coats 2 --surface the-whole-shed-inside-and-out-and-then-the-door", "```", "",
				"Paint it green?",
			}},
			"s2": {Text: "Kneading now.", Said: []string{"Kneading now."}, Steps: []claude.Step{{Text: "Read recipe.md"}}},
			"s4": {Text: "The kiln is booked for Friday.", Said: []string{"The kiln is booked for Friday."}},
			"s5": {About: "We filed the forms."},
			"s6": {Dir: "/code/seeds", Branch: "main"},
		},
	}
}

// listBoard returns a board of four projects and the sessions of listLook, with the list of
// sessions up, and the names of what was opened from it since.
func listBoard(t *testing.T) (model, *[]string) {
	t.Helper()
	opened := new([]string)
	m, _ := newBoard(t, map[string]string{
		"P-001 Garden shed": "active", "P-002 Bread": "active", "P-003 Bike": "backlog", "P-004 Kiln": "waiting",
	}, Options{
		SeenFile: filepath.Join(t.TempDir(), "seen.json"),
		Panes:    func() (map[string]rex.Pane, error) { return nil, nil },
		Open: func(p project.Project, fresh bool) (string, error) {
			if fresh {
				p.Name += ", fresh"
			}
			*opened = append(*opened, p.Name)
			return "", nil
		},
	})
	for i, p := range m.all {
		if p.Name != "P-003 Bike" {
			m.all[i].Session = "s" + p.Name[4:5]
		}
	}
	if m = update(m, listLook()); m.view != sessionsView || chosenTab(m) != "B1" {
		t.Fatalf("the board comes up on view %d with %s selected", m.view, chosenTab(m))
	}
	return m, opened
}

// listText returns the board as text, with the lines of its body cut off where the list ends:
// without the detail of the selected session.
func listText(m model) string {
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	for i := m.headerHeight(); i < min(len(lines), m.headerHeight()+m.bodyHeight()); i++ {
		lines[i] = strings.TrimRight(ansi.Truncate(lines[i], m.listWidth(), ""), " ")
	}
	return strings.Join(lines, "\n")
}

// tabs returns the rows of the list from the top, each as the position of its tab.
func tabs(m model) string {
	var tabs []string
	for _, p := range m.rows {
		pane, _ := m.pane(p)
		tab, _ := tabOf(pane.Label)
		tabs = append(tabs, tab)
	}
	return strings.Join(tabs, " ")
}

// chosenTab returns the position of the tab of the selected row.
func chosenTab(m model) string {
	p := m.selected()
	if p == nil {
		return ""
	}
	pane, _ := m.pane(*p)
	tab, _ := tabOf(pane.Label)
	return tab
}

// The list has every open session, of a project or of none, group by group, and those of
// one time in the order of the tabs. The header counts each group once.
func TestListHasEveryOpenSessionInGroups(t *testing.T) {
	m, _ := listBoard(t)
	if got, want := tabs(m), "B1 C1 D1 A10 A2 AA1 A1 E1"; got != want {
		t.Errorf("rows %s, want %s", got, want)
	}
	out := listText(m)
	counts := "8 sessions open   ! needs you 3   + unread 1   * working 2   o idle 1   ? unknown 1"
	at := 0
	for _, want := range []string{
		"SESSIONS 8   PROJECTS 4", counts,
		"NEEDS YOU 3", "P-001 Garden shed", "fence quote", "recipe book", "UNREAD 1", "P-004 Kiln",
		"WORKING 2", "P-002 Bread", "seed list", "IDLE 1", "tax forms", "UNKNOWN 1", "old notes",
	} {
		i := strings.Index(out[at:], want)
		if i < 0 {
			t.Fatalf("the list lacks %q after the rest:\n%s", want, out)
		}
		at += i + len(want)
	}
	if strings.Contains(out, "P-003 Bike") {
		t.Errorf("a project without an open session is in the list:\n%s", out)
	}

	// The projects have the same line, and their filter counts the cards that wait.
	board := ansi.Strip(press(m, viewKey).render())
	for _, want := range []string{counts, " 1 needs you "} {
		if !strings.Contains(board, want) {
			t.Errorf("the projects lack %q:\n%s", want, board)
		}
	}
}

// A row is as high as its state calls for: three lines for one to answer, two for one to
// read, and one for any other.
func TestListRows(t *testing.T) {
	m, _ := listBoard(t)
	lines := strings.Split(listText(m), "\n")
	// row returns the line that starts a session's row, and those under it up to the next row.
	row := func(name string) []string {
		t.Helper()
		at := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, name) })
		if at < 0 {
			t.Fatalf("no row of %s", name)
		}
		row := []string{strings.TrimSpace(lines[at])}
		for _, line := range lines[at+1:] {
			if !strings.HasPrefix(line, "       ") || strings.TrimSpace(line) == "" {
				break
			}
			row = append(row, strings.TrimSpace(line))
		}
		return row
	}
	for name, want := range map[string][]string{
		"P-001 Garden shed": {"! B1   P-001 Garden shed", "Paint it green?", "We're building the shed from the kit."},
		"fence quote":       {"x C1   fence quote", "API Error: 529"},
		"recipe book":       {"$ D1   recipe book", "feat: Add the index"},
		"P-004 Kiln":        {"+ A10  P-004 Kiln", "The kiln is booked for Friday."},
		"P-002 Bread":       {spinner[0] + " A2   P-002 Bread  " + doingMark + "Read recipe.md"},
		"tax forms":         {"o A1   tax forms"},
		"old notes":         {"? E1   old notes  no report"},
	} {
		if got := row(name); !slices.Equal(got, want) {
			t.Errorf("the row of %s:\n%s\nwant:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	// A row of one line says neither what its session is about nor what it said last: the
	// detail of the session does. That goes for a session at work that has taken no step too.
	for _, said := range []string{"We filed the forms.", "Kneading now."} {
		if strings.Contains(strings.Join(lines, "\n"), said) {
			t.Errorf("the list says %q:\n%s", said, strings.Join(lines, "\n"))
		}
	}
	thinking := listLook()
	thinking.did["s2"] = claude.Activity{Text: "Kneading now.", About: "We bake bread."}
	if out := listText(update(m, thinking)); !strings.Contains(out, spinner[0]+" A2   P-002 Bread\n") || strings.Contains(out, "Kneading") || strings.Contains(out, "We bake") {
		t.Errorf("the row of a session at work with no step:\n%s", out)
	}

	// What a session started is a count on its row's own line, and no names.
	seeds := row("seed list")
	if len(seeds) != 1 || !strings.HasPrefix(seeds[0], spinner[0]+" AA1  seed list  ") ||
		!strings.HasSuffix(seeds[0], "  "+taskMark+"2 in the background, 1 waits   seeds/ @ main") {
		t.Errorf("the row of the seed list:\n%s", strings.Join(seeds, "\n"))
	}
	// The count is a number alone where the list has no room for the words with the folder.
	narrow := listText(update(m, tea.WindowSizeMsg{Width: 56, Height: 30}))
	if !strings.Contains(narrow, spinner[0]+" AA1  seed list  ") || !strings.Contains(narrow, "  "+taskMark+"2, 1 waits   seeds/ @ main\n") {
		t.Errorf("the row of the seed list in a list with no room for the words:\n%s", narrow)
	}
	for _, name := range []string{"watch the tray", "npm run dev", "count the seeds", "approve Bash: ls", "sort the packets"} {
		if strings.Contains(strings.Join(lines, "\n"), name) {
			t.Errorf("the list names %q", name)
		}
	}
	// The counts go by the state of each task: one that rests is in neither.
	waiting, resting := rex.Task{Name: "w", State: "blocked"}, rex.Task{Name: "r", State: "idle"}
	beat := pulse[0] + " "
	for tasks, want := range map[*rex.Pane]string{
		{}:                                     "",
		{State: "working", Tasks: atWork("a")}: taskMark + "1 in the background",
		{State: "working", Tasks: atWork("a", "b", "c")}:                      taskMark + "3 in the background",
		{State: "working", Tasks: append(atWork("a", "b"), waiting, resting)}: taskMark + "2 in the background, 1 waits",
		{Tasks: []rex.Task{waiting, waiting}}:                                 taskMark + "2 wait",
		{Tasks: []rex.Task{resting, waiting}}:                                 taskMark + "1 waits",
		{Tasks: []rex.Task{resting}}:                                          "",
		// A session that does not work itself has the pulse before the tasks that do.
		{State: "idle", Tasks: atWork("a")}:                          beat + taskMark + "1 in the background",
		{State: "working", Kind: background, Tasks: atWork("a")}:     beat + taskMark + "1 in the background",
		{State: "blocked", Tasks: append(atWork("a", "b"), waiting)}: beat + taskMark + "2 in the background, 1 waits",
		{State: "done", Tasks: []rex.Task{waiting, resting}}:         taskMark + "1 waits",
	} {
		var got, short string
		for _, s := range m.beside(*tasks, true) {
			got += s.text
		}
		for _, s := range m.beside(*tasks, false) {
			short += s.text
		}
		if got != want || short != strings.Replace(want, " in the background", "", 1) {
			t.Errorf("%+v reads %q and in short %q, want %q", *tasks, got, short, want)
		}
	}
	// The words give way to the name of the session in a list too narrow for both.
	for _, p := range m.rows {
		if p.Session == "s6" {
			if got := ansi.Strip(m.rowLines(p, 40, m.widths(40), false)[0]); !strings.Contains(got, "AA1  seed list  ") || !strings.HasSuffix(got, taskMark+"2, 1 waits ") {
				t.Errorf("the row of the seed list in 40 columns: %q", got)
			}
		}
	}
}

// The right of a row is in columns. The time since the state was reported ends the row, as
// wide as the longest time of the list. The folder and branch end just left of it, on every
// row at the same column, and the count of what runs beside the session comes before them.
// The name has the rest: it is cut before the folder and branch are, down to minNameWidth,
// and they go where it would keep less.
func TestListRowColumns(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	now := time.Now()
	for session, since := range map[string]time.Duration{"s5": 5 * time.Minute, "s2": 14 * time.Hour, "s6": 40 * time.Second} {
		pane := look.panes[session]
		pane.Since = now.Add(-since)
		look.panes[session] = pane
	}
	look.panes["s3"] = rex.Pane{Label: "F1 - a long name of a session that runs on", State: "idle", Since: now.Add(-3 * 24 * time.Hour)}
	look.did["s5"] = claude.Activity{About: "We filed the forms.", Dir: "/home/taxes", Branch: "2026"}
	look.did["s3"] = claude.Activity{Dir: "/home/taxes", Branch: "2026"}
	m = update(m, look)
	rowOf := func(session string, width int) string {
		t.Helper()
		for _, p := range m.rows {
			if p.Session == session {
				lines := m.rowLines(p, width, m.widths(width), false)
				if got := lipgloss.Width(lines[0]); got != width {
					t.Errorf("the row of %s is %d columns wide, want %d", session, got, width)
				}
				return ansi.Strip(lines[0])
			}
		}
		t.Fatalf("no row of %s", session)
		return ""
	}
	// The column of the time is three wide here, with three columns before it and one after.
	const timeColumn = 7
	for session, want := range map[string]struct{ start, chip, time string }{
		"s5": {" o A1   tax forms  ", "   taxes/ @ 2026 ", "    5m "},
		"s2": {" " + spinner[0] + " A2   P-002 Bread  " + doingMark + "Read recipe.md  ", "", "   14h "},
		"s6": {" " + spinner[0] + " AA1  seed list  ", "  " + taskMark + "2, 1 waits   seeds/ @ main ", "   40s "},
		"s9": {" ? E1   old notes  no report  ", "", "       "},
	} {
		got := rowOf(session, 60)
		if !strings.HasPrefix(got, want.start) || !strings.HasSuffix(got, want.time) ||
			!strings.HasSuffix(ansi.Truncate(got, 60-timeColumn, ""), want.chip) {
			t.Errorf("the row of %s in 60 columns:\n%q\nwant it to start with %q, to end with %q, and to have %q before that", session, got, want.start, want.time, want.chip)
		}
	}

	// A list has the column of the time as wide as its longest, and none without a time.
	if out := listText(m); !strings.Contains(out, "   taxes/ @ 2026     5m\n") || !strings.Contains(out, "   seeds/ @ main    40s\n") {
		t.Errorf("the times of the list are not in one column:\n%s", out)
	}

	// The name is 37 columns wide, after 8 columns of the row, and the folder and branch take
	// 17 with what sets them apart. The name is cut for them while 16 columns of it show.
	for width, want := range map[int]string{
		69: " o F1   a long name of a session that runs on   taxes/ @ 2026     3d ",
		68: " o F1   a long name of a session that run...   taxes/ @ 2026     3d ",
		48: " o F1   a long name o...   taxes/ @ 2026     3d ",
		47: " o F1   a long name of a session that...    3d ",
		30: " o F1   a long name ...    3d ",
	} {
		if got := rowOf("s3", width); got != want {
			t.Errorf("the row of a long name in %d columns:\n%q\nwant:\n%q", width, got, want)
		}
	}
}

// A task that waits on a prompt of its own is on the row of its session whatever the session
// does itself, and leaves the session in its group: it is not the session that asks.
func TestListTellsOfATaskThatWaits(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	for session, tasks := range map[string][]rex.Task{
		"s4": {{Name: "glaze", State: "blocked", Note: "approve Bash: kiln on"}},                               // unread
		"s5": {{Name: "sort the receipts", State: "blocked"}, {Name: "scan", State: "blocked"}},                // idle
		"s9": {{Name: "ocr", State: "idle"}},                                                                   // no report
		"s1": {{Name: "measure", State: "blocked", Note: "approve Bash: tape"}, {Name: "x", State: "working"}}, // needs you
	} {
		pane := look.panes[session]
		pane.Tasks = tasks
		look.panes[session] = pane
	}
	m = update(m, look)
	if got, want := tabs(m), "B1 C1 D1 A10 A2 AA1 A1 E1"; got != want {
		t.Errorf("rows %s, want %s: a task that waits moved its session", got, want)
	}
	if counts := "8 sessions open   ! needs you 3   + unread 1   * working 2   o idle 1   ? unknown 1"; !strings.Contains(ansi.Strip(m.render()), counts) {
		t.Errorf("the header lacks %q:\n%s", counts, ansi.Strip(m.render()))
	}
	out := listText(m)
	lines := strings.Split(out, "\n")
	for name, want := range map[string]string{
		"P-004 Kiln":        taskMark + "1 waits",
		"tax forms":         taskMark + "2 wait",
		"P-001 Garden shed": taskMark + "1 in the background, 1 waits",
		"old notes":         "",
	} {
		at := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, name) })
		if at < 0 {
			t.Fatalf("no row of %s:\n%s", name, out)
		}
		line := strings.TrimSpace(lines[at])
		if _, count, _ := strings.Cut(line, taskMark); want == "" && strings.Contains(line, taskMark) || want != "" && !strings.HasPrefix(taskMark+count, want) {
			t.Errorf("the row of %s is %q, want %q on it", name, line, want)
		}
	}
	for _, name := range []string{"glaze", "kiln on", "sort the receipts", "ocr", "measure"} {
		if strings.Contains(out, name) {
			t.Errorf("the list names %q:\n%s", name, out)
		}
	}
}

func TestListKeys(t *testing.T) {
	m, opened := listBoard(t)
	filter := m.filter
	for _, tt := range []struct{ keys, want string }{
		{"g", "B1"}, {"j", "C1"}, {"down", "D1"}, {"k", "C1"}, {"G", "E1"}, {"j", "E1"}, {"up", "A1"}, {"g k", "B1"},
		// tab goes to the next group, and on from the last one to the first.
		{"tab", "A10"}, {"tab", "A2"}, {"j tab", "A1"}, {"tab", "E1"}, {"tab", "B1"}, {"shift+tab", "E1"}, {"shift+tab", "A1"},
		// n goes to the next session that needs the user, and on from the last one to the first.
		{"n", "B1"}, {"n", "C1"}, {"n", "D1"}, {"n", "B1"},
		// The keys of the columns do nothing here.
		{"l", "B1"}, {"h", "B1"}, {"right", "B1"},
	} {
		m = press(m, strings.Fields(tt.keys)...)
		if got := chosenTab(m); got != tt.want {
			t.Errorf("after %s the selected row is %s, want %s", tt.keys, got, tt.want)
		}
	}
	if m.filter != filter || m.view != sessionsView {
		t.Errorf("the keys of the list left filter %d and view %d", m.filter, m.view)
	}
	for _, key := range []string{"H", "L", "J", "K", "shift+left"} {
		before := tabs(m)
		if m = press(m, key); !strings.Contains(m.message, "only projects move") || tabs(m) != before || chosenTab(m) != "B1" {
			t.Errorf("%s: the board says %q, with rows %s", key, m.message, tabs(m))
		}
	}

	for _, want := range []string{"P-001 Garden shed", "C1 - fence quote"} {
		next, cmd := m.press("enter")
		if cmd == nil {
			t.Fatalf("enter does nothing on %s", want)
		}
		m = press(update(next, cmd()), "j")
		if got := (*opened)[len(*opened)-1]; got != want {
			t.Errorf("enter opened %s, want %s", got, want)
		}
	}
	// f starts the session of a project anew, from its row as from its card.
	fresh, cmd := press(m, "g").press("f")
	if cmd == nil {
		t.Fatal("f does nothing on the session of a project")
	}
	if m = update(fresh, cmd()); (*opened)[len(*opened)-1] != "P-001 Garden shed, fresh" {
		t.Errorf("f opened %s, want P-001 Garden shed, fresh", (*opened)[len(*opened)-1])
	}
	m = press(m, "G", "f")
	if !strings.Contains(m.message, "only a project can start fresh") {
		t.Errorf("f on a session of no project: the board says %q", m.message)
	}
	if out := ansi.Strip(m.render()); !strings.Contains(out, "n needs you   tab group   p projects   q quit") {
		t.Errorf("the help line of the list:\n%s", out)
	}
}

// A session that changes state goes to its group, and stays the selected one there. So does
// one that the user clears. A session that closes leaves the selection where it was.
func TestListSelectionFollowsItsSession(t *testing.T) {
	m, _ := listBoard(t)
	m = press(m, "j") // the fence quote
	look := listLook()
	failed := look.panes["s7"]
	failed.State, failed.Message = "working", ""
	look.panes["s7"] = failed
	if m = update(m, look); chosenTab(m) != "C1" || tabs(m) != "B1 D1 A10 A2 C1 AA1 A1 E1" {
		t.Errorf("after its session went back to work: selected %s of %s", chosenTab(m), tabs(m))
	}

	m = press(m, "g", clearKey)
	if chosenTab(m) != "B1" || tabs(m) != "D1 A10 B1 A2 C1 AA1 A1 E1" {
		t.Errorf("after clearing: selected %s of %s, and the board says %q", chosenTab(m), tabs(m), m.message)
	}
	out := ansi.Strip(m.render())
	for _, want := range []string{"! needs you 1   + unread 2", "+ B1   P-001 Garden shed  " + clearedNote + " ", clearKey + " needs you again"} {
		if !strings.Contains(out, want) {
			t.Errorf("the list lacks %q after clearing:\n%s", want, out)
		}
	}
	// A cleared row is one line: its name, and after it the one word that says so, in dim.
	// What it asks is in the detail, under its label, and no longer on the row.
	rows := strings.Split(listText(m), "\n")
	at := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, "P-001 Garden shed") })
	if at < 0 || !strings.HasPrefix(rows[at], " + B1   P-001 Garden shed  "+clearedNote) || strings.TrimSpace(rows[at+1]) != "" {
		t.Errorf("the cleared row and the one under it are:\n%s", strings.Join(rows[max(at, 0):], "\n"))
	}
	if list := strings.Join(rows[m.headerHeight():m.headerHeight()+m.bodyHeight()], "\n"); strings.Contains(list, "Paint it green?") || strings.Count(list, clearedNote) != 1 {
		t.Errorf("the list has what the cleared session asks, or says %q more than once:\n%s", clearedNote, list)
	}
	if detail := detailText(m); !slices.Contains(detail, " "+clearedLabel+"  "+clearedMark+" Paint it green?") {
		t.Errorf("the detail of the cleared session lacks what it asked:\n%s", strings.Join(detail, "\n"))
	}
	if drawn := press(m, "j").render(); !strings.Contains(drawn, dim.Render("  "+clearedNote)) {
		t.Errorf("the word of a cleared row is not in dim:\n%q", drawn)
	}
	// The word is there whole or not at all, and a name gives way to it as it does to the
	// columns: down to minNameWidth. The row has 8 columns before its name of 17, and one
	// after: with 16 of the name and the word, 34. A narrower row is as it is without the word.
	shed := *m.selected()
	plain := m
	plain.set = nil
	const start, whole, word = " + B1   ", "P-001 Garden shed", "  " + clearedNote
	for width := 20; width <= 120; width++ {
		lines := m.rowLines(shed, width, m.widths(width), false)
		text := ansi.Strip(lines[0])
		if len(lines) != 1 || lipgloss.Width(lines[0]) != width {
			t.Fatalf("in %d columns the cleared row has %d lines, the first %d wide:\n%s", width, len(lines), lipgloss.Width(lines[0]), text)
		}
		bare := ansi.Strip(plain.rowLines(shed, width, plain.widths(width), false)[0])
		before, _, has := strings.Cut(text, word)
		name, cut := strings.CutSuffix(strings.TrimPrefix(before, start), "...")
		switch {
		case has != (width >= 34), !has && text != bare:
			t.Errorf("in %d columns the cleared row is\n%q\nand without the clearing\n%q", width, text, bare)
		case has && !strings.HasPrefix(before, start), has && !cut && name != whole,
			has && cut && (!strings.HasPrefix(whole, name) || len(name)+3 < minNameWidth):
			t.Errorf("in %d columns the cleared row has the name %q before its word:\n%q", width, name, text)
		}
	}
	// A name that the columns cut keeps the word: it is cut further, and the row keeps the
	// columns that it has room for beside minNameWidth of its name.
	forms := look.panes["s5"]
	forms.Label += " for the year and all of the receipts"
	look.panes["s5"] = forms
	look.did["s5"] = claude.Activity{Model: "Fable 5.2", Dir: "/code/taxes", Branch: "main"}
	long := update(m, look)
	long.set = map[string]bool{"s5": true}
	for _, p := range long.rows {
		for width, columns := range map[int]string{57: "  fable 5.2 ", 70: "   taxes/ @ main  ", 87: "   taxes/ @ main  "} {
			if p.Session != "s5" {
				continue
			}
			text := ansi.Strip(long.rowLines(p, width, long.widths(width), false)[0])
			if !strings.Contains(text, "..."+word+"  ") || !strings.HasSuffix(text, columns) || lipgloss.Width(text) != width {
				t.Errorf("in %d columns the cleared row of a long name is\n%q", width, text)
			}
		}
		if p.Session != "s5" {
			continue
		}
		// Where the list has a column of folders that this row has no room for beside its
		// word, the row leaves the folder out and keeps the word.
		cols := long.widths(87)
		if text := ansi.Strip(long.rowLines(p, 57, cols, false)[0]); cols.chip == 0 || !strings.HasSuffix(text, "..."+word+"  fable 5.2 ") {
			t.Errorf("in 57 columns, with a column of folders %d wide, the cleared row is\n%q", cols.chip, text)
		}
		// A session that waits again has no word, and its row keeps no room for one.
		again, bare := long, long
		again.panes, bare.set = maps.Clone(long.panes), nil
		forms.State = "blocked"
		again.panes["s5"] = forms
		bare.panes = again.panes
		if with, without := again.rowLines(p, 57, cols, false), bare.rowLines(p, 57, cols, false); !slices.Equal(with, without) || !strings.Contains(with[0], "taxes/ @ main") {
			t.Errorf("a row that waits again, cleared before and not:\n%q\n%q", with, without)
		}
	}
	// A cleared session that was seen since rests among the idle ones, with the word as well.
	seen := m
	seen.set = map[string]bool{"s5": true}
	for _, p := range seen.rows {
		if pane, _ := seen.pane(p); strings.Contains(pane.Label, "tax forms") {
			lines := seen.rowLines(p, 87, seen.widths(87), false)
			if text := ansi.Strip(lines[0]); len(lines) != 1 || !strings.HasPrefix(text, " o A1   tax forms  "+clearedNote+" ") {
				t.Errorf("the row of an idle session that was cleared has %d lines:\n%q", len(lines), text)
			}
		}
	}
	if m = press(m, clearKey); chosenTab(m) != "B1" || tabs(m) != "B1 D1 A10 A2 C1 AA1 A1 E1" {
		t.Errorf("after taking that back: selected %s of %s", chosenTab(m), tabs(m))
	}
	if m = press(m, "G", clearKey); !strings.Contains(m.message, "only a session that needs you can be cleared") {
		t.Errorf("c on a session that has no report: the board says %q", m.message)
	}

	m = press(m, "g", "j") // the recipe book
	delete(look.panes, "s8")
	if m = update(m, look); chosenTab(m) != "A10" || tabs(m) != "B1 A10 A2 C1 AA1 A1 E1" {
		t.Errorf("after its session closed: selected %s of %s", chosenTab(m), tabs(m))
	}
	m = press(m, "G")
	delete(look.panes, "s9")
	if m = update(m, look); chosenTab(m) != "A1" {
		t.Errorf("after the last session closed: selected %s", chosenTab(m))
	}
	if m = update(m, panesMsg{panes: map[string]rex.Pane{}}); m.selected() != nil ||
		!strings.Contains(ansi.Strip(m.render()), "no session is open; "+viewKey+" shows the projects") {
		t.Errorf("with no session open the list reads:\n%s", ansi.Strip(m.render()))
	}
	if next, cmd := m.press("enter"); cmd != nil || next.message != "" {
		t.Errorf("enter on an empty list does something, and the board says %q", next.message)
	}
}

// Within a group the rows go by the time that their ages count from, the latest first, so
// the ages grow down a group. Tabs order the rows of one time, and a session that has no
// time comes after those that have one. The groups keep their order, and the selected
// session stays selected wherever it goes.
func TestListOrdersAGroupByTime(t *testing.T) {
	m, _ := listBoard(t)
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 60})
	now := time.Now()
	look := listLook()
	for tab, name := range map[string]string{"J1": "plant list", "K1": "bike parts", "L1": "choir notes", "M1": "spare keys", "O1": "soup stock"} {
		look.panes["of "+tab] = rex.Pane{Label: tab + " - " + name, State: "idle"}
	}
	// set has each session in its state for so long, and ten seconds more: an age that is
	// read later says the same.
	set := func(times map[string]time.Duration) {
		for session, d := range times {
			pane := look.panes[session]
			pane.Since = now.Add(-d - 10*time.Second)
			look.panes[session] = pane
		}
	}
	const day = 24 * time.Hour
	set(map[string]time.Duration{
		"s1": 2 * time.Hour, "s7": 5 * time.Minute, "s8": 3 * day, // B1, C1 and D1 need the user
		"s4": 9 * time.Minute,                    // A10 is unread
		"s2": 6 * time.Minute, "s6": time.Minute, // A2 and AA1 work
		"s5": 2 * day, "of J1": 4 * time.Hour, "of K1": 2 * day, "of L1": 22 * time.Hour, "of O1": 2 * time.Minute, // at rest
	})
	m = update(m, look)
	if got, want := tabs(m), "C1 B1 D1 A10 AA1 A2 O1 J1 L1 A1 K1 M1 E1"; got != want || chosenTab(m) != "B1" {
		t.Errorf("rows %s with %s selected, want %s with B1", got, chosenTab(m), want)
	}
	// Each row ends with its age, so the ages of a group read from the least to the most.
	lines := strings.Split(listText(m), "\n")
	for tab, age := range map[string]string{
		"C1": "5m", "B1": "2h", "D1": "3d", "A10": "9m", "AA1": "1m", "A2": "6m", "O1": "2m", "J1": "4h", "L1": "22h", "A1": "2d", "K1": "2d",
	} {
		if !slices.ContainsFunc(lines, func(line string) bool {
			return strings.Contains(line, " "+tab+" ") && strings.HasSuffix(line, " "+age)
		}) {
			t.Errorf("no row of %s that ends with %s:\n%s", tab, age, listText(m))
		}
	}

	// A session that reports goes to the top of its group, and stays selected there.
	for range m.rows {
		if chosenTab(m) != "L1" {
			m = press(m, "j")
		}
	}
	set(map[string]time.Duration{"of L1": 0})
	if m = update(m, look); chosenTab(m) != "L1" || tabs(m) != "C1 B1 D1 A10 AA1 A2 L1 O1 J1 A1 K1 M1 E1" {
		t.Errorf("after its session reported: selected %s of %s", chosenTab(m), tabs(m))
	}
	// So does one that others go past.
	set(map[string]time.Duration{"of M1": 0, "of K1": 0})
	if m = update(m, look); chosenTab(m) != "L1" || tabs(m) != "C1 B1 D1 A10 AA1 A2 K1 L1 M1 O1 J1 A1 E1" {
		t.Errorf("after two more reported at that time: selected %s of %s", chosenTab(m), tabs(m))
	}
}

// A list too long for the screen scrolls with the selection. A line above the rows and one
// below count those that do not show, and how many of them need the user.
func TestListScrolls(t *testing.T) {
	m, _ := listBoard(t)
	m = update(m, tea.WindowSizeMsg{Width: 100, Height: 16})
	// fold returns those lines, and the first of the list.
	fold := func(m model) (above, below, first string) {
		lines := strings.Split(ansi.Strip(m.render()), "\n")
		body := lines[m.headerHeight() : m.headerHeight()+m.bodyHeight()]
		for i := len(body) - 1; i > 0; i-- {
			if strings.Contains(body[i], " more below") {
				below = strings.TrimSpace(body[i])
			}
		}
		if first = strings.TrimSpace(body[0]); strings.Contains(first, " more above") {
			above = first
		}
		return above, below, first
	}
	_, from, to := m.onScreen()
	if from != 0 || to >= len(m.rows) || to < 3 {
		t.Fatalf("rows %d to %d of %d show", from, to, len(m.rows))
	}
	// With no row above, the list starts with the heading of its first group.
	if above, below, first := fold(m); above != "" || below != fmt.Sprintf("%d more below", len(m.rows)-to) || first != "NEEDS YOU 3" {
		t.Errorf("at the top the list has %q above and %q below, and starts with %q", above, below, first)
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if got, want := strings.TrimRight(lines[0], " "), "8 sessions open   ! needs you 3   + unread 1   * working 2   o idle 1   ? unknown 1"; got != want {
		t.Errorf("the one line of a short header is %q, want %q", got, want)
	}

	m = press(m, "G")
	_, from, to = m.onScreen()
	if to != len(m.rows) || from < 3 || chosenTab(m) != "E1" {
		t.Fatalf("at the end rows %d to %d of %d show, selected %s", from, to, len(m.rows), chosenTab(m))
	}
	if above, below, first := fold(m); above != fmt.Sprintf("%d more above, 3 need you", from) || below != "" || first != above {
		t.Errorf("at the end the list has %q above and %q below, and starts with %q", above, below, first)
	}
	// One of the three is above still.
	m.top = 1
	_, from, _ = m.listing(m.listWidth(), m.bodyHeight(), -1)
	if got := ansi.Strip(m.foldLine(0, from, "above")); from != 1 || got != "  1 more above, 1 needs you" {
		t.Errorf("with %d rows above, the line reads %q", from, got)
	}

	// The wheel moves the rows, and the selection only when its row leaves the screen.
	m = press(m, "g")
	wheel := tea.MouseWheelMsg{X: 5, Y: m.headerHeight() + 2, Button: tea.MouseWheelDown}
	if m = update(m, wheel); m.top != 1 || chosenTab(m) != "C1" {
		t.Errorf("the wheel left the top row at %d and %s selected", m.top, chosenTab(m))
	}
	wheel.Button = tea.MouseWheelUp
	if m = update(m, wheel); m.top != 0 || chosenTab(m) != "C1" {
		t.Errorf("the wheel back left the top row at %d and %s selected", m.top, chosenTab(m))
	}
	// A click on the line that counts the rows below shows them.
	entries, from, to := m.onScreen()
	if from != 0 {
		t.Fatalf("rows from %d show, want from the first", from)
	}
	y := m.headerHeight()
	for _, e := range entries[:to] {
		y += strings.Count(e.text, "\n") + 1
	}
	if m = update(m, tea.MouseClickMsg{X: 5, Y: y, Button: tea.MouseLeft}); m.top == 0 {
		t.Errorf("a click on %q does not scroll", strings.Split(ansi.Strip(m.render()), "\n")[y])
	}
}

// The list and the detail of the selected session start on one line of the screen: the second
// under the last line of the header that says something, be it the counts or a limit of the
// plan. The list starts there with the heading of its first group, or with the line that
// counts the rows above.
func TestListAndDetailStartOnOneLine(t *testing.T) {
	const day = 24 * time.Hour
	resets := time.Now().Add(4 * day)
	week := []claude.Limit{
		{Name: "All models", Used: 20, Resets: resets, Window: 7 * day},
		{Name: "Fable", Used: 35, Resets: resets, Window: 7 * day},
	}
	hours := claude.Limit{Name: "5h", Used: 5, Resets: time.Now().Add(time.Hour), Window: 5 * time.Hour}
	for _, tt := range []struct {
		name          string
		width, height int
		plan          bool // whether the board reads the limits of the plan
		limits        []claude.Limit
		header        int    // how many lines the header has, with the empty one it ends with
		last          string // what the last one that says something says
	}{
		{"roomy, the limits of the week", 169, 46, true, week, 6, "Fable"},
		{"roomy, a limit before them", 169, 46, true, append([]claude.Limit{hours}, week...), 6, "Fable"},
		{"roomy, one limit", 169, 46, true, week[:1], 5, "All models"},
		{"roomy, no limit read", 169, 46, true, nil, 4, "8 sessions open"},
		{"the limits of the week", 169, 30, true, week, 5, "Fable"},
		{"a limit before them", 169, 30, true, append([]claude.Limit{hours}, week...), 5, "Fable"},
		{"no limit read", 169, 30, true, nil, 3, "8 sessions open"},
		{"no limits", 169, 46, false, nil, 3, "8 sessions open"},
		{"as narrow as the detail gets", 118, 46, true, week, 6, "Fable"},
		// The header of a low terminal is one line, and has no empty one under it.
		{"a low terminal", 169, 20, true, week, 1, "8 sessions open"},
		{"a lower one", 169, 9, true, week, 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := listBoard(t)
			if tt.plan {
				m.opts.Limits = func(time.Duration) claude.Limits { return claude.Limits{} }
			}
			look := listLook()
			look.limits = claude.Limits{At: time.Now(), Each: tt.limits}
			m = update(update(m, tea.WindowSizeMsg{Width: tt.width, Height: tt.height}), look)
			check := func(m model, first string) {
				t.Helper()
				lines := strings.Split(ansi.Strip(m.render()), "\n")
				top := m.headerHeight()
				said := max(top-2, 0) // the last line that says something
				if top != tt.header || top > 0 && !strings.Contains(lines[said], tt.last) || top > 1 && strings.TrimSpace(lines[top-1]) != "" {
					t.Fatalf("the header has %d lines, want %d: the last that says something with %q, and an empty one after it:\n%s",
						top, tt.header, tt.last, strings.Join(lines[:top+1], "\n"))
				}
				list := strings.TrimSpace(ansi.Truncate(lines[top], m.listWidth(), ""))
				detail := ansi.Cut(lines[top], m.listWidth(), tt.width)
				pane, _ := m.pane(*m.selected())
				_, name, _ := m.naming(*m.selected(), pane)
				if !strings.Contains(list, first) || !strings.Contains(detail, " "+name+" ") {
					t.Errorf("the line under the header has %q in the list and %q in the detail, want %q and %q:\n%s",
						list, detail, first, name, strings.Join(lines[:top+2], "\n"))
				}
			}
			check(m, "NEEDS YOU 3")
			// A list too high for its room starts with the count of the rows above.
			if m = press(m, "G"); tt.height < 24 {
				check(m, " more above, 3 need you")
			}
		})
	}
}

// A click selects a row, wherever on its lines it lands, and a second one opens it.
func TestListClicks(t *testing.T) {
	m, opened := listBoard(t)
	at := func(m model, text string) (x, y int) {
		t.Helper()
		for y, line := range strings.Split(listText(m), "\n") {
			if x := strings.Index(line, text); x >= 0 {
				return x, y
			}
		}
		t.Fatalf("no %q on the board", text)
		return 0, 0
	}
	click := func(m model, x, y int) (model, tea.Cmd) {
		press := tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
		next, cmd := update(m, press).Update(tea.MouseReleaseMsg(press))
		return next.(model), cmd
	}
	x, y := at(m, "API Error: 529")
	m, cmd := click(m, x, y)
	if chosenTab(m) != "C1" || cmd != nil {
		t.Fatalf("a click on what the fence quote says selected %s", chosenTab(m))
	}
	if m, cmd = click(m, x, y-1); cmd == nil {
		t.Fatal("a second click on the fence quote does not open it")
	}
	if m = update(m, cmd()); !slices.Equal(*opened, []string{"C1 - fence quote"}) {
		t.Errorf("the click opened %v", *opened)
	}
	// A heading is no row, and a drag moves nothing.
	x, y = at(m, "WORKING 2")
	if m, cmd = click(m, x, y); chosenTab(m) != "C1" || cmd != nil {
		t.Errorf("a click on a heading selected %s", chosenTab(m))
	}
	x, y = at(m, "tax forms")
	m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m = update(m, tea.MouseMotionMsg{X: x + 40, Y: y - 6, Button: tea.MouseLeft})
	if m = update(m, tea.MouseReleaseMsg{X: x + 40, Y: y - 6, Button: tea.MouseLeft}); chosenTab(m) != "A1" || tabs(m) != "B1 C1 D1 A10 A2 AA1 A1 E1" {
		t.Errorf("a drag left %s selected of %s", chosenTab(m), tabs(m))
	}

	// The names of the views in the header take a click, and so does the key on the help line.
	x, y = at(m, "PROJECTS 4")
	if m, _ = click(m, x+2, y); m.view != projectsView {
		t.Fatal("a click on PROJECTS does not show the projects")
	}
	// The session is of no project, so the projects have the card that they had selected.
	if m.selected() == nil || m.selected().Name != "P-002 Bread" || m.filter != everything {
		t.Fatalf("the projects come up on %+v under filter %d", m.selected(), m.filter)
	}
	x, y = at(m, "SESSIONS 8")
	if m, _ = click(m, x, y); m.view != sessionsView || chosenTab(m) != "A1" {
		t.Fatalf("a click on SESSIONS left view %d and %s selected", m.view, chosenTab(m))
	}
	x, y = at(m, viewKey+" projects")
	if m, _ = click(m, x, y); m.view != projectsView {
		t.Error("a click on the key of the help line does not show the projects")
	}
	x, y = at(m, viewKey+" sessions")
	if m, _ = click(m, x, y); m.view != sessionsView {
		t.Error("a click on the key of the help line does not show the sessions")
	}
}

// What is selected in one view is selected in the other, where that one has it too.
func TestViewsShareTheSelection(t *testing.T) {
	m, _ := listBoard(t)
	m = press(m, "G", "k", "k", "k") // P-002 Bread
	if m.selected().Name != "P-002 Bread" {
		t.Fatalf("selected %s", m.selected().Name)
	}
	m = press(m, viewKey)
	if m.view != projectsView || m.selected() == nil || m.selected().Name != "P-002 Bread" {
		t.Fatalf("the projects come up on %+v", m.selected())
	}
	for m.selected().Name != "P-003 Bike" {
		before := key(*m.selected())
		if m = press(m, "h"); key(*m.selected()) == before {
			t.Fatal("no way to the card of the project without a session")
		}
	}
	// The list has no row of a project without a session, and stays on the row that it had.
	if m = press(m, viewKey); m.view != sessionsView || m.selected().Name != "P-002 Bread" {
		t.Errorf("the list comes back on %s", m.selected().Name)
	}
	// The card that was selected is so still.
	if m = press(m, "g", viewKey); m.selected().Name != "P-001 Garden shed" {
		t.Errorf("the projects come back on %s", m.selected().Name)
	}

	// A filter of the projects that hides the card of the session gives way to one that has it.
	if m.setFilter(working); m.selected().Name == "P-001 Garden shed" {
		t.Fatal("a session that needs you is among those at work")
	}
	m = press(m, viewKey, "g")
	if m = press(m, viewKey); m.filter != blocked || m.selected().Name != "P-001 Garden shed" {
		t.Errorf("the projects come up on %s under filter %d", m.selected().Name, m.filter)
	}
	// The filter goes with its card while the list is up too, so the card is there on the way back.
	m = press(m, viewKey)
	look := listLook()
	answered := look.panes["s1"]
	answered.State = "working"
	look.panes["s1"] = answered
	if m = update(m, look); m.view != sessionsView || chosenTab(m) != "B1" || m.filter != working {
		t.Errorf("after an answer the list has %s selected, and the projects filter %d", chosenTab(m), m.filter)
	}
	if m = press(m, viewKey); m.filter != working || m.selected().Name != "P-001 Garden shed" {
		t.Errorf("the projects come back on %s under filter %d", m.selected().Name, m.filter)
	}

	// A board that does not look at sessions has no list of them.
	alone, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if alone = press(alone, viewKey); alone.view != projectsView || strings.Contains(alone.help(), viewKey+" sessions") {
		t.Errorf("without sessions to look at: view %d, keys %q", alone.view, alone.help())
	}
	if out := ansi.Strip(alone.render()); strings.Contains(out, "SESSIONS") || !strings.Contains(out, "PROJECTS") {
		t.Errorf("without sessions to look at the board reads:\n%s", out)
	}
}

// From the projects, n puts the list up on its first session that needs the user, under
// whatever filter the projects are, and says so when none does.
func TestNeedsYouKeyLeadsToTheList(t *testing.T) {
	m, _ := listBoard(t)
	m = onProjects(press(m, "G"))
	m.setFilter(working)
	if m.view != projectsView || m.selected().Name != "P-002 Bread" {
		t.Fatalf("view %d, with %s selected", m.view, m.selected().Name)
	}
	for _, want := range []string{"B1", "C1", "D1", "B1"} {
		if m = press(m, "n"); m.view != sessionsView || chosenTab(m) != want || m.filter != working || m.message != "" {
			t.Fatalf("n: view %d with %s selected, want %s; filter %d, message %q", m.view, chosenTab(m), want, m.filter, m.message)
		}
	}
	// The way back has the card of that session, under a filter that shows it.
	if m = press(m, viewKey); m.selected().Name != "P-001 Garden shed" || m.filter != blocked {
		t.Errorf("back on the projects: %s selected under filter %d", m.selected().Name, m.filter)
	}

	look := listLook()
	for session, pane := range look.panes {
		pane.State = "idle"
		look.panes[session] = pane
	}
	m = update(m, look)
	if m = press(m, "n"); m.view != projectsView || m.message != "nothing needs you" {
		t.Errorf("with nothing that needs you: view %d, message %q", m.view, m.message)
	}
	if m = press(m, viewKey, "n"); m.view != sessionsView || m.message != "nothing needs you" {
		t.Errorf("the same in the list: view %d, message %q", m.view, m.message)
	}
	// A board that does not look at sessions has none that needs the user.
	alone, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	if alone = press(alone, "n"); alone.view != projectsView || alone.message != "nothing needs you" {
		t.Errorf("without sessions to look at: view %d, message %q", alone.view, alone.message)
	}
}

// A search in the list goes through the sessions: their tabs, names, folders and words.
func TestFindInList(t *testing.T) {
	m, opened := listBoard(t)
	m = press(m, "j")
	m = update(m, tea.KeyPressMsg{Code: '/', Text: "/"})
	if out := ansi.Strip(m.render()); !m.finding || !strings.Contains(out, findPrompts[sessionsView]) {
		t.Fatalf("/ in the list:\n%s", out)
	}
	for query, want := range map[string]string{
		"quote": "C1", "green": "B1", "seeds main": "AA1", "tray": "AA1", "approve": "AA1", "e1": "E1", "p-004": "A10", "4": "A10",
		"the": "B1 D1 A10 AA1 A1", "kiln bread": "", "bike": "",
	} {
		found := typed(m, query)
		if got := tabs(found); got != want {
			t.Errorf("%q finds %s, want %s", query, got, want)
		}
		if want == "" && !strings.Contains(ansi.Strip(found.render()), "no match") {
			t.Errorf("%q: the board does not say that nothing matches", query)
		}
	}
	m = typed(m, "re")
	if got := tabs(m); got != "B1 D1 A2" || chosenTab(m) != "B1" {
		t.Fatalf("re finds %s, with %s selected", got, chosenTab(m))
	}
	m = update(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if chosenTab(m) != "D1" {
		t.Errorf("the arrow selects %s", chosenTab(m))
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter does not open what was found")
	}
	if m = update(next.(model), cmd()); m.finding || !slices.Equal(*opened, []string{"D1 - recipe book"}) || len(m.rows) != 8 || chosenTab(m) != "D1" {
		t.Errorf("after enter: opened %v, %d rows, %s selected", *opened, len(m.rows), chosenTab(m))
	}

	// esc ends a search, and the row that it found stays selected.
	m = typed(update(m, tea.KeyPressMsg{Code: '/', Text: "/"}), "tax")
	if m = update(m, tea.KeyPressMsg{Code: tea.KeyEscape}); m.finding || len(m.rows) != 8 || chosenTab(m) != "A1" || m.view != sessionsView {
		t.Errorf("after esc: %d rows, %s selected, view %d", len(m.rows), chosenTab(m), m.view)
	}
}

// The spinner of the rows turns in place, as the one of the cards does.
func TestSpinnerTurnsOnTheList(t *testing.T) {
	m, _ := listBoard(t)
	m.drawn.changed()
	for turn := range 9 {
		if got, want := m.View().Content, m.render(); got != want {
			t.Fatalf("turn %d: the list that is shown is not the list as it is", turn)
		}
		if turn >= 2 && (!m.drawn.known || len(m.drawn.spots) != 2) {
			t.Errorf("turn %d: the spinner is at %v, known %v, and 2 sessions work", turn, m.drawn.spots, m.drawn.known)
		}
		m = update(m, spinMsg{})
	}
}
