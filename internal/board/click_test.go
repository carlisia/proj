package board

import (
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
)

// pointed sends a press at the first place, a movement to each of the others, and a release at the
// last one. It returns the board, and whether that opens something.
func pointed(b inMargins, places ...[2]int) (inMargins, bool) {
	b = send(b, tea.MouseClickMsg{X: places[0][0], Y: places[0][1], Button: tea.MouseLeft})
	last := places[0]
	for _, at := range places[1:] {
		b, last = send(b, tea.MouseMotionMsg{X: at[0], Y: at[1], Button: tea.MouseLeft}), at
	}
	next, _ := b.Update(tea.MouseReleaseMsg{X: last[0], Y: last[1], Button: tea.MouseLeft})
	return next.(inMargins), next.(inMargins).opens > b.opens
}

// Only a click opens a session: the button is let go on the cell where it was pressed, and the
// pointer never left that. Anything else selects what the press was on.
func TestOnlyAClickOpens(t *testing.T) {
	cards, opened := everyState(t)
	rows, inList := listBoard(t)
	for name, tt := range map[string]struct {
		m              model
		on, other      string // two texts to press on
		picked, second func(m model) bool
	}{
		"a card": {
			cards, "Kneading now.", "Paint it green?",
			func(m model) bool { return m.selected().Name == "P-006 work" }, func(m model) bool { return m.selected().Name == "P-001 ask" },
		},
		"a project without a session": {
			cards, "shut", "past",
			func(m model) bool { return m.selected().Name == "P-009 shut" }, func(m model) bool { return m.selected().Name == "P-010 past" },
		},
		"a row": {
			rows, "o tax forms", "x failed",
			func(m model) bool { return chosenTab(m) == "A1" }, func(m model) bool { return chosenTab(m) == "C1" },
		},
	} {
		b := inTerminal(onItsOwn(tt.m), 162, 60)
		x, y := seenAt(t, b, tt.other, b.headerHeight())
		b, _ = pointed(b, [2]int{x, y})
		x, y = seenAt(t, b, tt.on, b.headerHeight())
		at := func(right, down int) [2]int { return [2]int{x + right, y + down} }

		// It is not selected yet.
		for _, way := range [][][2]int{{at(0, 0)}, {at(0, 0), at(1, 0)}, {at(0, 0), at(1, 0), at(0, 0)}} {
			if on, opens := pointed(b, way...); opens || !tt.picked(on.model) {
				t.Errorf("%s: the way %v opens: %v, or leaves it out of the selection", name, way, opens)
			}
		}
		b, _ = pointed(b, at(0, 0))
		x, y = seenAt(t, b, tt.on, b.headerHeight())
		for _, way := range [][][2]int{{at(0, 0)}, {at(0, 0), at(0, 0)}} { // also where the terminal reports the same cell again
			if _, opens := pointed(b, way...); !opens {
				t.Errorf("%s: a click does not open it", name)
			}
		}
		for _, way := range [][][2]int{
			{at(0, 0), at(1, 0)}, {at(0, 0), at(0, 1)}, {at(0, 0), at(1, 0), at(0, 0)}, {at(0, 0), at(60, 5), at(0, 0)}, {at(0, 0), at(60, 5)}, {at(0, 0), {0, 0}},
		} {
			on, opens := pointed(b, way...)
			if opens || !tt.picked(on.model) {
				t.Errorf("%s: the way %v opens: %v, or takes the selection off it", name, way, opens)
			}
			if _, opens = pointed(on, at(0, 0)); !opens {
				t.Errorf("%s: a click after the way %v does not open it", name, way)
			}
		}
		// The release alone is somewhere else, as when the terminal reports no movement.
		on := send(b, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		if on = send(on, tea.MouseReleaseMsg{X: x + 1, Y: y, Button: tea.MouseLeft}); on.opens > b.opens {
			t.Errorf("%s: a release beside the press opens it", name)
		}
		// Another one is selected by a press alone.
		x, y = seenAt(t, b, tt.other, b.headerHeight())
		if on, opens := pointed(b, at(0, 0), at(-1, 0)); opens || !tt.second(on.model) {
			t.Errorf("%s: a press on another one opens: %v, or does not select it", name, opens)
		}
	}
	if len(*opened)+len(*inList) > 0 {
		t.Errorf("%v and %v were opened", *opened, *inList)
	}
}

// The margin counts as the edge of the board for a press, and is still a cell of its own.
func TestAPressThatSlipsIntoTheMarginOpensNothing(t *testing.T) {
	rows, _ := listBoard(t)
	b := inTerminal(rows, 162, 60)
	_, y := seenAt(t, b, "o tax forms", b.headerHeight())
	b, _ = pointed(b, [2]int{1, y})
	if _, opens := pointed(b, [2]int{1, y}); !opens {
		t.Fatal("a click in the first column of the board does not open the row")
	}
	for _, way := range [][][2]int{{{1, y}, {0, y}}, {{1, y}, {0, y}, {1, y}}, {{0, y}, {1, y}}} {
		if _, opens := pointed(b, way...); opens {
			t.Errorf("the way %v opens the row", way)
		}
	}
}

// A press can move what it is on, when it selects another card or takes the message in the footer
// down. It selects what was under the pointer, and is a click all the same while that stays there.
func TestAClickThatMovesTheCardsOpens(t *testing.T) {
	cards, _ := everyState(t)
	for i := range cards.all {
		cards.all[i].Status = project.Backlog
	}
	cards.place(cards.all)
	cards = update(cards, tea.WindowSizeMsg{Width: 100, Height: 24})
	rows, _ := listBoard(t)
	rows = update(rows, tea.WindowSizeMsg{Width: 100, Height: 16})
	under := map[string]func(m model, y int) string{ // the key of what is on a line
		"cards": func(m model, y int) string {
			if column, card := m.at(20, y); card >= 0 {
				return key(m.cards[column][card])
			}
			return ""
		},
		"rows": func(m model, y int) string {
			if row, _ := m.rowAt(5, y); row >= 0 {
				return key(m.rows[row].target)
			}
			return ""
		},
	}
	for name, m := range map[string]model{"cards": press(cards, lastKey), "rows": press(rows, lastKey)} {
		x := map[string]int{"cards": 20, "rows": 5}[name]
		moved := 0
		m.report("a message\nof more\nlines\nthan one", nil)
		m.settle()
		for y := m.headerHeight(); y < m.headerHeight()+m.bodyHeight(); y++ {
			at := tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
			on := update(m, at)
			is := under[name](m, y)
			if is == "" {
				continue
			}
			if on.current() != is {
				t.Errorf("%s: a press on line %d selects %s, want %s", name, y, on.current(), is)
			}
			if under[name](on, y) != is {
				moved++
			}
			if is != m.current() {
				continue
			}
			if _, cmd := on.Update(tea.MouseReleaseMsg(at)); cmd == nil {
				t.Errorf("%s: a click on line %d does not open what is selected", name, y)
			}
		}
		if moved == 0 {
			t.Errorf("%s: no press moved anything", name)
		}
	}
}

// Dragging moves no card, to another column or place.
func TestADragMovesNoCard(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "backlog", "P-003 c": "backlog", "P-004 d": "active"}, Options{})
	b := inTerminal(m, 122, 30)
	files := func() (all []string) {
		for _, name := range []string{"P-001 a", "P-002 b", "P-003 c", "P-004 d"} {
			text, err := os.ReadFile(root + "/" + name + "/README.md")
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, string(text))
		}
		return all
	}
	was := files()
	x, y := seenAt(t, b, "  c ", b.headerHeight())
	for _, to := range [][2]int{{x, y + 1}, {x, y + 2}, {x + 35, y}, {x + 60, y + 4}, {0, y}, {1, y + 8}, {121, y}} {
		held := send(b, tea.MouseClickMsg{X: x + 2, Y: y, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: to[0], Y: to[1], Button: tea.MouseLeft})
		if held.message != "" || !strings.Contains(ansi.Strip(held.View().Content), "UNSORTED 0") {
			t.Errorf("a card held over %v: the board says %q, or has a card in Unsorted", to, held.message)
		}
		on, _ := pointed(b, [2]int{x + 2, y}, to)
		if on.selected().Name != "P-003 c" || on.message != "" || !slices.Equal(fullOrder(on.model, backlog), fullOrder(b.model, backlog)) {
			t.Errorf("a drag to %v: %s is selected in %v, and the board says %q", to, on.selected().Name, fullOrder(on.model, backlog), on.message)
		}
	}
	if !slices.Equal(files(), was) {
		t.Error("a drag wrote a project")
	}
}
