package board

import (
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// filedBoard returns a loaded board over a workspace with these folders in it, each an active
// project unless its name is that of a category, and the path of the workspace. The session of a
// project has the last letter of its name.
func filedBoard(t *testing.T, opts Options, folders ...string) (model, string) {
	t.Helper()
	root := t.TempDir()
	for _, folder := range folders {
		dir := filepath.Join(root, folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(filepath.Base(folder), "P-") {
			continue
		}
		note := "---\nstatus: active\nclaude_session: " + folder[len(folder)-1:] + "\n---\n"
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(note), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(dir, "README.md"), created, created); err != nil {
			t.Fatal(err)
		}
	}
	opts.Load = func() ([]project.Project, error) { return project.Current(root) }
	opts.Categories = func() ([]string, error) { return project.Categories(root) }
	m := update(newModel(opts), tea.WindowSizeMsg{Width: 130, Height: 30})
	return reload(m), root
}

func reload(m model) model { return update(m, m.loadProjects()()) }

// cards returns the names of the cards that are on the board, sorted.
func cards(m model) string {
	var names []string
	for _, column := range m.cards {
		for _, p := range column {
			names = append(names, p.Name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// topLine returns the line of the views as text, without their counts.
func topLine(m model) string {
	return strings.TrimSpace(wideGap.ReplaceAllString(headCounts.ReplaceAllString(viewsText(m), "  "), "    "))
}

var headCounts = regexp.MustCompile("(Open|[!+*o]) [0-9]+|" + rule)

func footerText(m model) string {
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	return strings.Join(lines[len(lines)-4:], "\n")
}

func TestACategoryAtATime(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-001 c", "empty")
	for _, want := range []struct{ up, cards string }{
		{"empty", ""},
		{"personal", "P-001 a, P-002 b"},
		{"work", "P-001 c"},
		{project.All, "P-001 a, P-001 c, P-002 b"},
		{"empty", ""},
	} {
		if got := cards(m); m.category != want.up || got != want.cards {
			t.Errorf("%q has %q; want %q with %q", m.category, got, want.up, want.cards)
		}
		if m.countHere(everything) != len(strings.FieldsFunc(want.cards, func(r rune) bool { return r == ',' })) {
			t.Errorf("%s counts %d", want.up, m.countHere(everything))
		}
		if want.cards == "" && !strings.Contains(footerText(m), "no projects in empty yet") {
			t.Errorf("an empty category says %q", footerText(m))
		}
		if want.cards != "" && m.card() == nil {
			t.Errorf("%s has no card selected", want.up)
		}
		m = press(m, categoryKey)
	}
}

// f goes through the categories and F goes back, each round the ends, and neither touches the
// filter. tab and shift+tab do so with the filters, and leave the category. s has no meaning.
func TestTheKeysOfTheCategoriesAndTheFilters(t *testing.T) {
	states := map[string]sessions.OpenSession{"a": {State: "idle"}, "b": {State: "done"}, "d": {}}
	m, _ := filedBoard(t, Options{Sessions: func() (map[string]sessions.OpenSession, error) { return states, nil }},
		"personal/P-001 a", "personal/P-002 b", "side/P-001 d", "work/P-001 c")
	m = onProjects(update(m, m.loadSessions()()))
	for _, step := range []struct{ key, up string }{
		{"f", "side"}, {"f", "work"}, {"f", project.All}, {"f", "personal"},
		{"F", project.All}, {"shift+f", "work"}, {"F", "side"}, {"F", "personal"}, {"s", "personal"},
	} {
		if m = press(m, step.key); m.category != step.up || m.filter != everything || m.message != "" {
			t.Errorf("%s: %q is up with filter %d, and the board says %q", step.key, m.category, m.filter, m.message)
		}
	}
	for _, step := range []struct {
		key string
		on  filter
	}{{"tab", unread}, {"tab", idle}, {"tab", everything}, {"shift+tab", idle}, {"shift+tab", unread}, {"shift+tab", everything}} {
		if m = press(m, step.key); m.filter != step.on || m.category != "personal" {
			t.Errorf("%s: filter %d in %q, want %d", step.key, m.filter, m.category, step.on)
		}
	}
	if help := m.help(); !strings.Contains(help, "f category") || !strings.Contains(help, "tab filter") {
		t.Errorf("help %q", help)
	}
	// In a category that no filter has a project of tab does nothing, and the help line is without it,
	// unless a filter is on that tab takes off. A session without a report is in none.
	side := press(m, "f")
	if after := press(side, "tab"); after.render() != side.render() || strings.Contains(side.help(), "tab") {
		t.Errorf("without a session that a filter has, help %q, and tab goes to filter %d", side.help(), after.filter)
	}
	if list := press(side, "p"); !strings.Contains(list.help(), "tab group") {
		t.Errorf("the list from there has help %q", list.help())
	}
	for _, key := range []string{"tab", "shift+tab"} {
		if on := press(press(m, "tab"), "f"); on.filter != unread || !strings.Contains(on.help(), "tab filter") || press(on, key).filter != everything {
			t.Errorf("filter %d over a category that has none of it, help %q, and %s goes to %d", on.filter, on.help(), key, press(on, key).filter)
		}
	}
	// Without another category to go to, f does nothing, and the help line is without it.
	for _, folders := range [][]string{{"personal/P-001 a"}, {"P-001 a"}} {
		m, _ := filedBoard(t, openIn("a"), folders...)
		m = onProjects(update(m, m.loadSessions()()))
		was := m.render()
		for _, key := range []string{"f", "F", "s"} {
			if after := press(m, key); after.render() != was {
				t.Errorf("%q: %s changes the board to\n%s", folders, key, ansi.Strip(after.render()))
			}
		}
		if strings.Contains(m.help(), "category") || !strings.Contains(m.help(), "tab filter") {
			t.Errorf("%q: help %q", folders, m.help())
		}
	}
}

// Each category keeps the card that was selected in it.
func TestACategoryKeepsItsSelection(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-001 c")
	m = press(m, downKey)
	was := m.picked
	m = press(m, categoryKey)
	if m.card().Name != "P-001 c" {
		t.Errorf("in work %q is selected", m.card().Name)
	}
	if m = press(m, categoryKey, categoryKey); m.picked != was {
		t.Errorf("back in personal %q is selected, want %q", m.picked, was)
	}
}

func TestTheBoardOpensInTheCategorySeenLast(t *testing.T) {
	file := filepath.Join(t.TempDir(), "proj", "category")
	opts := Options{CategoryFile: file}
	folders := []string{"personal/P-001 a", "side/P-001 b", "work/P-001 c"}
	m, _ := filedBoard(t, opts, folders...)
	if _, err := os.Stat(file); m.category != "personal" || err != nil {
		t.Errorf("the first board comes up on %q, and the note of it: %v", m.category, err)
	}
	press(m, categoryKey, categoryKey)
	if m, _ := filedBoard(t, opts, folders...); m.category != "work" || cards(m) != "P-001 c" {
		t.Errorf("the next board comes up on %q with %q", m.category, cards(m))
	}
	if m, _ := filedBoard(t, opts, folders[:2]...); m.category != "personal" {
		t.Errorf("with that category gone, a board comes up on %q", m.category)
	}
}

// A flat workspace has no category anywhere: not on the board, not in its keys, not on disk.
func TestAFlatWorkspaceHasNoCategory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "category")
	m, _ := filedBoard(t, Options{CategoryFile: file}, "P-001 a", "P-002 b", "x_Archived/P-003 c")
	was := m.render()
	for _, key := range []string{categoryKey, backCategoryKey, moveToKey, archiveKey} {
		if m = press(m, key); m.render() != was {
			t.Errorf("%s changes the board to\n%s", key, ansi.Strip(m.render()))
		}
	}
	if _, err := os.Stat(file); err == nil || topLine(m) != "PROJECTS 2" || strings.Contains(m.help(), "category") || strings.Contains(m.help(), "move to") || strings.Contains(m.help(), "archived") {
		t.Errorf("top %q, help %q, the file: %v", topLine(m), m.help(), err)
	}
}

// While a workspace is half moved, the projects in no category have a place of their own, and the
// board says so. It follows the last of them into the category that they went to.
func TestAHalfMovedWorkspaceOnTheBoard(t *testing.T) {
	m, root := filedBoard(t, Options{}, "P-001 a", "P-002 b", "personal/P-003 c")
	if m.category != "" || categoryLine(m)+"  " != roomy("All 3  in no category 2  personal 1") || cards(m) != "P-001 a, P-002 b" {
		t.Fatalf("%q, under %q, has %q", m.category, categoryLine(m), cards(m))
	}
	if m := press(m, categoryKey); m.category != "personal" || cards(m) != "P-003 c" {
		t.Errorf("%q has %q", m.category, cards(m))
	}
	if m := press(m, moveToKey); m.aimed.to != "" || !strings.Contains(m.message, "move its folder") {
		t.Errorf("a project in no category can go to %q: %q", m.aimed.to, m.message)
	}
	for _, name := range []string{"P-002 b", "P-001 a"} {
		if err := os.Rename(filepath.Join(root, name), filepath.Join(root, "personal", name)); err != nil {
			t.Fatal(err)
		}
		m = reload(m)
	}
	if topLine(m) != "PROJECTS 3    in personal" || cards(m) != "P-001 a, P-002 b, P-003 c" || m.card().Name != "P-001 a" {
		t.Errorf("moved, %q has %q with %q selected", topLine(m), cards(m), m.card().Name)
	}
	if m = press(m, categoryKey); m.category != "personal" || m.message != "" || strings.Contains(m.help(), "category") {
		t.Errorf("with one category: %q, help %q", m.message, m.help())
	}
}

func openIn(ids ...string) Options {
	return Options{Sessions: func() (map[string]sessions.OpenSession, error) {
		open := map[string]sessions.OpenSession{}
		for _, id := range ids {
			open[id] = sessions.OpenSession{Label: "A1 - " + id, State: "idle"}
		}
		return open, nil
	}}
}

// The list has the sessions of every category, and the way from one to its card goes to the
// category of its project.
func TestTheListHasEveryCategory(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "c", "z"), "personal/P-001 a", "work/P-001 c")
	m = update(m, m.loadSessions()())
	if len(m.rows) != 3 || m.view != sessionsView || !strings.HasPrefix(topLine(m), "SESSIONS 3    PROJECTS 2") {
		t.Fatalf("%d rows in view %d under %q", len(m.rows), m.view, topLine(m))
	}
	for m.rows[m.row()].project.Name != "P-001 c" {
		m = press(m, downKey)
	}
	if detail := detailLines(m, 80, 20); !strings.HasPrefix(detail[0], "  c - P-001 in work") {
		t.Errorf("the detail starts with %q", detail[:3])
	}
	m = press(m, viewKey)
	if m.category != "work" || m.card().Name != "P-001 c" || topLine(m) != "SESSIONS 3    PROJECTS 2" {
		t.Errorf("its card is in %q, with %+v selected, under %q", m.category, m.card(), topLine(m))
	}
	if m = press(m, categoryKey, categoryKey); len(m.sessions) != 3 || m.countHere(idle) != 1 {
		t.Errorf("personal has %d sessions and %d idle cards", len(m.sessions), m.countHere(idle))
	}
}

// The counts of the projects are of every category, whichever is up, as those of the sessions are. The
// footer says how many the one that is up has of a filter, and where it has none, how many the others.
func TestTheProjectCountsAreOfEveryCategory(t *testing.T) {
	states := map[string]sessions.OpenSession{"a": {State: "idle"}, "b": {State: "idle"}, "c": {State: "done"}, "d": {State: "idle"}}
	m, _ := filedBoard(t, Options{Sessions: func() (map[string]sessions.OpenSession, error) { return states, nil }},
		"personal/P-001 a", "personal/P-002 b", "work/P-001 c", "work/P-003 e", "P-009 d")
	m = onProjects(update(m, m.loadSessions()()))
	m = update(m, tea.WindowSizeMsg{Width: 140, Height: 40})
	const line = "SESSIONS 4  ! 0  * 0  + 1  o 3  \u2502  PROJECTS 5  ! 0  * 0  + 1  o 3"
	row := func(m model) (at []int) {
		for _, c := range m.headRow().chips {
			at = append(at, c.x)
		}
		return at
	}
	same := row(m)
	for range m.stops() {
		m = press(m, categoryKey)
		for range 2 {
			if m = press(m, viewKey); viewsText(m) != line || !slices.Equal(row(m), same) {
				t.Errorf("%q in view %d: the row is %q at %v, want %q at %v", m.category, m.view, viewsText(m), row(m), line, same)
			}
		}
	}
	for m.category != "personal" {
		m = press(m, categoryKey)
	}
	// says checks what is up and how the footer names the filter.
	says := func(what string, m model, category string, f filter, shown int, words string) {
		t.Helper()
		if n := len(slices.Concat(m.cards...)); m.view != projectsView || m.category != category || m.filter != f || n != shown || (m.card() == nil) != (shown == 0) || !strings.Contains(footerText(m), "   "+words+" (tab)") {
			t.Errorf("%s: view %d, %q with filter %d and %d cards, over\n%s\nwant %q with filter %d and %d, and %q", what, m.view, m.category, m.filter, n, footerText(m), category, f, shown, words)
		}
	}
	says("tab past what the category has none of", press(m, stateKey), "personal", idle, 2, "only o idle 2 in personal")
	says("a click", onChip(m, idle), "personal", idle, 2, "only o idle 2 in personal")
	none := onChip(m, unread)
	says("a click on what others have", none, "personal", unread, 0, "only + unread: none in personal, 1 in other categories")
	says("f from there", press(none, categoryKey), "work", unread, 1, "only + unread 1 in work")
	says("f to all", press(none, categoryKey, categoryKey), project.All, unread, 1, "only + unread 1")
	says("f to no category", press(none, categoryKey, categoryKey, categoryKey), "", unread, 0, "only + unread: none here, 1 in other categories")
	low := update(onChip(m, idle), tea.WindowSizeMsg{Width: 140, Height: 9})
	if says("without a header", low, "personal", idle, 2, "only o idle 2 in personal"); strings.Count(footerText(low), "in personal") != 1 {
		t.Errorf("without a header the footer has the category twice:\n%s", footerText(low))
	}
	// From the sessions a count puts up as many projects as it says, with the selected one among them.
	list := press(m, viewKey)
	for list.rows[list.row()].project.Name != "P-002 b" {
		list = press(list, downKey)
	}
	says("a count from the sessions", onChip(list, unread), project.All, unread, 1, "only + unread 1")
	on := onChip(list, idle)
	if says("one that has the selected session", on, project.All, idle, 3, "only o idle 3"); on.card().Name != "P-002 b" {
		t.Errorf("%s is selected, want that of the session", on.card().Name)
	}
	if name := onChip(list, everything); name.category != "personal" || name.filter != everything {
		t.Errorf("a click on PROJECTS goes to %q with filter %d", name.category, name.filter)
	}
	// The filter goes with the last card of the category that is cleared, though another one has more.
	states = map[string]sessions.OpenSession{"a": {State: "blocked"}, "c": {State: "blocked"}}
	asks := onChip(update(m, m.loadSessions()()), needsYou)
	says("one that asks", asks, "personal", needsYou, 1, "only ! needs you 1 in personal")
	says("cleared", press(asks, clearKey, upKey), "personal", idle, 1, "only o idle 1 in personal")
	// Once no category has any of it, the filter gives way.
	states = map[string]sessions.OpenSession{"a": {State: "idle"}}
	if gone := update(none, none.loadSessions()()); gone.filter != everything || gone.category != "personal" || gone.card() == nil {
		t.Errorf("with nothing unread anywhere: filter %d in %q", gone.filter, gone.category)
	}
}

func TestASearchStaysInTheCategory(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "personal/P-001 shed", "work/P-001 shed plan", "work/P-002 api")
	m = typed(press(m, findKey), "shed")
	if cards(m) != "P-001 shed" {
		t.Errorf("found %q", cards(m))
	}
}

// searchLine returns the line of the footer that a search is typed in.
func searchLine(t *testing.T, m model) string {
	t.Helper()
	for line := range strings.SplitSeq(ansi.Strip(m.render()), "\n") {
		if strings.Contains(line, "search: ") {
			return strings.TrimSpace(line)
		}
	}
	t.Fatalf("the board has no search:\n%s", ansi.Strip(m.render()))
	return ""
}

// A search that finds nothing in the category that is up says how many projects the others have that
// it names, and where nothing anywhere does, only that nothing matches.
func TestASearchCountsWhatOtherCategoriesHave(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "personal/P-001 shed", "work/P-001 shed plan", "work/P-002 api", "P-003 api notes")
	for _, tt := range []struct{ category, query, want string }{
		{"personal", "api", "search: api_   no match in personal, 2 in other categories"},
		{"personal", "plan", "search: plan_   no match in personal, 1 in other categories"},
		{"personal", "roof", "search: roof_   no match"},
		{"", "shed", "search: shed_   no match here, 2 in other categories"},
		{project.All, "roof", "search: roof_   no match"},
	} {
		on := m
		for on.category != tt.category {
			on = press(on, categoryKey)
		}
		if got := searchLine(t, typed(press(on, findKey), tt.query)); got != tt.want {
			t.Errorf("in %q the footer says %q, want %q", tt.category, got, tt.want)
		}
	}
}

// The end of a query that is longer than the terminal is wide stays in the footer, with the cursor
// and with what the search found.
func TestALongSearchKeepsItsEndInView(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "personal/P-001 shed")
	m = update(m, tea.WindowSizeMsg{Width: 60, Height: 30})
	const query = "the shed at the end of the garden with the year it was bought"
	m = typed(press(m, findKey), query)
	if got, want := searchLine(t, m), "search: ..."+query[len(query)-37:]+"_   no match"; got != want || len(got) != 60 {
		t.Errorf("the footer says\n%q, want\n%q", got, want)
	}
	for _, line := range strings.Split(m.render(), "\n") {
		if ansi.StringWidth(line) > 60 {
			t.Errorf("a line is %d columns wide: %q", ansi.StringWidth(line), ansi.Strip(line))
		}
	}
	// A short one is whole.
	if got := searchLine(t, typed(press(m, escKey, findKey), "roof")); got != "search: roof_   no match" {
		t.Errorf("the footer says %q", got)
	}
}

func TestMoveToAnotherCategory(t *testing.T) {
	m, root := filedBoard(t, openIn("a"), "personal/P-001 a", "personal/P-002 b", "side/x", "work/P-007 c")
	m = onProjects(update(m, m.loadSessions()()))
	for m.card().Name != "P-001 a" {
		m = press(m, downKey)
	}
	m = press(m, moveToKey)
	if said := footerText(m); !strings.Contains(said, "move P-001 a to side?") || !strings.Contains(said, "enter move it   m another category   esc leave it") {
		t.Fatalf("it asks %q", said)
	}
	// Any other key, and a click beside the keys, leaves the project where it is.
	for what, left := range map[string]model{"esc": press(m, escKey), "another key": press(m, upKey), "a click": update(m, tea.MouseClickMsg{X: 60, Y: 20, Button: tea.MouseLeft})} {
		if left.aimed.to != "" || left.countHere(everything) != 2 {
			t.Errorf("%s leaves %+v", what, left.aimed)
		}
	}
	m = press(m, moveToKey)
	if !strings.Contains(footerText(m), "to work?") {
		t.Fatalf("it asks %q", footerText(m))
	}
	if m = press(m, openKey); m.message != "personal/P-001 a is now work/P-008 a; its open session still has the old folder" {
		t.Errorf("it says %q", m.message)
	}
	if _, err := os.Stat(filepath.Join(root, "work", "P-008 a", "README.md")); err != nil {
		t.Error(err)
	}
	if m.category != "personal" || cards(m) != "P-002 b" || m.card().Name != "P-002 b" {
		t.Errorf("%s has %q", m.category, cards(m))
	}
	// The board reads the folders again, and has the same.
	if m = reload(m); m.category != "personal" || cards(m) != "P-002 b" {
		t.Errorf("read again, %s has %q", m.category, cards(m))
	}
	m = press(press(m, categoryKey, categoryKey), moveToKey, moveToKey, moveToKey)
	if !strings.Contains(footerText(m), "to personal?") {
		t.Errorf("round the categories it asks %q", footerText(m))
	}
}

// The board never moves a card but the one that it asked about.
func TestAMoveIsOfTheCardThatWasAskedAbout(t *testing.T) {
	m, root := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-007 c")
	m = press(m, moveToKey)
	asked := m.card().Name
	if err := os.RemoveAll(filepath.Join(root, "personal", asked)); err != nil {
		t.Fatal(err)
	}
	m = reload(m)
	if said := overKeys(t, m); strings.Contains(said, "move ") {
		t.Errorf("with %s gone the board asks %q", asked, said)
	}
	m = press(m, openKey)
	if !strings.Contains(m.message, "nothing was moved") || m.countHere(everything) != 1 {
		t.Errorf("%q, and %q is left", m.message, cards(m))
	}
}

// overKeys returns what the footer says over the keys as one line of text, however many lines
// it takes, and fails the test when the board is not drawn in its size.
func overKeys(t *testing.T, m model) string {
	t.Helper()
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if len(lines) != m.height || slices.ContainsFunc(lines, func(l string) bool { return ansi.StringWidth(l) > m.width }) {
		t.Fatalf("%dx%d is drawn in another size:\n%s", m.width, m.height, strings.Join(lines, "\n"))
	}
	said := lines[m.headerHeight()+m.bodyHeight()+1 : len(lines)-2]
	return strings.Join(strings.Fields(strings.Join(said, " ")), " ")
}

// What enter will do stays on screen, whatever goes wrong meanwhile, and what went wrong is
// shown once the question is answered.
func TestAnErrorDoesNotHideAQuestion(t *testing.T) {
	const unread = "no folder that this board can read, "
	faults := map[string]func(model) model{
		"a load": func(m model) model {
			return update(m, projectsMsg{projects: m.all, categories: m.categories, edits: m.edits, err: errors.New(strings.Repeat(unread, 9))})
		},
		"an opening": func(m model) model { return update(m, openedMsg{err: errors.New(strings.Repeat(unread, 9))}) },
	}
	for what, fail := range faults {
		for key, asks := range map[string]string{moveToKey: "move P-002 b to side?", archiveKey: "archive P-002 b?"} {
			m, _ := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "side")
			m = fail(press(m, key))
			if said := overKeys(t, m); !strings.HasPrefix(said, asks) || strings.Contains(said, unread) {
				t.Errorf("%s that failed: the board asks %q, want %q", what, said, asks)
			}
			click := tea.MouseClickMsg{X: 60, Y: 20, Button: tea.MouseLeft}
			for how, left := range map[string]model{"esc": press(m, escKey), "a click": update(m, click)} {
				if said := overKeys(t, left); !strings.HasPrefix(said, unread) {
					t.Errorf("%s that failed: after %s the board says %q", what, how, said)
				}
			}
			if said := overKeys(t, press(m, escKey, upKey)); strings.Contains(said, unread) {
				t.Errorf("%s that failed: a key later the board still says %q", what, said)
			}
		}
	}
}

// The folder of a project moves away under a session that is open in it, so the question says
// that one is, for as long as it is. It does not keep the user from the move.
func TestAQuestionTellsOfAnOpenSession(t *testing.T) {
	const warning = " Its session is open: close it first."
	for key, want := range map[string]struct{ asks, does, moved string }{
		moveToKey:  {"move P-001 a to side?", " It gets the next number there.", "side/P-001 a"},
		archiveKey: {"archive P-001 a?", " Its folder goes to x_Archived, and it leaves the board.", "personal/x_Archived/P-001 a"},
	} {
		m, root := filedBoard(t, openIn("a"), "personal/P-001 a", "side")
		m = press(onProjects(update(m, m.loadSessions()())), key)
		if said := overKeys(t, m); said != want.asks+warning+want.does {
			t.Errorf("with its session open it asks %q", said)
		}
		if said := overKeys(t, update(m, sessionsMsg{})); said != want.asks+want.does {
			t.Errorf("with its session closed meanwhile it asks %q", said)
		}
		press(m, openKey)
		if _, err := os.Stat(filepath.Join(root, want.moved)); err != nil {
			t.Error(err)
		}
	}
}

// In a narrow terminal the question goes on in the next line. A title has a line's length of
// it at most, and what the move does comes last, so that is what is cut off.
func TestAQuestionFitsANarrowTerminal(t *testing.T) {
	const long = "P-001 a shed for the garden with two doors and a green roof a"
	for _, tt := range []struct {
		title         string
		width, height int
		want          string
	}{
		{"P-001 a", 60, 30, "move P-001 a to side projects? Its session is open: close it first. It gets the next number there."},
		{"P-001 a", 40, 30, "move P-001 a to side projects? Its session is open: close it first. It gets the next number there."},
		{long, 80, 30, "move " + long + " to side projects? Its session is open: close it first. It gets the next number there."},
		{long, 60, 30, "move P-001 a shed for the garden with two doors and a green ro... to side projects? Its session is open: close it first. It gets the next number there."},
		{long, 40, 30, "move P-001 a shed for the garden with two ... to side projects? Its session is open: close it first. It gets the next number there."},
		{long, 40, 11, "move P-001 a shed for the garden with two ... to side projects? Its session is open: close it first. It gets the nex..."},
		{"P-001 a", 80, 8, "move P-001 a to side projects? Its session is open: close it first. It gets t..."},
	} {
		m, _ := filedBoard(t, openIn("a"), "personal/"+tt.title, "side projects")
		m = update(onProjects(update(m, m.loadSessions()())), tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		if said := overKeys(t, press(m, moveToKey)); said != tt.want {
			t.Errorf("%dx%d: it asks\n%q, want\n%q", tt.width, tt.height, said, tt.want)
		}
	}
	// At every size the board keeps its size, and shows the project and that its session is open.
	m, _ := filedBoard(t, openIn("a"), "personal/"+long, "side projects")
	m = press(onProjects(update(m, m.loadSessions()())), moveToKey)
	for width := 40; width <= 140; width += 7 {
		for height := 10; height <= 40; height += 3 {
			m = update(m, tea.WindowSizeMsg{Width: width, Height: height})
			if said := overKeys(t, m); !strings.HasPrefix(said, "move P-001 a shed") || height > 10 && !strings.Contains(said, "to side projects? Its session is open: close it first.") {
				t.Errorf("%dx%d: it asks %q", width, height, said)
			}
		}
	}
}

// The folder that v0.2.0 documents for the archived projects is named beside the selection, for as long
// as it is there, and covers neither that nor a project.
func TestAnOldArchiveIsNamed(t *testing.T) {
	m, root := filedBoard(t, Options{}, "personal/P-001 a", "personal/x_inActive/P-002 b")
	m = update(m, tea.WindowSizeMsg{Width: 200, Height: 30})
	const say = "rex-proj does not read personal/x_inActive: rename it to x_Archived"
	if said := footerText(m); !strings.Contains(said, say) || m.failed || cards(m) != "P-001 a" {
		t.Errorf("the footer has %q, and the board %q", said, cards(m))
	}
	if said := footerText(reload(m)); !strings.Contains(said, say) {
		t.Errorf("at the next look the footer has %q", said)
	}
	if err := os.Rename(filepath.Join(root, "personal", "x_inActive"), filepath.Join(root, "personal", "x_Archived")); err != nil {
		t.Fatal(err)
	}
	if said := footerText(reload(m)); strings.Contains(said, "x_inActive") {
		t.Errorf("once it is renamed the footer has %q", said)
	}
}

func TestArchive(t *testing.T) {
	m, root := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b")
	if !strings.Contains(m.help(), "x archive") {
		t.Errorf("help %q", m.help())
	}
	name := m.card().Name
	m = press(m, archiveKey)
	if said := footerText(m); !strings.Contains(said, "archive "+name+"?") || !strings.Contains(said, "enter archive it   esc leave it") {
		t.Fatalf("it asks %q", said)
	}
	if left := press(m, escKey); left.count(everything) != 2 || left.aimed.key != "" {
		t.Errorf("esc leaves %+v", left.aimed)
	}
	m = press(m, openKey)
	if _, err := os.Stat(filepath.Join(root, "personal", "x_Archived", name)); err != nil || m.message != "personal/"+name+" is archived now; the CLI command \"proj unarchive NAME\" brings it back" {
		t.Errorf("%q, %v", m.message, err)
	}
	if m.count(everything) != 1 || m.card() == nil || m.card().Name == name || cards(reload(m)) != cards(m) {
		t.Errorf("the board has %q", cards(m))
	}
}

// linkedBoard returns the projects view of a board whose one project is a link in personal
// with this target, beside the folder shed. The category disk is a link to a folder elsewhere.
func linkedBoard(t *testing.T, target string, folders ...string) (model, string) {
	t.Helper()
	m, root := filedBoard(t, Options{}, append(folders, "personal/shed", "../code/shed", "../away/deep/er")...)
	for link, to := range map[string]string{"personal/P-001 a": target, "disk": "../away/deep/er"} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	m = onProjects(reload(m))
	if m.card() == nil || m.card().Name != "P-001 a" {
		t.Fatalf("the board has %q", cards(m))
	}
	return m, root
}

// A project that cannot move is refused at the key, in the words of the store, and nothing is
// asked about it.
func TestALinkIsRefusedWithoutAQuestion(t *testing.T) {
	for _, tt := range []struct{ key, target, want string }{
		{archiveKey, "../../code/shed", "personal/P-001 a is a link; move it by hand"},
		{moveToKey, "shed", "personal/P-001 a is a link that would not lead to its folder from there; move it by hand"},
	} {
		m, root := linkedBoard(t, tt.target, "work")
		m = press(m, tt.key)
		if m.message != tt.want || !m.failed || m.aimed != (aim{}) {
			t.Errorf("%s: it says %q and asks about %+v, want %q", tt.key, m.message, m.aimed, tt.want)
		}
		if said := overKeys(t, m); said != tt.want {
			t.Errorf("%s: the footer says %q, want %q", tt.key, said, tt.want)
		}
		if _, err := os.Lstat(filepath.Join(root, "personal", "P-001 a")); err != nil {
			t.Error(err)
		}
	}
}

// A link that leads to its folder from some of the categories is asked about for those alone.
func TestALinkIsOfferedTheCategoriesThatKeepIt(t *testing.T) {
	m, root := linkedBoard(t, "../../code/shed", "side", "work")
	for _, to := range []string{"side", "work", "side"} {
		if m = press(m, moveToKey); !strings.HasPrefix(overKeys(t, m), "move P-001 a to "+to+"?") {
			t.Fatalf("it asks %q, want %s", overKeys(t, m), to)
		}
	}
	m = press(m, openKey)
	if _, err := os.Stat(filepath.Join(root, "side", "P-001 a")); err != nil || m.failed {
		t.Errorf("it says %q, %v", m.message, err)
	}
}

// When the only card of a column leaves the category, the first column that has one gets the
// selection, so that the next key has a card to act on.
func TestAColumnThatAMoveEmptiesGivesTheSelectionAway(t *testing.T) {
	for _, key := range []string{moveToKey, archiveKey} {
		m, _ := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "personal/P-003 c", "side")
		m = press(m, moveRightKey)
		if m.column != waiting || len(m.cards[waiting]) != 1 {
			t.Fatalf("column %d is up, and the cards are %v", m.column, m.cards)
		}
		m = press(m, key, openKey)
		if m.column != active || m.card() == nil || m.card().Name != "P-002 b" {
			t.Errorf("%s: %q is selected in column %d", key, m.picked, m.column)
		}
		if again := reload(m); again.picked != m.picked || again.column != m.column {
			t.Errorf("%s: read again, %q is selected in column %d", key, again.picked, again.column)
		}
		// The last cards of the category leave none to select.
		if m = press(m, key, openKey, key, openKey); m.card() != nil || m.countHere(everything) != 0 || m.failed {
			t.Errorf("%s: %q is left, and the board says %q", key, cards(m), m.message)
		}
	}
}

// The first line names the category that is up only over the projects, and there only where no line
// of the categories does. The sessions are of every category.
func TestTheFirstLineTellsACategoryThatNoOtherLineTells(t *testing.T) {
	for _, tt := range []struct {
		folders      []string
		alone, cards string
	}{
		{[]string{"P-001 a", "P-002 b"}, "PROJECTS 2", "PROJECTS 2"},
		{[]string{"personal/P-001 a"}, "PROJECTS 1    in personal", "PROJECTS 1    in personal"},
		{[]string{"personal/P-001 a", "work"}, "PROJECTS 1", "PROJECTS 1"},
		{[]string{"P-001 a", "personal"}, "PROJECTS 1", "PROJECTS 1"},
	} {
		alone, _ := filedBoard(t, Options{}, tt.folders...)
		if got := topLine(alone); got != tt.alone {
			t.Errorf("%q without sessions: %q, want %q", tt.folders, got, tt.alone)
		}
		m, _ := filedBoard(t, openIn("a"), tt.folders...)
		m = update(m, m.loadSessions()())
		for view, want := range map[view]string{sessionsView: fmt.Sprintf("SESSIONS 1    PROJECTS %d", m.count(everything)), projectsView: "SESSIONS 1    " + tt.cards} {
			m.show(view)
			if got := topLine(m); got != want {
				t.Errorf("%q in view %d: %q, want %q", tt.folders, view, got, want)
			}
		}
	}
}

// The category is named at every height of the terminal, and leaves the filters their room.
func TestTheCategoryIsNamedAtEveryHeight(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "b"), "personal/P-001 a", "personal/P-002 b", "work/P-007 c")
	m = onProjects(update(m, m.loadSessions()()))
	for height := 8; height <= 40; height++ {
		m = update(m, tea.WindowSizeMsg{Width: 60, Height: height})
		text := ansi.Strip(m.render())
		if !strings.Contains(text, " in personal") && !strings.Contains(text, " personal 2 ") {
			t.Errorf("at height %d the board does not name the category:\n%s", height, text)
		}
		if lines := strings.Count(text, "\n") + 1; lines != height {
			t.Errorf("at height %d the board has %d lines", height, lines)
		}
	}
}

// categoryLine returns the line of the header with the categories as text.
func categoryLine(m model) string {
	return strings.TrimRight(ansi.Strip(strings.Split(m.render(), "\n")[categoryRow]), " ")
}

func TestTheHeaderListsTheCategories(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "b"), "career/P-001 a", "career/x_Archived/P-002 b", "empty", "side projects/P-001 c", "side projects/P-002 d", "P-009 e")
	m = onProjects(update(m, m.loadSessions()()))
	want := strings.TrimRight(roomy("All 4  in no category 1  career 1  empty 0  side projects 2"), " ")
	counts := map[string]string{"All": " 4", "in no category": " 1", "career": " 1", "empty": " 0", "side projects": " 2"}
	for _, up := range []string{"in no category", "career", "empty", "side projects", "All", "in no category"} {
		if got := categoryLine(m); got != want {
			t.Errorf("with %s up the header has %q, want %q", up, got, want)
		}
		line, lit := strings.Split(m.header(), "\n")[categoryRow], normal.Foreground(m.ink(paper)).Background(m.deepGround())
		for name, count := range counts {
			if strings.Contains(line, lit.Render(name+count)) != (name == up) {
				t.Errorf("with %s up, %s is not drawn so in\n%q", up, name, line)
			}
		}
		m = press(m, categoryKey)
	}
	// The list of the sessions is of every category, and its header is without them.
	if m = press(m, viewKey); strings.Contains(ansi.Strip(m.header()), "career 1") {
		t.Errorf("over the list of sessions:\n%s", ansi.Strip(m.header()))
	}
}

// The headings of the categories have a color that no state has, on a terminal with fewer
// colors too.
func TestTheChipHasAColorThatNoStateHas(t *testing.T) {
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	lipgloss.Writer.Profile = 3 // that of 16 colors, which the ones with more follow
	for _, tt := range []struct {
		profile     string
		dark, light color.Color
	}{
		{"ANSI", ansi.BrightCyan, ansi.Cyan},
		{"ANSI256", ansi.IndexedColor(69), ansi.IndexedColor(25)},
		{"TrueColor", blue.dark, blue.light},
	} {
		profile := lipgloss.Writer.Profile
		if profile.String() != tt.profile {
			t.Fatalf("the profile is %s, want %s", profile, tt.profile)
		}
		for ground, want := range map[color.Color]color.Color{color.Black: tt.dark, color.White: tt.light} {
			m := model{background: ground}
			if got := profile.Convert(m.chipInk()); got != want {
				t.Errorf("with %s on %v the chip is %v, want %v", profile, ground, got, want)
			}
			for word, s := range states {
				if profile.Convert(m.ink(s.hue)) == want {
					t.Errorf("with %s on %v the state %q has the color of the chip", profile, ground, word)
				}
			}
		}
		lipgloss.Writer.Profile++
	}
}

// Where the categories do not fit, all of them at once and the one that is up show, and those at
// the end go first and are counted there.
func TestTheHeaderCountsTheCategoriesThatDoNotFit(t *testing.T) {
	t.Parallel()
	m, _ := filedBoard(t, openIn("a", "b"), "career/P-001 a", "learning/P-001 b", "personal/P-001 c", "research/P-001 d", "side projects/P-001 e")
	m = onProjects(update(m, m.loadSessions()()))
	for _, want := range []struct {
		width int
		up    string
		line  string
	}{
		{71, "career", " All 5  career 1  learning 1  personal 1  research 1  side projects 1"},
		{70, "career", " All 5  career 1  learning 1  personal 1  research 1  1 more >"},
		{63, "career", " All 5  career 1  learning 1  personal 1  2 more >"},
		{70, "side projects", " All 5  career 1  learning 1  personal 1  side projects 1  1 more >"},
		{68, "side projects", " All 5  career 1  learning 1  side projects 1  2 more >"},
		{35, "personal", " All 5  personal 1  4 more >"},
		{29, "personal", " All 5  personal 1"},
		{19, "personal", " personal 1"},
		{11, "side projects", " side p..."},
	} {
		for m.category != want.up {
			m = press(m, categoryKey)
		}
		m = update(m, tea.WindowSizeMsg{Width: want.width, Height: 30})
		if got := categoryLine(m); got != " "+want.line {
			t.Errorf("%d columns with %s up: %q, want %q", want.width, want.up, got, want.line)
		}
	}
	// At every size and in every category the board keeps its size and shows which one is up.
	for range m.stops() {
		for width := 20; width <= 140; width += 3 {
			for _, height := range []int{12, 23, 24, 40} {
				m = update(m, tea.WindowSizeMsg{Width: width, Height: height})
				lines := strings.Split(ansi.Strip(m.render()), "\n")
				if len(lines) != height || slices.ContainsFunc(lines, func(l string) bool { return ansi.StringWidth(l) > width }) {
					t.Fatalf("%dx%d is drawn in another size:\n%s", width, height, strings.Join(lines, "\n"))
				}
				if height >= minHeight && !strings.Contains(categoryLine(m), categoryLabel(m.category)) {
					t.Errorf("%dx%d does not show %s: %q", width, height, m.category, categoryLine(m))
				}
			}
		}
		m = press(m, categoryKey)
	}
}

// tap clicks on the first place of the header that has a text, and lets go there.
func tap(t *testing.T, m model, text string) model {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(m.header()), "\n") {
		if before, _, found := strings.Cut(line, text); found {
			at := tea.MouseClickMsg{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
			return update(update(m, at), tea.MouseReleaseMsg(at))
		}
	}
	t.Fatalf("no %q in the header\n%s", text, ansi.Strip(m.header()))
	return m
}

// A tap on the name of a category goes to it, and one on the count of those that have no room
// goes to the first of them. It does so wherever the header has the categories.
func TestATapGoesToACategory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "category")
	opts := openIn("a", "b")
	opts.CategoryFile = file
	m, _ := filedBoard(t, opts, "career/P-001 a", "learning/P-001 b", "personal/P-001 c", "research/P-001 d", "side projects/P-001 e")
	m = onProjects(update(m, m.loadSessions()()))
	for _, tt := range []struct {
		width, height int
		text, up      string
	}{
		{130, 30, "personal", "personal"},
		{130, 30, "learning 1", "learning"},
		{130, 24, "side projects", "side projects"},
		{40, 30, "4 more >", "career"},
		{40, 30, "3 more >", "personal"},
		{150, 20, "career", "career"},
		{62, 20, "more >", "learning"},
		{130, 30, "research", "research"},
	} {
		m = update(m, tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		m = tap(t, m, tt.text)
		last, err := os.ReadFile(file)
		if m.category != tt.up || m.card() == nil || m.card().Category != tt.up || string(last) != tt.up {
			t.Fatalf("%dx%d: a tap on %q goes to %q with %+v selected, and %q is kept, %v", tt.width, tt.height, tt.text, m.category, m.card(), last, err)
		}
	}
	// The room beside the names is none of them, and the filters on the line stay in reach.
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 30})
	if left := update(m, tea.MouseClickMsg{X: len(categoryLine(m)) + pillPad + 1, Y: categoryRow, Button: tea.MouseLeft}); left.category != "research" {
		t.Errorf("a tap beside the names goes to %q", left.category)
	}
	m = update(press(m, categoryKey, categoryKey, categoryKey), tea.WindowSizeMsg{Width: 110, Height: 20})
	if m = onChip(m, idle); m.filter != idle || m.category != "career" {
		t.Errorf("a tap on a filter sets %d in %q", m.filter, m.category)
	}
}

// A low terminal has the categories on the line of the filters, as far as the view that is up leaves
// room.
func TestALowTerminalListsTheCategories(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "b"), "career/P-001 a", "learning/P-001 b", "personal/P-001 c")
	m = onProjects(update(m, m.loadSessions()()))
	m = press(m, categoryKey)
	for width, want := range map[int]string{
		120: " SESSIONS 2    ! 0  * 0  + 0  o 2      \u2502  PROJECTS 3    ! 0  * 0  + 0  o 2        All 3  career 1  learning 1  1 more > ",
		76:  " SESSIONS 2   \u2502  PROJECTS 3   ! 0  * 0  + 0  o 2          All 3  learning 1 ",
		64:  " PROJECTS 3   ! 0  * 0  + 0  o 2    All 3  learning 1  2 more > ",
		50:  " PROJECTS 3   ! 0  * 0  + 0  o 2       in learning",
		40:  " PROJECTS 3   ! 0  * 0  + 0  o 2  in ...",
	} {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 20})
		if got, _, _ := strings.Cut(ansi.Strip(m.render()), "\n"); got != want {
			t.Errorf("%d columns: %q, want %q", width, got, want)
		}
	}
}

// With one category, or none, the header has no list of them, and no line more for one.
func TestOneCategoryIsNoList(t *testing.T) {
	for _, folders := range [][]string{{"personal/P-001 a"}, {"P-001 a"}} {
		m, _ := filedBoard(t, Options{}, folders...)
		if under := strings.Split(ansi.Strip(m.render()), "\n")[3]; !strings.HasPrefix(under, "  UNSORTED 0     BACKLOG ") || m.headerHeight() != 3 {
			t.Errorf("%q has %q under the filters and a header of %d", folders, under, m.headerHeight())
		}
	}
}

// Boards that go to another category at one moment leave the name of one of them, and never a
// mix of two or a part of one.
func TestBoardsAtOnceWriteACategoryWhole(t *testing.T) {
	file := filepath.Join(t.TempDir(), "category")
	names := []string{"side", "work", "personal"}
	var boards sync.WaitGroup
	for _, name := range names {
		boards.Go(func() {
			m := newModel(Options{CategoryFile: file})
			for range 500 {
				m.showCategory(name)
			}
		})
	}
	over := make(chan struct{})
	go func() { boards.Wait(); close(over) }()
	for reading := true; reading; {
		select {
		case <-over:
			reading = false
		default:
		}
		if got, err := os.ReadFile(file); err == nil && !slices.Contains(names, string(got)) {
			t.Errorf("the file has %q", got)
			break
		}
	}
	<-over
	if left, err := os.ReadDir(filepath.Dir(file)); err != nil || len(left) != 1 {
		t.Errorf("the folder has %v, %v; want the file alone", left, err)
	}
}
