package board

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// The tests make a lot of short-lived text and keep little of it, so with the usual setting the
// collector runs without a pause, and takes more time than the tests do.
func TestMain(m *testing.M) {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(200)
	}
	os.Exit(inOwnHome(m))
}

// inOwnHome runs the tests with a cache folder of their own: the locks there are those of the boards
// that are open, and a board and a test would each keep the other from saving.
func inOwnHome(m *testing.M) int {
	home, err := os.MkdirTemp("", "board")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(home) }()
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	// The zone of the tests is time.Local, whatever that of the computer is, see zoneNow.
	if _, isSet := os.LookupEnv("TZ"); !isSet {
		if err := os.Setenv("TZ", "UTC"); err != nil {
			panic(err)
		}
	}
	return m.Run()
}

// atOneMoment runs a test at half past nine in the morning, see atHours.
func atOneMoment(t *testing.T, test func(*testing.T)) {
	t.Helper()
	atHours(t, test, 9)
}

// widestHours are hours to run a test at that depends on how wide the times are that the board
// draws. The hours from 10 to 12 take a column more than the others, of which 9 is one.
var widestHours = []int{9, 10, 11, 12, 22, 23, 0}

// atHours runs a test once at half past each of these hours of Monday 28 December 2026, in a zone
// of its own. The clock stands still, so what the test is given and what the board says of it are
// of one moment. Neither the time, the date and the zone of the computer nor how busy it is matter
// then. The test can have no subtests.
//
// The hours run side by side. A test that calls this cannot be parallel itself: the zone is that
// of the whole program, and tests that are parallel wait until every other one is through.
func atHours(t *testing.T, test func(*testing.T), hours ...int) {
	t.Helper()
	was := time.Local
	time.Local = time.FixedZone("test", -8*60*60)
	t.Cleanup(func() { time.Local = was }) // after the last of the hours
	for _, hour := range hours {
		t.Run(fmt.Sprintf("%02d:30", hour), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				time.Sleep(time.Until(time.Date(2026, 12, 28, hour, 30, 0, 0, time.Local)))
				test(t)
			})
		})
	}
}

// newBoard returns a loaded board over real folders, given as name to status.
func newBoard(t *testing.T, statuses map[string]string, opts Options) (model, string) {
	t.Helper()
	root := t.TempDir()
	for name, status := range statuses {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if status != "" {
			// The notes are all of one time and have no day when a project was done, so
			// the cards of every column are in the order of their ranks.
			readme := filepath.Join(dir, "README.md")
			if err := os.WriteFile(readme, []byte("---\nstatus: "+status+"\n---\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(readme, created, created); err != nil {
				t.Fatal(err)
			}
		}
	}
	opts.Load = func() ([]project.Project, error) { return project.Current(root) }
	m := newModel(opts)
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 30})
	return update(m, m.loadProjects()()), root
}

// created is when newBoard wrote the README.md of each of its projects.
var created = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func update(m model, msg tea.Msg) model {
	next, _ := m.Update(msg)
	return next.(model)
}

// onItsOwn returns a board for a part of a test that runs beside others. Copies of a board share
// what was drawn last, which each update of any of them clears.
func onItsOwn(m model) model {
	m.drawn = &drawn{}
	return m
}

func press(m model, keys ...string) model {
	for _, k := range keys {
		m, _ = m.press(k)
		m.settle()
	}
	return m
}

// onProjects returns a board with its projects up, whichever view it came up on.
func onProjects(m model) model {
	m.show(projectsView)
	m.settle()
	return m
}

// help returns the line of keys as text, with as many as there is room for.
func (m model) help() string {
	var shown []string
	for _, k := range m.shownKeys() {
		shown = append(shown, k.press+" "+k.does)
	}
	return strings.Join(shown, keyGap)
}

func order(m model) string {
	var names []string
	for _, p := range m.cards[m.column] {
		names = append(names, p.Name[len("P-000 "):])
	}
	return strings.Join(names, " ")
}

// typed sends text as the terminal does.
func typed(m model, text string) model {
	for _, r := range text {
		m = update(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

// atWork returns workers that run, by name.
func atWork(names ...string) []sessions.Worker {
	var workers []sessions.Worker
	for _, name := range names {
		workers = append(workers, sessions.Worker{Name: name, State: "working"})
	}
	return workers
}

// detailText returns the detail of the selected session as text: what is past the rule on
// each line of the board's body. It is nil on a board that has the list alone.
func detailText(m model) []string {
	if m.detailWidth() == 0 {
		return nil
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	var detail []string
	for _, line := range lines[m.headerHeight() : m.headerHeight()+m.bodyHeight()] {
		_, text, _ := strings.Cut(ansi.TruncateLeft(line, m.listWidth(), ""), rule)
		detail = append(detail, strings.TrimRight(text, " "))
	}
	return detail
}

// listLook is what Rex and Claude Code say about eight open sessions: three of projects, and
// five of none. Three need the user, one is unread, two work, one is idle, and one has
// reported nothing.
func listLook() sessionsMsg {
	return sessionsMsg{
		sessions: map[string]sessions.OpenSession{
			"s1": {Label: "B1 - P-001 Garden shed", State: "blocked", Kind: "question", Message: "Paint it green?"},
			"s2": {Label: "A2 - P-002 Bread", State: "working"},
			"s4": {Label: "A10 - P-004 Kiln", State: "done"},
			"s5": {Label: "A1 - tax forms", State: "idle"},
			"s6": {
				Label: "AA1 - seed list", State: "working",
				Workers: append(atWork("watch the tray", "npm run dev"),
					sessions.Worker{Name: "count the seeds", State: "blocked", Note: "approve Bash: ls"},
					sessions.Worker{Name: "sort the packets", State: "idle"}),
			},
			"s7": {Label: "C1 - fence quote", State: "error", Message: "API Error: 529"},
			"s8": {Label: "D1 - recipe book", State: string(stateCommit), Message: "feat: Add the index"},
			"s9": {Label: "E1 - old notes"},
		},
		did: map[string]claude.Activity{
			"s1": {Text: "Paint it green?", Goal: "We're building the shed from the kit.", Said: []string{
				"## The shed", "", "The kit has two paints:", "", "| paint | coats |", "| green | 2 |", "",
				"```", "paint --color green --coats 2 --surface the-whole-shed-inside-and-out-and-then-the-door", "```", "",
				"Paint it green?",
			}},
			"s2": {Text: "Kneading now.", Said: []string{"Kneading now."}, Steps: []claude.Step{{Text: "Read recipe.md"}}},
			"s4": {Text: "The kiln is booked for Friday.", Said: []string{"The kiln is booked for Friday."}},
			"s5": {Goal: "We filed the forms."},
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
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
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

// unbarred is a text of the board without its scroll bars.
func unbarred(text string) string { return withBars(text, func(x, y int) {}) }

// withBars returns a text of the board without the marks of its scroll bars, and calls do with the
// place of each. The stripe of the selected card has the same sign, and goes on from its corner.
func withBars(text string, do func(x, y int)) string {
	var plain strings.Builder
	stripes := map[int]bool{} // the columns that one is in
	for y, line := range strings.SplitAfter(text, "\n") {
		x := 0
		for _, r := range line {
			switch string(r) {
			case "\u250e", "\u2516":
				stripes[x] = string(r) == "\u250e"
			case barMark:
				if !stripes[x] {
					do(x, y)
					r = ' '
				}
			}
			plain.WriteRune(r)
			x += ansi.StringWidth(string(r))
		}
	}
	return plain.String()
}

// listText returns the board as text, with the lines of its body cut off where the list ends:
// without the detail of the selected session, and without the scroll bar.
func listText(m model) string {
	lines := strings.Split(unbarred(ansi.Strip(m.render())), "\n")
	for i := m.headerHeight(); i < min(len(lines), m.headerHeight()+m.bodyHeight()); i++ {
		lines[i] = strings.TrimRight(ansi.Truncate(lines[i], m.listWidth(), ""), " ")
	}
	return strings.Join(lines, "\n")
}

// tabs returns the rows of the list from the top, each as the position of its tab.
func tabs(m model) string {
	var tabs []string
	for _, s := range m.rows {
		tabs = append(tabs, s.tab)
	}
	return strings.Join(tabs, " ")
}

// chosenTab returns the position of the tab of the selected row.
func chosenTab(m model) string {
	s, _ := m.chosenRow()
	return s.tab
}

// withCleared returns a board whose rows are as they were, but for which of them the user
// cleared: those of the sessions with these IDs, and no other.
func withCleared(m model, ids ...string) model {
	m.rows = slices.Clone(m.rows)
	for i := range m.rows {
		m.rows[i].cleared = slices.Contains(ids, m.rows[i].id)
	}
	return m
}

// onChip clicks on the count of a filter, and for everything on the name of the projects.
func onChip(m model, f filter) model {
	row := m.headRow()
	x := row.names[len(row.names)-1].x
	for _, c := range row.chips {
		if c.view == projectsView && c.filter == f {
			x = c.x
		}
	}
	return update(m, tea.MouseClickMsg{X: x + 1, Y: namesRow(m), Button: tea.MouseLeft})
}

// namesRow is the line of the header that has the filters or the groups.
func namesRow(m model) int {
	if m.short() {
		return 0
	}
	return viewRow
}

// roomy returns the names of a short header as one of three lines has them, with the room for a
// pill around each.
func roomy(names string) string {
	return "  " + strings.ReplaceAll(strings.TrimSpace(names), "  ", "    ") + "  "
}

// closer returns the names of a header two columns apart, whatever their distance is.
func closer(names string) string {
	return strings.TrimSpace(wideGap.ReplaceAllString(names, "  "))
}

var wideGap = regexp.MustCompile(` {2,}`)

// laneOf returns the place of a column on the screen.
func laneOf(t *testing.T, m model, column int) lane {
	t.Helper()
	lanes := m.lanes()
	i := slices.IndexFunc(lanes, func(l lane) bool { return l.column == column })
	if i < 0 {
		t.Fatalf("column %d has no place", column)
	}
	return lanes[i]
}

// aboveFloor is the board as it is drawn, without the words that the floor line has for the marks.
func aboveFloor(m model) string {
	return strings.Replace(ansi.Strip(m.render()), ansi.Strip(m.floorLine()), "", 1)
}

// viewsText is the row of the views as it is drawn, with two columns between its parts.
func viewsText(m model) string {
	return closer(ansi.Cut(ansi.Strip(strings.Split(m.render(), "\n")[namesRow(m)]), 0, m.headRow().end))
}

// countOpen returns how many open sessions a filter lets through, those of no project too.
func (m model) countOpen(f filter) int {
	n := 0
	for _, s := range m.sessions {
		if s.passes(f) {
			n++
		}
	}
	return n
}
