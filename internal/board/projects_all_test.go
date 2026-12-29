package board

import (
	"fmt"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
)

// allBoard returns the projects view with all categories shown, over a workspace with these projects,
// each with its status. The categories in empty have none.
func allBoard(t *testing.T, opts Options, statuses map[string]string, empty ...string) (model, string) {
	t.Helper()
	names := slices.Sorted(maps.Keys(statuses))
	m, root := filedBoard(t, opts, slices.Concat(names, empty)...)
	for _, name := range names {
		note(t, root, name, "status: "+statuses[name]+"\nclaude_session: "+name[len(name)-1:]+"\n", created)
	}
	m = reload(m)
	if opts.Sessions != nil {
		m = onProjects(update(m, m.loadSessions()()))
	}
	m.goToCategory(project.All)
	m.settle()
	return m, root
}

// three has three categories of uneven size that share a number. The numbers of the last one
// are the highest, so that the order of the ranks is not that of the categories.
var three = map[string]string{
	"career/P-004 kiln": "backlog", "career/P-005 press": "backlog", "career/P-006 grant": "active",
	"personal/P-004 shed": "waiting",
	"research/P-007 clay": "backlog", "research/P-008 ash": "backlog", "research/P-009 glaze": "backlog", "research/P-004 salt": "active",
}

// fullOrder returns the full names of the cards of a column, from the top.
func fullOrder(m model, column int) []string {
	var names []string
	for _, p := range m.cards[column] {
		names = append(names, p.FullName())
	}
	return names
}

// point returns where the board has a text under its header.
func point(t *testing.T, m model, text string) (x, y int) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if before, _, found := strings.Cut(line, text); found && y >= m.headerHeight() {
			return ansi.StringWidth(before), y
		}
	}
	t.Fatalf("no %q on the board\n%s", text, ansi.Strip(m.render()))
	return 0, 0
}

func clickOn(t *testing.T, m model, text string) model {
	t.Helper()
	x, y := point(t, m, text)
	return update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// Each column has what the categories have in it, one after another, each in its own order.
func TestAllHasTheColumnsOfEveryCategory(t *testing.T) {
	statuses := maps.Clone(three)
	for i := range maxDone + 3 {
		statuses[fmt.Sprintf("career/P-%03d old", 20+i)] = "done"
		statuses[fmt.Sprintf("research/P-%03d older", 40+i)] = "done"
	}
	statuses["personal/P-030 one"] = "done"
	m, _ := allBoard(t, Options{}, statuses, "empty")
	if got, want := categoryLine(m)+"  ", roomy("All 35  career 16  empty 0  personal 2  research 17"); got != want {
		t.Errorf("the header has %q, want %q", got, want)
	}
	if m.count(everything) != 35 {
		t.Errorf("the filter counts %d", m.count(everything))
	}
	each, older := make([][]string, len(columns)), 0
	for _, category := range m.categories {
		one := m
		one.goToCategory(category)
		older += one.older
		for c := range columns {
			each[c] = append(each[c], fullOrder(one, c)...)
		}
	}
	for c := range columns {
		if got := fullOrder(m, c); !slices.Equal(got, each[c]) {
			t.Errorf("column %d has %q, want %q", c, got, each[c])
		}
		if heading := ansi.Strip(m.heading(c)); !strings.HasSuffix(heading, fmt.Sprintf(" %d", len(each[c]))) {
			t.Errorf("%d cards are under %q", len(each[c]), heading)
		}
	}
	if m.older != older || older != 6 {
		t.Errorf("%d done earlier, want %d", m.older, older)
	}
}

// A category has a heading over its cards, and none in a column where it has no card.
func TestAllHasAHeadingForEachGroup(t *testing.T) {
	m, _ := allBoard(t, Options{}, three, "empty")
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 50})
	for _, l := range m.lanes() {
		var got []string
		for line := range strings.Lines(ansi.Strip(m.renderLane(l))) {
			if name := strings.TrimSpace(line); slices.Contains(m.categories, name) {
				got = append(got, name)
			}
		}
		want := map[int][]string{backlog: {"career", "research"}, active: {"career", "research"}, waiting: {"personal"}}[l.column]
		if !slices.Equal(got, want) {
			t.Errorf("column %d has the headings %q, want %q", l.column, got, want)
		}
	}
	m = press(m, categoryKey)
	if text := ansi.Strip(m.renderLane(laneOf(t, m, backlog))); strings.Contains(text, "career") {
		t.Errorf("a single category has a heading:\n%s", text)
	}
}

// The keys go over the cards, and a tap on a heading selects none.
func TestSelectionSkipsTheHeadings(t *testing.T) {
	m, _ := allBoard(t, Options{}, three)
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 50})
	m = clickOn(t, m, "press")
	want := []string{"career/P-005 press", "career/P-004 kiln", "research/P-009 glaze", "research/P-008 ash", "research/P-007 clay"}
	for i, name := range want {
		if got := m.card().FullName(); got != name {
			t.Errorf("after %d times j %q is selected, want %q", i, got, name)
		}
		m = press(m, downKey)
	}
	if m = press(m, firstKey); m.card().FullName() != want[0] {
		t.Errorf("g selects %q", m.card().FullName())
	}
	if m = press(m, lastKey); m.card().FullName() != want[4] {
		t.Errorf("G selects %q", m.card().FullName())
	}
	column, headings := laneOf(t, m, backlog), 0
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if name := strings.TrimSpace(ansi.Cut(line, column.x, column.x+column.width)); y > m.headerHeight() && slices.Contains(m.categories, name) {
			headings++
			if after := update(m, tea.MouseClickMsg{X: column.x + 1, Y: y, Button: tea.MouseLeft}); after.picked != m.picked || after.held.key != "" {
				t.Errorf("a tap on the heading %s selects %q", name, after.card().FullName())
			}
		}
	}
	if headings != 2 {
		t.Errorf("%d headings were tapped", headings)
	}
	for _, p := range m.cards[backlog] {
		if after := clickOn(t, m, p.Name[6:]); after.card().Name != p.Name {
			t.Errorf("a tap on %s selects %s", p.Name, after.card().Name)
		}
	}
}

// A card goes up and down among those of its category, and never past them.
func TestReorderingStaysInTheCategory(t *testing.T) {
	m, root := allBoard(t, Options{}, three)
	m = clickOn(t, m, "press")
	others := noted(t, root, "research/P-009 glaze") + noted(t, root, "career/P-004 kiln")
	if m = press(m, moveDownKey); m.message != "career/P-005 press moved down" {
		t.Errorf("it says %q", m.message)
	}
	want := []string{"career/P-004 kiln", "career/P-005 press", "research/P-009 glaze", "research/P-008 ash", "research/P-007 clay"}
	was := noted(t, root, "career/P-005 press")
	for range 2 {
		m = press(m, moveDownKey)
		if m.message != "career/P-005 press is the last of the cards in career; a card stays in its category" {
			t.Errorf("at the edge it says %q", m.message)
		}
	}
	if got := fullOrder(m, backlog); !slices.Equal(got, want) || noted(t, root, "career/P-005 press") != was {
		t.Errorf("past the edge the order is %q, want %q", got, want)
	}
	m = press(m, downKey, moveUpKey)
	if got := fullOrder(m, backlog); !slices.Equal(got, want) || !strings.Contains(m.message, "research/P-009 glaze is the first of the cards in research") {
		t.Errorf("up from the first of research: %q, %q", got, m.message)
	}
	if now := noted(t, root, "research/P-009 glaze") + noted(t, root, "career/P-004 kiln"); now != others {
		t.Errorf("other notes were written:\n%s", now)
	}
	// At the end of the column there is nothing to say, as in a single category.
	if m = press(m, lastKey, moveDownKey); m.message != "" {
		t.Errorf("at the end of the column it says %q", m.message)
	}
}

// A card that is dragged over those of another category lands in its own, and the board says so
// before the release: in the footer, and with that heading in orange.
func TestDraggingStaysInTheCategory(t *testing.T) {
	for _, tt := range []struct {
		from, over, says string
		column           int
		cards            []string
	}{
		{"press", "ash", "release to make it the last of the cards in career; a card stays in its category", backlog,
			[]string{"career/P-004 kiln", "career/P-005 press", "research/P-009 glaze", "research/P-008 ash", "research/P-007 clay"}},
		{"clay", "press", "release to make it the first of the cards in research; a card stays in its category", backlog,
			[]string{"career/P-005 press", "career/P-004 kiln", "research/P-007 clay", "research/P-009 glaze", "research/P-008 ash"}},
		{"glaze", "press", "it is the first of the cards in research; a card stays in its category", backlog,
			[]string{"career/P-005 press", "career/P-004 kiln", "research/P-009 glaze", "research/P-008 ash", "research/P-007 clay"}},
		{"ash", "grant", "release to move to active; it stays in research", active,
			[]string{"career/P-006 grant", "research/P-008 ash", "research/P-004 salt"}},
		{"press", "shed", "release to move to waiting; it stays in career", waiting,
			[]string{"career/P-005 press", "personal/P-004 shed"}},
	} {
		m, root := allBoard(t, Options{}, three)
		m = update(m, tea.WindowSizeMsg{Width: 130, Height: 50})
		m = clickOn(t, m, tt.from)
		name, category := m.card().Name, m.card().Category
		x, y := point(t, m, tt.over)
		m = update(m, tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
		if m.message != tt.says {
			t.Errorf("%s over %s: %q, want %q", tt.from, tt.over, m.message, tt.says)
		}
		for column := range columns {
			for _, group := range m.categories {
				ink := m.chipInk()
				if column == tt.column && group == category {
					ink = m.ink(orange)
				}
				if got, want := m.groupHeading(column, group), bold.Foreground(ink).Render(edgeGap+group); got != want {
					t.Errorf("%s over %s: the heading of %s in column %d is %q, want %q", tt.from, tt.over, group, column, got, want)
				}
			}
		}
		m = update(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		if got := fullOrder(m, tt.column); !slices.Equal(got, tt.cards) || m.card().Name != name {
			t.Errorf("%s dropped on %s: %q with %s selected, want %q", tt.from, tt.over, got, m.card().Name, tt.cards)
		}
		if _, err := os.Stat(filepath.Join(root, category, name)); err != nil {
			t.Error(err)
		}
	}
}

// What the board says of a project has its category while all of them are shown.
func TestAllNamesTheCategoryOfAProject(t *testing.T) {
	opts := openIn("n")
	opts.Open = func(p project.Project, _ bool) (string, error) { return "opened " + p.FullName(), nil }
	m, _ := allBoard(t, opts, three)
	if m = clickOn(t, m, "kiln"); !strings.Contains(footerText(m), "career/P-004 kiln") {
		t.Errorf("the footer has %q", footerText(m))
	}
	if asked := overKeys(t, press(m, moveToKey)); !strings.HasPrefix(asked, "move career/P-004 kiln to personal?") {
		t.Errorf("m asks %q", asked)
	}
	if asked := overKeys(t, press(m, inactiveKey)); !strings.HasPrefix(asked, "make career/P-004 kiln inactive?") {
		t.Errorf("x asks %q", asked)
	}
	if after := press(m, moveRightKey); after.message != "career/P-004 kiln -> active" {
		t.Errorf("L says %q", after.message)
	}
	if after, _ := m.press(openKey); after.message != "opening career/P-004 kiln..." {
		t.Errorf("enter says %q", after.message)
	}
	// In the list the detail has it, beside the number, and under a list alone the footer does.
	m = press(m, viewKey)
	if detail := detailLines(m, 80, 20); detail[0] != "  kiln" || !strings.HasPrefix(detail[2], "  P-004 in career") {
		t.Errorf("the detail starts with %q", detail[:3])
	}
	if said := footerText(m); strings.Contains(said, "kiln") {
		t.Errorf("under the list and the detail the footer has %q", said)
	}
	if said := footerText(update(m, tea.WindowSizeMsg{Width: 100, Height: 30})); !strings.Contains(said, "\ncareer/P-004 kiln\n") {
		t.Errorf("under the list alone the footer has %q", said)
	}
	// Another tab of the session has a target of its own, of the same name.
	if tab := (session{id: "other"}).of(*m.card()); tab.target.FullName() != "career/P-004 kiln" {
		t.Errorf("its other tab is one of %q", tab.target.FullName())
	}
	m = press(m, viewKey, categoryKey, viewKey)
	if detail := detailLines(m, 80, 20); detail[0] != "  kiln" || !strings.HasPrefix(detail[2], "  P-004 in career") {
		t.Errorf("with one category up the detail starts with %q", detail[:3])
	}
}

// A move to another category in the view of all of them keeps the card in view, and selected.
func TestMoveToACategoryAmongAll(t *testing.T) {
	m, _ := allBoard(t, Options{}, three)
	m = press(clickOn(t, m, "press"), moveToKey, openKey)
	if m.message != "career/P-005 press is now personal/P-005 press" || m.card().FullName() != "personal/P-005 press" || m.count(everything) != len(three) {
		t.Errorf("%q, with %s selected of %d", m.message, m.card().FullName(), m.count(everything))
	}
	if m = press(m, inactiveKey, openKey); m.card() == nil || m.count(everything) != len(three)-1 {
		t.Errorf("%q, with %+v selected of %d", m.message, m.card(), m.count(everything))
	}
}

func TestFiltersAndSearchAreOfAllCategories(t *testing.T) {
	m, _ := allBoard(t, openIn("n", "t"), three) // kiln, grant and salt
	if m.count(idle) != 3 {
		t.Errorf("%d are idle", m.count(idle))
	}
	if m = press(m, stateKey); cards(m) != "P-004 kiln, P-004 salt, P-006 grant" {
		t.Errorf("the filter shows %q", cards(m))
	}
	m = press(m, stateKey, findKey)
	if found := typed(m, "4"); cards(found) != "P-004 kiln, P-004 salt, P-004 shed" {
		t.Errorf("4 finds %q", cards(found))
	}
	if found := typed(m, "personal/4"); cards(found) != "P-004 shed" || !strings.Contains(footerText(found), "personal/P-004 shed") {
		t.Errorf("personal/4 finds %q, and the footer has %q", cards(found), footerText(found))
	}
}

// A folder can have the name that stands for all categories. The two differ on the screen and
// in the note of what was seen last.
func TestAllIsNotTheCategoryAll(t *testing.T) {
	for _, name := range []string{"All", "all"} {
		file := filepath.Join(t.TempDir(), "category")
		opts := Options{CategoryFile: file}
		folders := []string{name + "/P-001 a", "work/P-001 b"}
		m, _ := filedBoard(t, opts, folders...)
		if got, want := categoryLine(m), "  All 2    "+name+"/ 1    work 1"; got != want {
			t.Errorf("the header has %q, want %q", got, want)
		}
		for _, want := range []struct{ up, cards string }{{name, "P-001 a"}, {"work", "P-001 b"}, {project.All, "P-001 a, P-001 b"}} {
			if m.category != want.up || cards(m) != want.cards {
				t.Errorf("%q has %q, want %q with %q", m.category, cards(m), want.up, want.cards)
			}
			if next, _ := filedBoard(t, opts, folders...); next.category != want.up || cards(next) != want.cards {
				t.Errorf("after %q the next board comes up on %q with %q", want.up, next.category, cards(next))
			}
			m = press(m, categoryKey)
		}
	}
}

// All categories are up only where there are several. A board that has no note of the one seen
// last comes up on the first.
func TestAllGoesWithTheCategories(t *testing.T) {
	file := filepath.Join(t.TempDir(), "category")
	opts := Options{CategoryFile: file}
	m, root := filedBoard(t, opts, "personal/P-001 a", "work/P-001 b")
	if m.category != "personal" {
		t.Errorf("the first board comes up on %q", m.category)
	}
	m = tap(t, m, "All 2")
	if last, err := os.ReadFile(file); string(last) != project.All || err != nil || m.category != project.All {
		t.Errorf("a tap goes to %q, and %q is kept, %v", m.category, last, err)
	}
	if err := os.Rename(filepath.Join(root, "work"), filepath.Join(t.TempDir(), "work")); err != nil {
		t.Fatal(err)
	}
	if m = reload(m); m.category != "personal" || topLine(m) != "PROJECTS 1    in personal" {
		t.Errorf("with one category left %q is up under %q", m.category, topLine(m))
	}
	for _, flat := range [][]string{{"P-001 a"}, {"work/P-001 a"}} {
		if err := os.WriteFile(file, []byte(project.All), 0o644); err != nil {
			t.Fatal(err)
		}
		if m, _ := filedBoard(t, opts, flat...); m.category == project.All || m.listsCategories() || cards(m) != "P-001 a" {
			t.Errorf("%q comes up on %q with %q", flat, m.category, cards(m))
		}
	}
	if m, _ := allBoard(t, Options{}, nil, "one", "two"); !strings.Contains(footerText(m), "no projects yet") {
		t.Errorf("without projects the footer has %q", footerText(m))
	}
}

// At every size the board keeps its size, shows the selected card under the name of its
// category, and a tap on a line of a card is one on that card.
func TestAllFitsEverySize(t *testing.T) {
	t.Parallel()
	statuses := maps.Clone(three)
	for i := range 9 {
		statuses[fmt.Sprintf("career/P-%03d more", 20+i)] = "backlog"
	}
	m, _ := allBoard(t, openIn("n", "t"), statuses)
	for _, width := range []int{24, 60, 100, 240} {
		for _, height := range []int{9, 10, 20, 24, 40} {
			m = press(update(m, tea.WindowSizeMsg{Width: width, Height: height}), firstKey)
			for range m.cards[m.column] {
				lines := strings.Split(ansi.Strip(m.render()), "\n")
				if len(lines) != height || slices.ContainsFunc(lines, func(l string) bool { return ansi.StringWidth(l) > width }) {
					t.Fatalf("%dx%d is drawn in another size:\n%s", width, height, strings.Join(lines, "\n"))
				}
				i := slices.IndexFunc(m.lanes(), func(l lane) bool { return l.column == m.column })
				l := m.lanes()[i]
				category, shown := "", false
				for y := m.headerHeight() + 1; y < m.headerHeight()+m.bodyHeight(); y++ {
					line := strings.TrimSpace(ansi.Cut(lines[y], l.x, l.x+l.width))
					for _, name := range m.categories {
						if strings.HasPrefix(line, name) {
							category = name
						}
					}
					_, card := m.at(l.x, y)
					if _, title, _ := strings.Cut(m.card().Name, " "); strings.Contains(line, title) && card == m.index() {
						shown = category == m.card().Category
						break
					}
				}
				if !shown {
					t.Fatalf("%dx%d does not show %s:\n%s", width, height, m.card().FullName(), strings.Join(lines, "\n"))
				}
				m = press(m, downKey)
			}
		}
	}
}

// The line of a heading that does not show over the topmost card leaves its room to the others.
func TestTheRoomForCardsUnderHeadings(t *testing.T) {
	cards, leads := []string{"h\na\n", "h\nb\n", "h\nc\n"}, []int{1, 1, 1}
	for _, tt := range []struct{ first, picked, height, from, to int }{
		{0, 1, 5, 0, 2}, {0, 1, 4, 1, 2}, {0, -1, 5, 0, 2}, {0, -1, 4, 0, 1}, {2, -1, 5, 1, 3}, {2, -1, 4, 2, 3}, {0, -1, 8, 0, 3},
	} {
		if from, to := window(cards, leads, tt.first, tt.picked, tt.height); from != tt.from || to != tt.to {
			t.Errorf("%+v: %d to %d", tt, from, to)
		}
	}
}

// The headings have the blue of the chip of the category that is up, in bold and with no ground,
// and the count of the cards above is faint.
func TestTheHeadingsAreBlue(t *testing.T) {
	m, _ := allBoard(t, Options{}, three)
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 50})
	column := laneOf(t, m, backlog)
	blueName := func(name string) string { return bold.Foreground(m.chipInk()).Render(edgeGap + name) }
	for _, ground := range []color.Color{color.Black, color.White} {
		m = update(m, tea.BackgroundColorMsg{Color: ground})
		text := m.renderLane(column)
		for _, name := range []string{"career", "research"} {
			if !strings.Contains(text, "\n"+blueName(name)) {
				t.Errorf("on %v the heading of %s is not blue:\n%q", ground, name, text)
			}
		}
	}
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 14})
	m.first[backlog] = 1
	_, from, _ := m.visible(column)
	line := strings.Split(m.renderLane(column), "\n")[2]
	if from == 0 || !strings.HasPrefix(line, blueName("career")) || !strings.Contains(line, m.muted().Render(fmt.Sprintf(" %d above", from))) {
		t.Errorf("with %d cards above the line is %q", from, line)
	}
}

// The heading of a category stays on screen while its cards scroll under it.
func TestAGroupKeepsItsHeadingWhileItScrolls(t *testing.T) {
	statuses := map[string]string{"research/P-001 a": "backlog"}
	for i := range 40 {
		statuses[fmt.Sprintf("career/P-%03d c", 20+i)] = "backlog"
	}
	m, _ := allBoard(t, Options{}, statuses)
	x, y := point(t, m, "career")
	column := func() lane {
		return m.lanes()[slices.IndexFunc(m.lanes(), func(l lane) bool { return l.column == backlog })]
	}
	last := m.first[backlog]
	for range 30 {
		m = update(m, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
		_, from, _ := m.visible(column())
		line := strings.Split(ansi.Strip(m.renderLane(column())), "\n")[2]
		if !strings.HasPrefix(line, "  career ") || !strings.HasSuffix(strings.TrimSpace(line), fmt.Sprintf(" %d above", from)) {
			t.Errorf("with %d cards above: %q", from, line)
		}
		last = max(last, from)
	}
	if last < 10 || !strings.Contains(ansi.Strip(m.renderLane(column())), "\n  research") {
		t.Errorf("the wheel ends at %d:\n%s", last, ansi.Strip(m.renderLane(column())))
	}
}
