package board

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/usage"
)

// bothKinds returns a board that has, in each of two categories, projects with an open session and
// projects without one, in the same columns. Half of them are open, and Waiting and Done are empty.
func bothKinds(t *testing.T) model {
	t.Helper()
	opts := Options{Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }}
	var folders []string
	for i := range 12 {
		folders = append(folders, fmt.Sprintf("%s/P-%03d no%03d", []string{"career", "work"}[i%2], i+1, i+1))
	}
	m, _ := filedBoard(t, opts, folders...)
	open := map[string]sessions.OpenSession{}
	for i := range m.all {
		m.all[i].Status = []string{"", project.Backlog, project.Active}[i%3]
		m.all[i].Session = fmt.Sprintf("s%d", i)
		if i%5 < 2 {
			open[m.all[i].Session] = sessions.OpenSession{Label: fmt.Sprintf("A%d - x", i), State: []string{"blocked", "working"}[i%2], Kind: "question", Message: "Paint it green?", Since: time.Now().Add(-time.Minute)}
		}
	}
	m.place(m.all)
	m = onProjects(update(m, sessionsMsg{sessions: open}))
	return update(m, tea.BackgroundColorMsg{Color: color.Black})
}

// What is lit in the header is on a pill of three lines, as much wider than its text on each side as
// half the distance of the names. The first name is in column 2 at both distances, and none moves when
// another is lit. A click on any line of a name goes to it.
func TestThePills(t *testing.T) {
	for width, apart := range map[int]int{160: 4, 95: 2} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Parallel()
			thePills(t, width, strings.Repeat(" ", apart))
		})
	}
}

func thePills(t *testing.T, width int, apart string) {
	m := bothKinds(t)
	for _, background := range []color.Color{nil, color.Black, color.White} {
		m = update(update(m, tea.BackgroundColorMsg{Color: background}), tea.WindowSizeMsg{Width: width, Height: 40})
		if m.background = background; m.view != projectsView {
			t.Fatal("the projects are not up")
		}
		ground := strings.TrimPrefix(screenCells(over(m.deepGround())(normal).Render("x"))[0][0].ground, "48;")
		was := map[string]string{} // the names, by the category that is up
		for on := range filters {
			m.setFilter(on)
			for range m.stops() {
				m = press(m, categoryKey)
				cells := screenCells(m.header())
				text := ansi.Strip(strings.Split(m.header(), "\n")[viewRow] + strings.Split(m.header(), "\n")[categoryRow])
				if half := apart[len(apart)/2:]; !strings.HasPrefix(text, "  SESSIONS 6"+half+"  "+half+"! 3"+apart+"* 3") || !strings.Contains(text, half+"  \u2502 "+half+"PROJECTS ") {
					t.Fatalf("the names have not %d columns on each side: %q", len(half), text)
				}
				if before, seen := was[m.category]; seen && text != before {
					t.Fatalf("filter %d changes the names from %q to %q", on, before, text)
				}
				was[m.category] = text
				for _, at := range []int{viewRow, categoryRow} {
					pills := 0
					for x := 0; x < len(cells[at]); x++ {
						if cells[at][x].ground == "" {
							if above := cells[at-1]; x < len(above) && above[x].text != " " || x < len(cells[at+1]) && cells[at+1][x].text != " " {
								t.Fatalf("filter %d: there is something around the name in column %d of line %d", on, x, at)
							}
							continue
						}
						from := x
						for x+1 < len(cells[at]) && cells[at][x+1].ground != "" {
							x++
						}
						pills++
						var name strings.Builder
						for _, c := range cells[at][from : x+1] {
							name.WriteString(c.text)
						}
						if got := name.String(); got != apart[len(apart)/2:]+strings.TrimSpace(got)+apart[len(apart)/2:] {
							t.Errorf("filter %d: the pill has %q", on, got)
						}
						for y, line := range map[int]string{at - 1: "\u2597\u2584\u2596", at + 1: "\u259d\u2580\u2598"} {
							ends := []rune(line)
							want := string(ends[0]) + strings.Repeat(string(ends[1]), x-from-1) + string(ends[2])
							got := ""
							for _, c := range cells[y][from : x+1] {
								if got += c.text; c.ground != "" || c.ink != "38;"+ground {
									t.Fatalf("filter %d: line %d of a pill has %+v", on, y, c)
								}
							}
							if got != want {
								t.Fatalf("filter %d: line %d of a pill is %q, want %q", on, y, got, want)
							}
						}
					}
					if want := map[int]int{viewRow: 1 + min(1, int(on)), categoryRow: 1}[at]; pills != want {
						t.Errorf("filter %d: line %d has %d pills, want %d", on, at, pills, want)
					}
				}
			}
		}
	}
	m.setFilter(everything)
	entries, start, _ := m.categoryLine()
	for y := range 3 {
		for x := range m.width {
			on := update(m, tea.MouseClickMsg{X: x, Y: viewRow - 1 + y, Button: tea.MouseLeft})
			first, want := m.headRow().names[0], projectsView
			if x >= first.x && x < first.x+lipgloss.Width(first.text) {
				want = sessionsView
			}
			for _, c := range m.headRow().chips {
				if x >= c.x && x < c.end() {
					want = c.view
				}
			}
			if on.view != want {
				t.Errorf("a click at %d,%d puts view %d up", x, y, on.view)
			}
			for _, c := range m.headRow().chips {
				if c.view == projectsView && c.count > 0 && x >= c.x && x < c.end() && on.filter != c.filter {
					t.Errorf("a click at %d,%d sets filter %d, want %d", x, y, on.filter, c.filter)
				}
			}
		}
		x := start
		for _, entry := range entries {
			for range spanWidth(entry.spans) {
				if on := update(m, tea.MouseClickMsg{X: x, Y: categoryRow - 1 + y, Button: tea.MouseLeft}); on.category != entry.to {
					t.Errorf("a click at %d on line %d of the categories goes to %q, want %q", x, y, on.category, entry.to)
				}
				x++
			}
		}
	}
}

// The names in the header are four columns apart where all that it can say fits so, and else two, both
// lines alike. A wider terminal never brings them together again, and neither another view, another
// provider nor another hour moves them.
func TestTheNamesHaveOneDistance(t *testing.T) { atHours(t, oneDistance, 8, 10) }

func oneDistance(t *testing.T) {
	hours, week := ofWindow("5h", 38, 5*time.Hour, 3*time.Hour), ofWindow("All models", 41, 7*aDay, 3*aDay)
	fable, month := week, ofWindow("All models", 9, 30*aDay, 15*aDay)
	fable.Name = "Fable"
	long := usage.Limits{Unknown: strings.Repeat("no answer ", 20)}
	for _, tt := range []struct {
		names string
		each  []usage.Limits
		from  int // the narrowest board with names four columns apart
	}{
		{"", nil, 99},
		{"Claude", []usage.Limits{toldNow(week, fable)}, 148},
		{"Claude Codex Amp", []usage.Limits{toldNow(hours, week, fable), toldNow(month), {Balance: "$5.00 of credit left"}}, 158},
		{"Claude Codex", []usage.Limits{toldNow(week, fable), long}, 158},
	} {
		before := slices.Repeat([]usage.Limits{toldNow(week)}, len(tt.each)) // so that each has given some
		plain := tell(providersBoard(t, tt.names, before...), tt.each...)
		for _, categories := range [][]string{nil, {"personal"}, {"personal", "work"}} {
			from := 0
			var boards []model // of each provider in each view
			for turn := range max(1, len(tt.each)) {
				for _, v := range []view{sessionsView, projectsView} {
					m := plain
					if categories != nil {
						m = inCategories(m, categories...)
					}
					m.height = 30
					if len(tt.each) > 0 {
						m.shown = strings.Fields(tt.names)[turn]
					}
					m.show(v)
					boards = append(boards, m)
				}
			}
			for width := 90; width <= 200; width++ {
				was := 0
				for turn := range max(1, len(tt.each)) {
					for i, v := range []view{sessionsView, projectsView} {
						m := boards[2*turn+i]
						m.width = width
						lines := headerText(m)
						_, rest, _ := strings.Cut(lines[viewRow], rule+" ")
						apart := 2 * (len(rest) - len(strings.TrimLeft(rest, " ")))
						if was != 0 && apart != was || apart != 2 && apart != 4 || !strings.HasPrefix(lines[viewRow], "  SESSIONS") {
							t.Fatalf("%d columns, provider %d, view %d: the names are %d apart, and were %d:\n%s", width, turn, v, apart, was, strings.Join(lines, "\n"))
						}
						was = apart
						if m.listsCategories() && !strings.HasPrefix(lines[categoryRow], "  All 4"+strings.Repeat(" ", apart)+"personal 4") {
							t.Fatalf("%d columns: the names are %d apart, and the categories %q", width, apart, lines[categoryRow])
						}
						if text := strings.Join(lines, "\n"); apart == 4 && (len(m.headRow().chips) != 2*4 || len(tt.each) > 0 && len(tt.each[turn].Each) > 0 &&
							(!strings.Contains(text, "\u2501") || strings.Contains(text, " more"))) {
							t.Fatalf("%d columns: the names are 4 apart, and something is gone:\n%s", width, text)
						}
					}
				}
				if was == 4 && from == 0 {
					from = width
				} else if was == 2 && from != 0 {
					t.Fatalf("%d columns: the names are 2 apart, and were 4 from %d on", width, from)
				}
			}
			if categories == nil && from != tt.from {
				t.Errorf("%q: the names are 4 apart from %d columns on, want %d", tt.names, from, tt.from)
			}
		}
	}
}

// Under each heading is a line as wide as its column, for an empty column too. All that a column
// has starts two columns in, as the names in the header do.
func TestAColumnHasOneLeftEdge(t *testing.T) {
	t.Parallel()
	m := bothKinds(t)
	for width := 40; width <= 200; width += 3 {
		for _, category := range m.stops() {
			m.goToCategory(category)
			m = update(m, tea.WindowSizeMsg{Width: width, Height: 40})
			lines := screenCells(m.render())[m.headerHeight() : m.headerHeight()+m.bodyHeight()]
			for _, l := range m.lanes() {
				end := l.x + l.width - columnGap
				for x := l.x; x < min(l.x+l.width, width); x++ {
					want := cell{text: " "}
					if x < end {
						want = cell{text: floor, ink: inkOf(outline.dark)}
					}
					if len(lines[1]) <= x && x >= end {
						continue
					}
					if lines[1][x] != want {
						t.Fatalf("%d columns: under the heading is %+v in column %d, want %+v", width, lines[1][x], x, want)
					}
				}
				for y, line := range lines {
					if y == 1 || len(line) <= l.x+2 {
						continue
					}
					first := line[l.x].text + line[l.x+1].text
					switch line[l.x].text {
					case " ", "\u2502", "\u2503", "\u2590", "<":
						if line[l.x+1].text != " " {
							t.Errorf("%d columns: line %d of column %d starts with %q", width, y, l.column, first)
						}
					case "\u256d", "\u2570", "\u250e", "\u2516", "\u2597", "\u259d":
					default:
						t.Errorf("%d columns: line %d of column %d starts with %q", width, y, l.column, first)
					}
				}
			}
		}
	}
}

// A project without an open session is one line: its title, and at the right what there is to go
// on with. A long title is cut to leave room for that, down to three letters and the mark.
func TestAClosedProjectIsALine(t *testing.T) {
	m := model{background: color.Black}
	for _, tt := range []struct {
		name, status, session, checkpoint string
		width                             int
		want                              string
	}{
		{"P-001 Tides", "active", "s", "c", 30, "  Tides               closed  "},
		{"P-001 Tides", "active", "", "c", 30, "  Tides           checkpoint  "},
		{"P-001 Tides", "active", "", "", 30, "  Tides                    -  "},
		{"P-001 Tides", "paused", "s", "c", 30, "  Tides               paused  "},
		{"P-001 Tides", "paused", "", "", 30, "  Tides               paused  "},
		{"P-001 Tides", "", "s", "", 17, "  Tides  closed  "},
		{"P-001 Tides", "", "s", "", 16, "  Tides         "},
		{"P-001 Tide tables", "", "s", "", 15, "  Tide tables  "},
		{"P-001 Tide tables", "", "s", "", 14, "  Tide ta...  "},
		{"P-001", "", "s", "", 30, "  P-001               closed  "},
		{"P-001 Tide tables", "", "s", "", 22, "  Tide ta...  closed  "},
		{"P-001 Tide tables", "", "", "c", 22, "  Tid...  checkpoint  "},
		{"P-001 Tide tables", "", "", "", 26, "  Tide tables          -  "},
		{"P-001 Tide tables", "", "", "", 18, "  Tide tables  -  "},
		{"P-001 Tide tables", "", "", "", 17, "  Tide ta...  -  "},
		{"P-001 Tide tables", "", "", "", 13, "  Tid...  -  "},
		{"P-001 Tide tables", "", "", "", 12, "  Tide ...  "},
		{"P-001 Tide tables", "", "s", "", 18, "  Tid...  closed  "},
		{"P-001 Tide tables", "", "s", "", 17, "  Tide tables    "},
		{"P-001 Tide tables", "", "", "c", 21, "  Tide tables        "},
		{"P-001 Tide tables", "resting until spring", "", "", 22, "  Tid...  resting...  "},
	} {
		p := project.Project{Name: tt.name, Status: tt.status, Session: tt.session, Checkpoint: tt.checkpoint}
		for _, picked := range []bool{false, true} {
			line := m.renderCard(p, tt.width, picked)
			if got := ansi.Strip(line); got != tt.want {
				t.Errorf("%+v in %d columns is %q, want %q", p, tt.width, got, tt.want)
			}
			for x, c := range screenCells(line)[0] {
				if ground := map[bool]string{true: groundOf(deep.dark)}[picked]; c.ground != ground {
					t.Errorf("%s, selected %v: column %d is on %q, want %q", tt.name, picked, x, c.ground, ground)
				}
			}
		}
	}
}

// Two projects of one long title do not look alike when one has a session, a checkpoint or neither,
// in every column of a terminal of 80 columns and more. The footer has the title whole where it
// fits beside what enter does, which is always there. The words that a dash stands for are too.
func TestALongTitleKeepsItsWord(t *testing.T) {
	const title = "Course 0 queue worker design review of the spring"
	m, _ := newBoard(t, map[string]string{
		"P-001 " + title: "active", "P-002 " + title: "active", "P-003 " + title: "active",
		"P-004 a": "backlog", "P-005 b": "waiting", "P-006 c": "done", "P-007 d": "",
	}, Options{Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }})
	words := map[string][2]string{
		"P-001 " + title: {"closed", "enter resumes it"},
		"P-002 " + title: {"checkpoint", "enter starts a session from it"},
		"P-003 " + title: {"-", "no session, enter starts one"},
	}
	for i, p := range m.all {
		switch p.Name[:5] {
		case "P-001":
			m.all[i].Session = "gone"
		case "P-002":
			m.all[i].Checkpoint = "c"
		}
	}
	m = onProjects(update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{}}))
	for _, width := range []int{78, 80, 100, 126, 168, 200, 300} {
		for name, want := range words {
			on := update(m, tea.WindowSizeMsg{Width: width, Height: 40})
			on.column = slices.IndexFunc(on.cards, func(cards []project.Project) bool { return len(cards) == len(words) })
			on.selectCard(slices.IndexFunc(on.cards[on.column], func(p project.Project) bool { return p.Name == name }))
			on.settle()
			lines := strings.Split(ansi.Strip(on.render()), "\n")
			line := slices.IndexFunc(lines, func(line string) bool {
				return strings.Contains(line, "Cou") && strings.Contains(line, "  "+want[0]+"  ")
			})
			if line < 0 {
				t.Errorf("at %d columns no line of a long title says %q:\n%s", width, want[0], strings.Join(lines, "\n"))
			}
			footer := strings.TrimRight(lines[on.headerHeight()+on.bodyHeight()+1], " ")
			whole := len(name)+len(keyGap)+len(want[1]) <= width
			if !strings.HasSuffix(footer, want[1]) || strings.HasPrefix(footer, name+keyGap) != whole {
				t.Errorf("at %d columns the footer is %q, want what enter does, and the whole title: %v", width, footer, whole)
			}
		}
	}
	// Where the name would have less than minNameWidth beside the words for a dash, they go.
	on := update(m, tea.WindowSizeMsg{Width: 40, Height: 40})
	on.column = slices.IndexFunc(on.cards, func(cards []project.Project) bool { return len(cards) == len(words) })
	on.selectCard(slices.IndexFunc(on.cards[on.column], func(p project.Project) bool { return p.Name == "P-003 "+title }))
	on.settle()
	lines := strings.Split(ansi.Strip(on.render()), "\n")
	if footer := lines[on.headerHeight()+on.bodyHeight()+1]; footer != "P-003 Course 0 que..."+keyGap+"enter starts one" {
		t.Errorf("at 40 columns the footer is %q", footer)
	}
}

// The footer has what the line of a selected project leaves out, during a search too, and nothing
// more for one with an open session.
func TestTheFooterTellsWhatALineLeavesOut(t *testing.T) {
	for _, tt := range []struct {
		status, session, checkpoint, cwd, want string
	}{
		{"active", "gone", "c", "", "P-001 Tides   session closed, enter resumes it"},
		{"active", "", "c", "", "P-001 Tides   checkpoint only, enter starts a session from it"},
		{"active", "", "", "", "P-001 Tides   no session, enter starts one"},
		{"paused", "gone", "", "/code/harbor", "P-001 Tides   session closed, enter resumes it   paused   harbor/"},
		{"active", "s1", "", "/code/harbor", "P-001 Tides"},
	} {
		m, _ := newBoard(t, map[string]string{"P-001 Tides": tt.status}, Options{Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }})
		m.all[0].Session, m.all[0].Checkpoint, m.all[0].Cwd = tt.session, tt.checkpoint, tt.cwd
		m = onProjects(update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {Label: "A1 - x", State: "idle"}}}))
		at := m.headerHeight() + m.bodyHeight() + 1
		if got := strings.TrimRight(strings.Split(ansi.Strip(m.render()), "\n")[at], " "); got != tt.want {
			t.Errorf("%+v: the footer has %q", tt, got)
		}
		if got := strings.Split(ansi.Strip(typed(m, "/tides").render()), "\n")[at]; !strings.HasSuffix(strings.TrimRight(got, " "), "   "+tt.want) {
			t.Errorf("%+v: a search has %q", tt, got)
		}
	}
}

// The outlines and the lines have a gray of their own, and are faint on a terminal
// that has 16 colors or does not report its background.
func TestTheLinesAreGray(t *testing.T) {
	if got := (model{}).lineStyle(); got.Render("x") != dim.Render("x") {
		t.Errorf("without a background a line is %q", got.Render("x"))
	}
	for background, want := range map[color.Color]color.RGBA{color.Black: rgb(0x454c5e), color.White: rgb(0xc4c9d3)} {
		m := model{background: background}
		if got := m.lineStyle().Render("x"); got != normal.Foreground(want).Render("x") {
			t.Errorf("on %v a line is %q", background, got)
		}
	}
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	lipgloss.Writer.Profile = 3 // that of 16 colors
	m := model{background: color.Black}
	if got := m.lineStyle().Render("x"); got != dim.Render("x") {
		t.Errorf("with 16 colors a line is %q", got)
	}
}

// The bar after the share of a limit is brighter than an outline and quieter than muted text. It and the
// name of a model are muted text on a terminal that has 16 colors or does not report its background.
func TestTheBarAndTheModelHaveTheirInks(t *testing.T) {
	check := func(what string, m model, bar, name lipgloss.Style) {
		t.Helper()
		if got := m.seamStyle().Render("x"); got != bar.Render("x") {
			t.Errorf("%s the bar is %q", what, got)
		}
		if got := m.modelStyle().Render("x"); got != name.Render("x") {
			t.Errorf("%s the name of a model is %q", what, got)
		}
	}
	check("without a background", model{}, dim, dim)
	for background, want := range map[color.RGBA]struct{ bar, name color.RGBA }{
		rgb(0x1a1a1d): {rgb(0x7d8598), rgb(0xd0a0bc)}, rgb(0xffffff): {rgb(0x7f8796), rgb(0x8c5676)},
	} {
		m := model{background: background}
		check(fmt.Sprintf("on %v", background), m, normal.Foreground(want.bar), normal.Foreground(want.name))
		line, bar, text := contrast(m.ink(outline), background), contrast(want.bar, background), contrast(m.strong(slate), background)
		if bar <= line || bar >= text {
			t.Errorf("on %v the bar has a contrast of %.2f, want it between %.2f and %.2f", background, bar, line, text)
		}
	}
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	lipgloss.Writer.Profile = 3 // that of 16 colors
	m := model{background: color.Black}
	check("with 16 colors", m, m.muted(), m.muted())
}

// A limit that is tight has a yellow softer than that of a session that needs the user, and that same
// one on a terminal that has 16 colors.
func TestATightLimitHasASofterYellow(t *testing.T) {
	for background, want := range map[color.Color]color.RGBA{nil: rgb(0xe3c878), color.Black: rgb(0xe3c878), color.White: rgb(0x7d6426)} {
		m := model{background: background}
		if got := m.limitStyle(straw).GetForeground(); got != want || got == m.strong(yellow) {
			t.Errorf("on %v a tight limit is in %v, want %v", background, got, want)
		}
		if got := m.limitStyle(red).GetForeground(); got != m.strong(red) {
			t.Errorf("on %v a limit that runs out is in %v", background, got)
		}
	}
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	lipgloss.Writer.Profile = 3 // that of 16 colors
	m := model{background: color.Black}
	if got := m.limitStyle(straw).GetForeground(); got != m.strong(yellow) {
		t.Errorf("with 16 colors a tight limit is in %v", got)
	}
}

// What is selected is on screen, in a low terminal as in a high one, and whichever way the selection
// went. The counts of what is hidden add up, each on a line of its own, and there is none where nothing
// is hidden. A click goes to what the screen has under the pointer.
func TestWhatIsSelectedShows(t *testing.T) {
	for _, width := range []int{60, 160} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Parallel()
			board := bothKinds(t)
			for _, height := range []int{12, 16, 23, 24, 31, 40} {
				m := update(board, tea.WindowSizeMsg{Width: width, Height: height})
				checked := map[string]bool{} // by what is on the screen
				for _, category := range m.stops() {
					m.goToCategory(category)
					for _, key := range strings.Fields("h h h g j j j j j j k k k l j j j j j j j k l g j j j j j j k k k") {
						m = press(m, key)
						if screen := ansi.Strip(m.render()) + m.picked; !checked[screen] {
							checked[screen] = true
							checkColumns(t, m)
						}
					}
				}
			}
		})
	}
}

func checkColumns(t *testing.T, m model) {
	t.Helper()
	lines := strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight() : m.headerHeight()+m.bodyHeight()]
	for _, l := range m.lanes() {
		cards, from, to := m.visible(l)
		cut := func(y int) string { return strings.TrimRight(ansi.Cut(lines[y], l.x, l.x+l.width-columnGap), " ") }
		var above, below string
		shown := 0
		for y := range lines {
			text := cut(y)
			if strings.HasSuffix(text, " above") {
				above = text
			} else if strings.HasSuffix(text, " more below") {
				below = text
			}
			at := strings.Index(text, " no0")
			if at < 0 {
				continue
			}
			shown++
			clicked, _ := m.click(l.x+3, m.headerHeight()+y)
			if name := clicked.selected().Name; !strings.Contains(text, " "+name[len("P-000 "):]) {
				t.Fatalf("%dx%d: a click on %q selects %s", m.width, m.height, text, name)
			}
		}
		if (above != "") != (from > 0) || from > 0 && !strings.Contains(above, fmt.Sprintf(" %d ", from)) {
			t.Fatalf("%dx%d, column %d from %d: the line above is %q", m.width, m.height, l.column, from, above)
		}
		if fits := lipgloss.Height(strings.Join(append(cards[from:to:to], ""), "\n")) - 1 + m.overCards(l.column, from); from < to && fits < m.bodyHeight() &&
			((below != "") != (to < len(cards)) || to < len(cards) && below != fmt.Sprintf("  %d more below", len(cards)-to)) {
			t.Fatalf("%dx%d, column %d to %d of %d: the line below is %q", m.width, m.height, l.column, to, len(cards), below)
		}
		if shown != to-from {
			t.Fatalf("%dx%d, column %d: %d cards show, want %d to %d:\n%s", m.width, m.height, l.column, shown, from, to, strings.Join(lines, "\n"))
		}
		if l.column == m.column && m.selected() != nil && !slices.ContainsFunc(lines, func(line string) bool {
			return strings.Contains(ansi.Cut(line, l.x, l.x+l.width), " "+m.selected().Name[len("P-000 "):])
		}) {
			t.Fatalf("%dx%d: %s is selected, and not on screen:\n%s", m.width, m.height, m.selected().Name, strings.Join(lines, "\n"))
		}
	}
}
