package board

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/usage"
)

// inTerminal returns a board as a terminal of a size has it.
func inTerminal(m model, width, height int) inMargins {
	return send(inMargins{model: m}, tea.WindowSizeMsg{Width: width, Height: height})
}

func send(b inMargins, msgs ...tea.Msg) inMargins {
	for _, msg := range msgs {
		next, _ := b.Update(msg)
		b = next.(inMargins)
	}
	return b
}

// seenAt returns where the terminal has a text from a line on.
func seenAt(t *testing.T, b inMargins, text string, from int) (x, y int) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(b.View().Content), "\n") {
		if before, _, found := strings.Cut(line, text); found && y >= from {
			return ansi.StringWidth(before), y
		}
	}
	t.Fatalf("no %q in the terminal\n%s", text, ansi.Strip(b.View().Content))
	return 0, 0
}

// everyBoard returns boards in each state that changes what is at the edge of the terminal, by what
// they show.
func everyBoard(t *testing.T) map[string]model {
	t.Helper()
	cards, _ := everyState(t)
	rows := cards
	rows.show(sessionsView)
	rows.settle()
	sorted, _ := allBoard(t, Options{}, three)
	boards := map[string]model{
		"loading":              newModel(Options{}),
		"search on the cards":  press(cards, findKey, "a"),
		"search on the rows":   press(rows, findKey, "a"),
		"keys over the cards":  press(cards, helpKey),
		"keys over the rows":   press(rows, helpKey),
		"all categories":       sorted,
		"a question":           press(sorted, moveToKey),
		"a question to put by": press(sorted, inactiveKey),
	}
	for column := range cards.cards {
		for i, p := range cards.cards[column] {
			m := cards
			m.column = column
			m.selectCard(i)
			boards["card "+p.Name] = m
		}
	}
	for i := range rows.rows {
		boards[fmt.Sprintf("row %d", i)] = press(rows, slices.Repeat([]string{downKey}, i)...)
	}
	for f := range filters {
		m := cards
		m.setFilter(f)
		boards[fmt.Sprintf("filter %d", f)] = m
	}
	for what, m := range map[string]model{"cards": cards, "rows": rows} {
		m.report("", fmt.Errorf("%s", strings.Repeat("a long failure ", 40)))
		boards["a failure over the "+what] = m
	}
	return boards
}

// Nothing is at the edge of the terminal: the Rex app paints the padding beside it in the
// background that it has. Only the first row has some of the board, which is no more than the upper
// half of a pill and the usage limits there, and the last one, see TestTheLastRowIsTheKeys. A scroll
// bar is in the column at the right, and has no background.
func TestTheMarginsAreEmpty(t *testing.T) {
	t.Parallel()
	for what, m := range everyBoard(t) {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			for _, ground := range []color.Color{nil, color.Black} {
				m.background, m.drawn = ground, &drawn{}
				for _, width := range []int{30, 60, 92, 120, 220} {
					for _, height := range []int{12, 25, 26} {
						b := inTerminal(m, width, height)
						lines := screenCells(b.View().Content)
						if what != "loading" && len(lines) != height {
							t.Errorf("%s, %dx%d: %d lines", what, width, height, len(lines))
						}
						for y, line := range lines {
							x := 0
							for _, c := range line {
								inside := x > 0 && x < width-1
								if bar := c.text == barMark && c.ground == "" && x == width-1; !inside && !bar && c != (cell{text: " "}) {
									t.Errorf("%s, %dx%d: %+v is in column %d of line %d", what, width, height, c, x, y)
								}
								x += ansi.StringWidth(c.text)
							}
							if x > width || x == width && line[len(line)-1].text != barMark {
								t.Errorf("%s, %dx%d: line %d has %d columns", what, width, height, y, x)
							}
						}
					}
				}
			}
		})
	}
}

// The last row of the terminal has the keys, and never a background, at every height: the Rex app
// would paint the padding under it in that. This holds too while text is selected, which is drawn in
// reverse. The terminal shows the first lines of a drawing that is higher than it is.
func TestTheLastRowIsTheKeys(t *testing.T) {
	t.Parallel()
	selected := map[string]bool{} // the views that had a selection drawn
	check := func(t *testing.T, what string, b inMargins, height int) (reversed bool) {
		t.Helper()
		lines := strings.Split(b.View().Content, "\n")
		for _, line := range lines[:min(height, len(lines))] {
			reversed = reversed || strings.Contains(line, "\x1b[7m")
		}
		if len(lines) < height {
			if b.loaded {
				t.Errorf("%s: %d lines in %d rows", what, len(lines), height)
			}
			return reversed
		}
		last := lines[height-1]
		for x, c := range screenCells(last)[0] {
			// Bold and faint are all the attributes that are no background.
			if c.ground != "" || strings.Trim(c.attributes, "12 ") != "" {
				t.Errorf("%s: %+v is in column %d of the last row", what, c, x)
				break
			}
		}
		first := b.hints()[0]
		if b.helping && height == 1 {
			return reversed // the frame of the listing has the one row
		}
		if b.loaded && b.width >= first.x+first.width && ansi.Cut(ansi.Strip(last), margin+first.x, margin+first.x+first.width) != first.press+" "+first.does {
			t.Errorf("%s: the last row is %q, want %s in column %d", what, ansi.Strip(last), first.press, margin+first.x)
		}
		return reversed
	}
	heights := []int{1, 2, 3, 4, 5, 6, 8, 10, 24, 25, 26, 40}
	boards := everyBoard(t)
	for what, m := range boards {
		m.background, m.drawn = color.Black, &drawn{}
		for _, width := range []int{10, 48, 160} { // 48 columns are the fewest with the words over the footer
			for _, height := range heights {
				check(t, fmt.Sprintf("%s, %dx%d", what, width, height), inTerminal(m, width, height), height)
			}
		}
	}
	// A drag from each row to the last one, and past it on the keys.
	for what, x := range map[string]int{"card P-001 ask": 45, "row 0": 100} {
		m := boards[what]
		for _, height := range []int{2, 3, 5, 12, 26} {
			for y := range height {
				m.drawn = &drawn{}
				b := send(inTerminal(m, 160, height), tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft},
					tea.MouseMotionMsg{X: x + 20, Y: height - 1, Button: tea.MouseLeft})
				if check(t, fmt.Sprintf("%s, a drag from row %d of %d", what, y, height), b, height) {
					selected[what] = true
				}
			}
		}
	}
	if len(selected) != 2 {
		t.Errorf("text was selected on %v, want a card and the detail", selected)
	}
}

// A click, a drag and the wheel are on what the terminal has under the pointer, to the column. In
// a margin they are on what is beside it.
func TestThePointerIsOnWhatItShows(t *testing.T) {
	const width, height = 160, 60
	cards, opened := everyState(t)
	rows := cards
	rows.show(sessionsView)
	rows.settle()
	click := func(b inMargins, x, y int) inMargins {
		return send(b, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	name := func(b inMargins) string { return b.selected().Name }

	// The first and the last column of a view's name, and those beside them.
	b := inTerminal(cards, width, height)
	x, y := seenAt(t, b, "  SESSIONS ", 0)
	end := x + ansi.StringWidth(b.headRow().names[0].text)
	for at, want := range map[int]view{x - 1: sessionsView, x: sessionsView, end - 1: sessionsView, end: projectsView} {
		if got := click(b, at, y).view; got != want {
			t.Errorf("a click in column %d, with the name from %d to %d, puts view %d up, want %d", at, x, end, got, want)
		}
	}

	for at, want := range map[int]view{0: sessionsView, 1: sessionsView, 2: sessionsView, 3: projectsView} {
		if got := click(b, x+1, at).view; got != want {
			t.Errorf("a click in line %d, with the names in line %d, puts view %d up, want %d", at, y, got, want)
		}
	}

	// A row from one margin to the detail, and the margin beside the detail.
	b = inTerminal(rows, width, height)
	_, y = seenAt(t, b, "rest", b.headerHeight())
	was := name(b)
	for at, want := range map[int]string{0: "P-007 rest", 1: "P-007 rest", b.listWidth(): "P-007 rest", b.listWidth() + margin: was, width - 1: was} {
		if got := name(click(b, at, y)); got != want {
			t.Errorf("a click in column %d of a row selects %s, want %s", at, got, want)
		}
	}

	// The key at the end of the footer has the margin beside it too.
	b = inTerminal(cards, width, height)
	last := b.hints()[len(b.hints())-1]
	x, y = seenAt(t, b, last.press+" "+last.does, height-1)
	if x+last.width != width-margin {
		t.Fatalf("%s ends in column %d of %d", last.press, x+last.width, width)
	}
	for at, want := range map[int]bool{x - 1: false, x: true, width - 2: true, width - 1: true} {
		if got := click(b, at, y).helping; got != want {
			t.Errorf("a click in column %d on %s, from %d: %v, want %v", at, last.press, x, got, want)
		}
	}

	for at, want := range map[int]bool{height - 2: false, height - 1: true} {
		if got := click(b, x, at).helping; got != want {
			t.Errorf("a click in line %d, with the keys in line %d: %v, want %v", at, y, got, want)
		}
	}

	// A card, and the button that it has once it is selected.
	b = inTerminal(cards, width, height)
	x, y = seenAt(t, b, "work", b.headerHeight())
	if b = click(b, x, y); name(b) != "P-006 work" {
		t.Errorf("a click on a card selects %s", name(b))
	}
	if len(*opened) != 0 {
		t.Errorf("a click on a card opened %v", *opened)
	}

	// The wheel turns what is under it, in the margin too.
	b = inTerminal(rows, width, 24)
	for _, at := range []int{0, 1, b.listWidth()} {
		if on := send(b, tea.MouseWheelMsg{X: at, Y: 10, Button: tea.MouseWheelDown}); on.top == b.top {
			t.Errorf("the wheel in column %d does not turn the list", at)
		}
	}
	if on := send(b, tea.MouseWheelMsg{X: b.listWidth() + margin, Y: 10, Button: tea.MouseWheelDown}); on.top != b.top {
		t.Error("the wheel over the detail turns the list")
	}
}

// The widths at which the board changes are two more in the terminal than in the board, which has all
// of the rows.
func TestTheSizesOfTheTerminal(t *testing.T) {
	m, _ := everyState(t)
	m.show(sessionsView)
	for width, want := range map[int]bool{119: false, 120: true} {
		if b := inTerminal(m, width, 40); b.detailWidth() > 0 != want {
			t.Errorf("%d columns have the detail: %v, want %v", width, !want, want)
		}
	}
	limits := toldNow(ofWindow("5h", 38, 5*time.Hour, 3*time.Hour))
	with := providersBoard(t, "Claude Codex", limits, limits)
	for width, want := range map[int]bool{91: false, 92: true} {
		if b := inTerminal(with, width, 40); b.cycles() != want {
			t.Errorf("%d columns have the usage: %v, want %v", width, !want, want)
		}
	}
	for height, want := range map[int]int{9: 9, 10: 10, 23: 23, 24: 24, 25: 25, 26: 26, 40: 40} {
		if b := inTerminal(m, 120, height); b.height != want {
			t.Errorf("of %d rows the board has %d, want %d", height, b.height, want)
		}
	}
}

// A pane can be made as narrow as a column, whichever view is up, and with no card or no session in it.
func TestTheNarrowestTerminals(t *testing.T) {
	none, _ := newBoard(t, nil, Options{})
	cards, _ := newBoard(t, map[string]string{"P-001 one": "active"}, Options{})
	sessions, _ := listBoard(t)
	for name, m := range map[string]model{"no card": none, "a card": cards, "sessions": sessions, "their cards": onProjects(sessions)} {
		for width := 1; width <= 10; width++ {
			for _, height := range []int{1, 10, 24} {
				if inTerminal(m, width, height).View().Content == "" {
					t.Errorf("%s: %dx%d is empty", name, width, height)
				}
			}
		}
	}
}

// The names of the header are on the second row of the terminal in both views, so going from one to
// the other moves nothing of it. On the sessions an empty row is under the pills, and the list, the
// detail and the rule between them start on the row after that one. The one line of a low terminal has
// what is under it on the next row.
func TestTheHeaderStaysAndTheListIsApart(t *testing.T) {
	week := ofWindow("All models", 41, 7*aDay, 3*aDay)
	for _, limits := range [][]usage.Limit{nil, {week}, {week, week}, {week, week, week}, {week, week, week, week}} {
		m := providersBoard(t, "Claude", toldNow(limits...))
		m.drawn = nil
		for _, width := range []int{78, 120, 160} {
			for _, height := range []int{23, 24, 25, 26, 40} {
				b := inTerminal(m, width, height)
				b.show(projectsView)
				_, on := seenAt(t, b, "! ", 0)
				b.show(sessionsView)
				lines := strings.Split(ansi.Strip(b.View().Content), "\n")
				_, at := seenAt(t, b, "! ", 0)
				names, list, under := 1, 4, 3 // what is under the pills
				if height < 24 {
					names, list, under = 0, 1, 1
				}
				left := func(y int) string { return strings.TrimSpace(ansi.Cut(lines[y], 0, 40)) } // of the limits
				first := under
				for left(first) == "" {
					first++
				}
				if at != names || on != names || first != list {
					t.Fatalf("%d limits, %dx%d: the names are on row %d, and %d on the projects, want %d, and the list is on row %d, want %d:\n%s",
						len(limits), width, height, at, on, names, first, list, strings.Join(lines, "\n"))
				}
				if width < 120 {
					continue
				}
				x := margin + b.listWidth()
				for y, want := range map[int]bool{list - 1: false, list: true} {
					if got := strings.Contains(ansi.Cut(lines[y], x, x+ruleWidth), "\u2502"); got != want {
						t.Errorf("%d limits, %dx%d: the rule is on row %d: %v", len(limits), width, height, y, got)
					}
				}
				named := list
				if b.buttonsAt(b.bodyHeight()) == headLines {
					named++
				}
				if detail := strings.TrimSpace(ansi.Cut(lines[named], x+ruleWidth, width)); !strings.Contains(detail, titleOf(*b.selected())) {
					t.Errorf("%d limits, %dx%d: the detail has %q on row %d", len(limits), width, height, detail, named)
				}
			}
		}
	}
}
