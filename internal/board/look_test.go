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
	"github.com/carlisia/rex-proj/internal/rex"
	"github.com/carlisia/rex-proj/internal/usage"
)

// bothKinds returns a board that has, in each of two categories, projects with an open session and
// projects without one, in the same columns. Half of them are open, and Waiting and Done are empty.
func bothKinds(t *testing.T) model {
	t.Helper()
	opts := Options{Sessions: func() (map[string]rex.OpenSession, error) { return nil, nil }}
	var folders []string
	for i := range 12 {
		folders = append(folders, fmt.Sprintf("%s/P-%03d no%03d", []string{"career", "work"}[i%2], i+1, i+1))
	}
	m, _ := filedBoard(t, opts, folders...)
	sessions := map[string]rex.OpenSession{}
	for i := range m.all {
		m.all[i].Status = []string{"", project.Backlog, project.Active}[i%3]
		m.all[i].Session = fmt.Sprintf("s%d", i)
		if i%5 < 2 {
			sessions[m.all[i].Session] = rex.OpenSession{Label: fmt.Sprintf("A%d - x", i), State: []string{"blocked", "working"}[i%2], Kind: "question", Message: "Paint it green?", Since: time.Now().Add(-time.Minute)}
		}
	}
	m.place(m.all)
	m = onProjects(update(m, sessionsMsg{sessions: sessions}))
	return update(m, tea.BackgroundColorMsg{Color: color.Black})
}

// What is lit in the header is on a pill of three lines, as much wider than its text on each side as
// half the distance of the names. The first name is in column 2 at both distances, and none moves when
// another is lit. A click on any line of a name goes to it.
func TestThePills(t *testing.T) {
	for width, apart := range map[int]int{160: 4, 100: 2} {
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
				m = press(m, tabKey)
				cells := screenCells(m.header())
				text := ansi.Strip(strings.Split(m.header(), "\n")[viewRow] + strings.Split(m.header(), "\n")[categoryRow])
				if !strings.HasPrefix(text, "  SESSIONS 6"+apart+"PROJECTS ") || !strings.Contains(text, apart+"\u2502"+apart+"All ") {
					t.Fatalf("the names are not %d columns apart: %q", len(apart), text)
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
					if want := map[int]int{viewRow: 2, categoryRow: 1}[at]; pills != want {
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
			if first := m.headRow().names[0]; (on.view == sessionsView) != (x >= first.x && x < first.x+lipgloss.Width(first.text)) {
				t.Errorf("a click at %d,%d puts view %d up", x, y, on.view)
			}
			for _, c := range m.headRow().chips {
				if m.count(c.filter) > 0 && x >= c.x && x < c.end() && on.filter != c.filter {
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
		{"", nil, 110},
		{"Claude", []usage.Limits{toldNow(week, fable)}, 152},
		{"Claude Codex Amp", []usage.Limits{toldNow(hours, week, fable), toldNow(month), {Balance: "$5.00 of credit left"}}, 161},
		{"Claude Codex", []usage.Limits{toldNow(week, fable), long}, 161},
	} {
		before := slices.Repeat([]usage.Limits{toldNow(week)}, len(tt.each)) // so that each has told of some
		plain := tell(providersBoard(t, tt.names, before...), tt.each...)
		for _, categories := range [][]string{nil, {"personal"}, {"personal", "work"}} {
			from := 0
			for width := 90; width <= 200; width++ {
				was := 0
				for turn := range max(1, len(tt.each)) {
					for _, v := range []view{sessionsView, projectsView} {
						m := plain
						if categories != nil {
							m = inCategories(m, categories...)
						}
						m.width, m.height = width, 30
						if len(tt.each) > 0 {
							m.shown = strings.Fields(tt.names)[turn]
						}
						m.show(v)
						lines := headerText(m)
						_, rest, _ := strings.Cut(lines[viewRow], "SESSIONS 8")
						apart := len(rest) - len(strings.TrimLeft(rest, " "))
						if was != 0 && apart != was || apart != 2 && apart != 4 || !strings.HasPrefix(lines[viewRow], "  SESSIONS") {
							t.Fatalf("%d columns, provider %d, view %d: the names are %d apart, and were %d:\n%s", width, turn, v, apart, was, strings.Join(lines, "\n"))
						}
						was = apart
						if m.listsCategories() && !strings.HasPrefix(lines[categoryRow], "  All 4"+strings.Repeat(" ", apart)+"personal 4") {
							t.Fatalf("%d columns: the names are %d apart, and the categories %q", width, apart, lines[categoryRow])
						}
						if text := strings.Join(lines, "\n"); apart == 4 && (!strings.Contains(text, "needs you") || len(tt.each) > 0 && len(tt.each[turn].Each) > 0 &&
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
