package board

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

// filedBoard returns a loaded board over a workspace with these folders in its projects folder,
// each an active project unless its name is that of a category, and that folder. The session
// of a project has the last letter of its name.
func filedBoard(t *testing.T, opts Options, folders ...string) (model, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "01 Projects")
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

// topLine returns the first line of the board as text.
func topLine(m model) string {
	line, _, _ := strings.Cut(ansi.Strip(m.render()), "\n")
	return strings.TrimSpace(line)
}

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
		if m.count(everything) != len(strings.FieldsFunc(want.cards, func(r rune) bool { return r == ',' })) {
			t.Errorf("%s counts %d", want.up, m.count(everything))
		}
		if want.cards == "" && !strings.Contains(footerText(m), "no projects in empty yet") {
			t.Errorf("an empty category says %q", footerText(m))
		}
		if want.cards != "" && m.card() == nil {
			t.Errorf("%s has no card selected", want.up)
		}
		m = press(m, tabKey)
	}
}

// tab goes through the categories and shift+tab goes back, each round the ends, and neither
// touches the filter. That has a key of its own, and s has no meaning.
func TestTabGoesThroughTheCategories(t *testing.T) {
	m, _ := filedBoard(t, openIn("a"), "personal/P-001 a", "side", "work/P-001 c")
	m = onProjects(update(m, m.loadSessions()()))
	for _, step := range []struct{ key, up string }{
		{"tab", "side"}, {"tab", "work"}, {"tab", project.All}, {"tab", "personal"},
		{"shift+tab", project.All}, {"shift+tab", "work"}, {"shift+tab", "side"}, {"shift+tab", "personal"}, {"s", "personal"},
	} {
		if m = press(m, step.key); m.category != step.up || m.filter != everything || m.message != "" {
			t.Errorf("%s: %q is up with filter %d, and the board says %q", step.key, m.category, m.filter, m.message)
		}
	}
	for _, want := range []filter{open, everything} {
		if m = press(m, "f"); m.filter != want || m.category != "personal" {
			t.Errorf("f: filter %d in %q, want %d", m.filter, m.category, want)
		}
	}
	// Without another category to go to, tab does nothing, and the help line is without it.
	for _, folders := range [][]string{{"personal/P-001 a"}, {"P-001 a"}} {
		m, _ := filedBoard(t, openIn("a"), folders...)
		m = onProjects(update(m, m.loadSessions()()))
		was := m.render()
		for _, key := range []string{"tab", "shift+tab", "s"} {
			if after := press(m, key); after.render() != was {
				t.Errorf("%q: %s changes the board to\n%s", folders, key, ansi.Strip(after.render()))
			}
		}
		if strings.Contains(m.help(), "tab") || !strings.Contains(m.help(), "f filter") {
			t.Errorf("%q: help %q", folders, m.help())
		}
	}
}

// Each category keeps the card that was selected in it.
func TestACategoryKeepsItsSelection(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-001 c")
	m = press(m, downKey)
	was := m.picked
	m = press(m, tabKey)
	if m.card().Name != "P-001 c" {
		t.Errorf("in work %q is selected", m.card().Name)
	}
	if m = press(m, tabKey, tabKey); m.picked != was {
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
	press(m, tabKey, tabKey)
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
	m, _ := filedBoard(t, Options{CategoryFile: file}, "P-001 a", "P-002 b", "x_inActive/P-003 c")
	was := m.render()
	for _, key := range []string{tabKey, moveToKey, inactiveKey} {
		if m = press(m, key); m.render() != was {
			t.Errorf("%s changes the board to\n%s", key, ansi.Strip(m.render()))
		}
	}
	if _, err := os.Stat(file); err == nil || topLine(m) != "PROJECTS" || strings.Contains(m.help(), "category") || strings.Contains(m.help(), "move to") || strings.Contains(m.help(), "inactive") {
		t.Errorf("top %q, help %q, the file: %v", topLine(m), m.help(), err)
	}
}

// While a workspace is half moved, the projects in no category have a place of their own, and the
// board says so. It follows the last of them into the category that they went to.
func TestAHalfMovedWorkspaceOnTheBoard(t *testing.T) {
	m, root := filedBoard(t, Options{}, "P-001 a", "P-002 b", "personal/P-003 c")
	if m.category != "" || categoryLine(m) != " All 3   in no category 2   personal 1" || cards(m) != "P-001 a, P-002 b" {
		t.Fatalf("%q, under %q, has %q", m.category, categoryLine(m), cards(m))
	}
	if m := press(m, tabKey); m.category != "personal" || cards(m) != "P-003 c" {
		t.Errorf("%q has %q", m.category, cards(m))
	}
	if m := press(m, moveToKey); m.aimed.to != "" || !strings.Contains(m.message, "drag its folder") {
		t.Errorf("a project in no category can go to %q: %q", m.aimed.to, m.message)
	}
	for _, name := range []string{"P-002 b", "P-001 a"} {
		if err := os.Rename(filepath.Join(root, name), filepath.Join(root, "personal", name)); err != nil {
			t.Fatal(err)
		}
		m = reload(m)
	}
	if topLine(m) != "PROJECTS in personal" || cards(m) != "P-001 a, P-002 b, P-003 c" || m.card().Name != "P-001 a" {
		t.Errorf("moved, %q has %q with %q selected", topLine(m), cards(m), m.card().Name)
	}
	if m = press(m, tabKey); m.category != "personal" || m.message != "" || strings.Contains(m.help(), "category") {
		t.Errorf("with one category: %q, help %q", m.message, m.help())
	}
}

func openIn(ids ...string) Options {
	return Options{Sessions: func() (map[string]rex.OpenSession, error) {
		open := map[string]rex.OpenSession{}
		for _, id := range ids {
			open[id] = rex.OpenSession{Label: "A1 - " + id, State: "idle"}
		}
		return open, nil
	}}
}

// The list has the sessions of every category, and the way from one to its card goes to the
// category of its project.
func TestTheListHasEveryCategory(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "c", "z"), "personal/P-001 a", "work/P-001 c")
	m = update(m, m.loadSessions()())
	if len(m.rows) != 3 || m.view != sessionsView || !strings.HasPrefix(topLine(m), "SESSIONS 3   PROJECTS 1 in personal") {
		t.Fatalf("%d rows in view %d under %q", len(m.rows), m.view, topLine(m))
	}
	for m.rows[m.row()].project.Name != "P-001 c" {
		m = press(m, downKey)
	}
	if !strings.Contains(footerText(m), "c in work") {
		t.Errorf("the footer says %q", footerText(m))
	}
	m = press(m, viewKey)
	if m.category != "work" || m.card().Name != "P-001 c" || topLine(m) != "SESSIONS 3   PROJECTS 1" {
		t.Errorf("its card is in %q, with %+v selected, under %q", m.category, m.card(), topLine(m))
	}
	if m = press(m, tabKey, tabKey); len(m.sessions) != 3 || m.count(open) != 1 {
		t.Errorf("personal has %d sessions and %d open cards", len(m.sessions), m.count(open))
	}
}

func TestASearchStaysInTheCategory(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "personal/P-001 shed", "work/P-001 shed plan", "work/P-002 api")
	m = typed(press(m, findKey), "shed")
	if cards(m) != "P-001 shed" {
		t.Errorf("found %q", cards(m))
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
		if left.aimed.to != "" || left.count(everything) != 2 {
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
	m = press(press(m, tabKey, tabKey), moveToKey, moveToKey, moveToKey)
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
	if !strings.Contains(m.message, "nothing was moved") || m.count(everything) != 1 {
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
// told once the question is answered.
func TestAnErrorDoesNotHideAQuestion(t *testing.T) {
	const unread = "no folder that this board can read, "
	faults := map[string]func(model) model{
		"a load": func(m model) model {
			return update(m, projectsMsg{projects: m.all, categories: m.categories, edits: m.edits, err: errors.New(strings.Repeat(unread, 9))})
		},
		"an opening": func(m model) model { return update(m, openedMsg{err: errors.New(strings.Repeat(unread, 9))}) },
	}
	for what, fail := range faults {
		for key, asks := range map[string]string{moveToKey: "move P-002 b to side?", inactiveKey: "make P-002 b inactive?"} {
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
		moveToKey:   {"move P-001 a to side?", " It gets the next number there.", "side/P-001 a"},
		inactiveKey: {"make P-001 a inactive?", " Its folder goes to x_inActive, and it leaves the board.", "personal/x_inActive/P-001 a"},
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
		{long, 40, 30, "move P-001 a shed for the garden with two ... to side projects? Its session is open: close it first. It gets the nex..."},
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

func TestMakeInactive(t *testing.T) {
	m, root := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b")
	if !strings.Contains(m.help(), "x inactive") {
		t.Errorf("help %q", m.help())
	}
	name := m.card().Name
	m = press(m, inactiveKey)
	if said := footerText(m); !strings.Contains(said, "make "+name+" inactive?") || !strings.Contains(said, "enter make it inactive   esc leave it") {
		t.Fatalf("it asks %q", said)
	}
	if left := press(m, escKey); left.count(everything) != 2 || left.aimed.key != "" {
		t.Errorf("esc leaves %+v", left.aimed)
	}
	m = press(m, openKey)
	if _, err := os.Stat(filepath.Join(root, "personal", "x_inActive", name)); err != nil || m.message != "personal/"+name+" is inactive now; \"proj open\" still finds it" {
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
		{inactiveKey, "../../code/shed", "personal/P-001 a is a link; move it by hand"},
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
	for _, key := range []string{moveToKey, inactiveKey} {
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
		if m = press(m, key, openKey, key, openKey); m.card() != nil || m.count(everything) != 0 || m.failed {
			t.Errorf("%s: %q is left, and the board says %q", key, cards(m), m.message)
		}
	}
}

// The first line tells the category that is up only where no line of the categories does.
func TestTheFirstLineTellsACategoryThatNoOtherLineTells(t *testing.T) {
	for _, tt := range []struct {
		folders            []string
		alone, cards, list string
	}{
		{[]string{"P-001 a", "P-002 b"}, "PROJECTS", "PROJECTS 2", "PROJECTS 2"},
		{[]string{"personal/P-001 a"}, "PROJECTS in personal", "PROJECTS 1 in personal", "PROJECTS 1 in personal"},
		{[]string{"personal/P-001 a", "work"}, "PROJECTS", "PROJECTS 1", "PROJECTS 1 in personal"},
		{[]string{"P-001 a", "personal"}, "PROJECTS", "PROJECTS 1", "PROJECTS 1 in no category"},
	} {
		alone, _ := filedBoard(t, Options{}, tt.folders...)
		if got := topLine(alone); got != tt.alone {
			t.Errorf("%q without sessions: %q, want %q", tt.folders, got, tt.alone)
		}
		m, _ := filedBoard(t, openIn("a"), tt.folders...)
		m = update(m, m.loadSessions()())
		for view, want := range map[view]string{sessionsView: tt.list, projectsView: tt.cards} {
			m.show(view)
			if got := topLine(m); got != "SESSIONS 1   "+want {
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
		if !strings.Contains(text, " in personal") && !strings.Contains(text, "personal 2   work 1") {
			t.Errorf("at height %d the board does not name the category:\n%s", height, text)
		}
		if lines := strings.Count(text, "\n") + 1; lines != height {
			t.Errorf("at height %d the board has %d lines", height, lines)
		}
	}
}

// categoryLine returns the line of the header with the categories as text.
func categoryLine(m model) string {
	return strings.TrimRight(ansi.Strip(strings.Split(m.render(), "\n")[m.categoryRow()]), " ")
}

func TestTheHeaderListsTheCategories(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "b"), "career/P-001 a", "career/x_inActive/P-002 b", "empty", "side projects/P-001 c", "side projects/P-002 d", "P-009 e")
	m = onProjects(update(m, m.loadSessions()()))
	want := " All 4   in no category 1   career 1   empty 0   side projects 2"
	counts := map[string]string{"All": " 4 ", "in no category": " 1 ", "career": " 1 ", "empty": " 0 ", "side projects": " 2 "}
	for _, up := range []string{"in no category", "career", "empty", "side projects", "All", "in no category"} {
		if got := categoryLine(m); got != want {
			t.Errorf("with %s up the header has %q, want %q", up, got, want)
		}
		// The one that is up is a filled chip, and not one like that of the filter that is on.
		line, filled := strings.Split(m.header(), "\n")[m.categoryRow()], bold.Reverse(true)
		for name, count := range counts {
			chip := filled.Foreground(m.chipInk()).Render(" " + name + count)
			if strings.Contains(line, chip) != (name == up) || strings.Contains(line, normal.Render(" "+name)+dim.Render(count)) != (name != up) {
				t.Errorf("with %s up, %s is not drawn so in\n%q", up, name, line)
			}
			if chip == filled.Render(" "+name+count) {
				t.Errorf("the chip of %s looks like that of a filter", name)
			}
		}
		m = press(m, tabKey)
	}
	// The list of the sessions is of every category, and its header is without them.
	if m = press(m, viewKey); strings.Contains(ansi.Strip(m.header()), "career 1") {
		t.Errorf("over the list of sessions:\n%s", ansi.Strip(m.header()))
	}
}

// The chip of the category that is up has a color that no state has, on a terminal with fewer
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

// Where the categories do not fit, the one that is up shows, and the others are counted on the
// side that they are on.
func TestTheHeaderCountsTheCategoriesThatDoNotFit(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "b"), "career/P-001 a", "learning/P-001 b", "personal/P-001 c", "research/P-001 d", "side projects/P-001 e")
	m = onProjects(update(m, m.loadSessions()()))
	for _, want := range []struct {
		width int
		up    string
		line  string
	}{
		{75, "career", " All 5   career 1   learning 1   personal 1   research 1   side projects 1"},
		{74, "career", " All 5   career 1   learning 1   personal 1   research 1   1 more >"},
		{68, "research", " All 5   career 1   learning 1   personal 1   research 1   1 more >"},
		{66, "side projects", " < 3 more   personal 1   research 1   side projects 1"},
		{67, "career", " All 5   career 1   learning 1   personal 1   2 more >"},
		{52, "research", " < 3 more   personal 1   research 1   1 more >"},
		{34, "personal", " < 3 more   personal 1   2 more >"},
		{33, "personal", " personal 1"},
		{28, "side projects", " < 5 more   side projects 1"},
		{10, "side projects", " side p..."},
	} {
		for m.category != want.up {
			m = press(m, tabKey)
		}
		m = update(m, tea.WindowSizeMsg{Width: want.width, Height: 30})
		if got := categoryLine(m); got != want.line {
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
		m = press(m, tabKey)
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
// goes to the nearest of them. It does so wherever the header has the categories.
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
		{40, 30, "< 5 more", "research"},
		{40, 30, "1 more >", "side projects"},
		{110, 20, "career", "career"},
		{70, 20, "more >", "personal"},
		{130, 30, "research", "research"},
	} {
		m = update(m, tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		m = tap(t, m, tt.text)
		last, err := os.ReadFile(file)
		if m.category != tt.up || m.card() == nil || m.card().Category != tt.up || string(last) != tt.up {
			t.Fatalf("%dx%d: a tap on %q goes to %q with %+v selected, and %q is kept, %v", tt.width, tt.height, tt.text, m.category, m.card(), last, err)
		}
	}
	// The gap between two names is neither, and the filters on the line stay in reach.
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 30})
	if left := update(m, tea.MouseClickMsg{X: len(" All 5 "), Y: m.categoryRow(), Button: tea.MouseLeft}); left.category != "research" {
		t.Errorf("a tap between two names goes to %q", left.category)
	}
	m = update(press(m, tabKey, tabKey, tabKey), tea.WindowSizeMsg{Width: 110, Height: 20})
	if m = tap(t, m, "Open"); m.filter != open || m.category != "career" {
		t.Errorf("a tap on a filter sets %d in %q", m.filter, m.category)
	}
}

// A low terminal has the categories on the line of the filters, as far as those leave room.
func TestALowTerminalListsTheCategories(t *testing.T) {
	m, _ := filedBoard(t, openIn("a", "b"), "career/P-001 a", "learning/P-001 b", "personal/P-001 c")
	m = onProjects(update(m, m.loadSessions()()))
	m = press(m, tabKey)
	for width, want := range map[int]string{
		61: " All 1   Open 1   All 3   career 1   learning 1   personal 1 ",
		60: " All 1   Open 1    All 3   career 1   learning 1   1 more > ",
		59: " All 1   Open 1   All 3   career 1   learning 1   1 more > ",
		40: " All 1   Open 1              in learning",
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
		over := ansi.Strip(strings.Split(m.render(), "\n")[summaryLines-1])
		if strings.TrimSpace(over) != "" || m.chipRow() != summaryLines-2 || m.headerHeight() != summaryLines+barLines {
			t.Errorf("%q has %q over the bar, the filters on line %d and a header of %d", folders, over, m.chipRow(), m.headerHeight())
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
