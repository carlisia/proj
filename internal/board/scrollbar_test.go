package board

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// barsAt returns where a drawing has the marks of scroll bars: the rows by their column.
func barsAt(drawing string) map[int][]int {
	bars := map[int][]int{}
	withBars(ansi.Strip(drawing), func(x, y int) { bars[x] = append(bars[x], y) })
	return bars
}

// A bar is in its area, goes on from place to place as what shows does, and is at an end of the
// area where that is at an end, and only there.
func TestTheMarkOfAScrollBar(t *testing.T) {
	for rows := 1; rows <= 40; rows++ {
		for _, all := range []int{rows - 1, rows, rows + 1, rows + 2, 2 * rows, 10*rows + 3, 1000 + rows} {
			if all <= rows {
				if got := barOf(rows, all, rows, 0); got != (bar{}) {
					t.Errorf("%d lines in %d rows have a bar: %v", all, rows, got)
				}
				continue
			}
			was := bar{}
			for first := 0; first <= all-rows; first++ {
				b := barOf(rows, all, rows, first)
				size := b.to - b.from
				if b.from < 0 || b.to > rows || size < 1 || size != max(1, rows*rows/all) {
					t.Fatalf("%d lines in %d rows from line %d: the bar is %v", all, rows, first, b)
				}
				if b.from < was.from {
					t.Errorf("%d lines in %d rows: from line %d the bar goes back from %v to %v", all, rows, first, was, b)
				}
				// With a single place between the ends, or none, the bar cannot tell them all apart.
				if rows-size > 1 && (first == 0) != (b.from == 0) || rows-size > 1 && (first == all-rows) != (b.to == rows) {
					t.Errorf("%d lines in %d rows from line %d: the bar is %v", all, rows, first, b)
				}
				was = b
			}
			if rows > 1 && (barOf(rows, all, rows, 0).from != 0 || was.to != rows) {
				t.Errorf("%d lines in %d rows: the bar goes from %v to %v", all, rows, barOf(rows, all, rows, 0), was)
			}
		}
	}
	if got := barOf(0, 10, 0, 0); got != (bar{}) {
		t.Errorf("an area without rows has the bar %v", got)
	}
}

// The last message has its bar in the column past its text: in the margin of the terminal, or on
// the board where that is wider than the text gets.
func TestTheScrollBarOfTheMessage(t *testing.T) {
	m, _ := scrollBoard(t, numbered(300))
	for _, size := range []struct{ width, column int }{{160, 159}, {219, 201}} {
		b := inTerminal(m, size.width, 42)
		_, heading := seenAt(t, b, saidHeading, 0)
		_, rows := saidPart(t, b.model)
		start, end := heading+2, heading+2+len(rows)
		at := func(when string, from, to int) {
			t.Helper()
			drawn := b.View().Content
			got := barsAt(drawn)[size.column]
			if len(got) == 0 || got[0] < start || got[len(got)-1] >= end || (got[0] == start) != (from == 0) || (got[len(got)-1] == end-1) != (to == 0) {
				t.Errorf("%d columns, %s: the bar is in rows %v of %d to %d", size.width, when, got, start, end)
			}
			if len(barsAt(drawn)) != 1 {
				t.Errorf("%d columns, %s: there are bars in %v", size.width, when, barsAt(drawn))
			}
		}
		at("at the end", 1, 0)
		b = send(b, tea.KeyPressMsg{Code: 'K', Text: "K"})
		at("a line up", 1, 1)
		for range 300 {
			b = send(b, tea.KeyPressMsg{Code: 'K', Text: "K"})
		}
		at("at the top", 0, 1)
		b = send(b, tea.KeyPressMsg{Code: 'J', Text: "J"})
		at("a line down", 1, 1)
	}

	// One line more than fits has a bar that leaves one row free, and as many as fit have none.
	_, rows := saidPart(t, m)
	whole, _ := scrollBoard(t, numbered(len(rows)))
	over, _ := scrollBoard(t, numbered(len(rows)+1))
	if bars := barsAt(inMargins{model: whole}.View().Content); len(bars) != 0 {
		t.Errorf("a message that shows whole has the bars %v", bars)
	}
	if bars := barsAt(inMargins{model: over}.View().Content)[161]; len(bars) != len(rows)-1 {
		t.Errorf("with a line more than fits the bar has %d of %d rows", len(bars), len(rows))
	}
	// A higher board has room for all of it, and a lower one has a bar again.
	b := inTerminal(over, 162, 42)
	if bars := barsAt(b.View().Content); len(bars) != 0 {
		t.Errorf("in a row more the bars are %v", bars)
	}
	if bars := barsAt(send(b, tea.WindowSizeMsg{Width: 162, Height: 30}).View().Content)[161]; len(bars) == 0 {
		t.Error("back in fewer rows the message has no bar")
	}
}

// The list has its bar in the last column of its rows, which is empty, on the ground of the row
// that is selected. No row is another for it, and an empty column parts it from the rule.
func TestTheScrollBarOfTheList(t *testing.T) {
	m, _ := listBoard(t)
	for _, width := range []int{100, 160} {
		for _, ground := range []color.Color{nil, color.Black, color.White} {
			on := update(m, tea.WindowSizeMsg{Width: width, Height: 16})
			on.background, on.drawn = ground, &drawn{}
			column := on.rowWidth() - 1
			for i := range on.rows {
				got := barsAt(on.render())
				rows := got[column]
				_, from, to := on.onScreen()
				top, bottom := on.headerHeight(), on.headerHeight()+on.bodyHeight()-1
				if len(rows) == 0 || (rows[0] == top) != (from == 0) || (rows[len(rows)-1] == bottom) != (to == len(on.rows)) {
					t.Errorf("%d columns: with rows %d to %d of %d the bar is in %v", width, from, to, len(on.rows), got)
				}
				cells := screenCells(on.render())
				for _, y := range rows {
					at := cells[y][len([]rune(ansi.Truncate(ansi.Strip(strings.Split(on.render(), "\n")[y]), column, "")))]
					if before := cells[y][column-1]; at.text != barMark || at.ground != before.ground {
						t.Errorf("%d columns on %v: the bar has %+v beside %+v", width, ground, at, before)
					}
				}
				entries, _, _ := on.onScreen()
				text := listText(on)
				for _, e := range entries[from:to] {
					for _, line := range strings.Split(ansi.Strip(e.text), "\n") {
						if !strings.Contains(text, strings.TrimRight(line, " ")) {
							t.Errorf("%d columns: row %d lacks %q:\n%s", width, i, line, text)
						}
					}
				}
				on = press(on, downKey)
			}
		}
	}
	if bars := barsAt(update(m, tea.WindowSizeMsg{Width: 100, Height: 60}).render()); len(bars) != 0 {
		t.Errorf("a list that shows whole has the bars %v", bars)
	}
}

// Each column of the projects that has more cards than show has its bar in the gap after it, or in
// the margin, and leaves the outlines of the cards alone.
func TestTheScrollBarsOfTheProjects(t *testing.T) {
	cards, _ := everyState(t)
	for _, size := range [][2]int{{222, 26}, {122, 26}, {62, 26}} {
		b := inTerminal(onItsOwn(cards), size[0], size[1])
		for range 12 {
			bars := barsAt(b.View().Content)
			want := map[int]bool{}
			for _, l := range b.lanes() {
				drawn, from, to := b.visible(l)
				if to-from == len(drawn) {
					continue
				}
				column := margin + min(l.x+l.width-columnGap+1, b.width)
				want[column] = true
				rows, top, bottom := bars[column], b.headerHeight()+2, b.headerHeight()+b.bodyHeight()-1
				if len(rows) == 0 || (rows[0] == top) != (from == 0) || (rows[len(rows)-1] == bottom) != (to == len(drawn)) {
					t.Errorf("%v: with cards %d to %d of %d the bar is in rows %v of %d to %d", size, from, to, len(drawn), rows, top, bottom)
				}
			}
			if len(want) == 0 || len(want) != len(bars) {
				t.Errorf("%v: there are bars in %v, want them in %v", size, bars, want)
			}
			// Without its bars the board has what the columns have.
			plain := unbarred(ansi.Strip(b.View().Content))
			for _, l := range b.lanes() {
				drawn, from, to := b.visible(l)
				for _, line := range strings.Split(ansi.Strip(strings.Join(drawn[from:to], "\n")), "\n") {
					if line = strings.TrimRight(line, " "); l.x+l.width-columnGap <= b.width && !strings.Contains(plain, line) {
						t.Errorf("%v: the board lacks %q", size, line)
					}
				}
			}
			b = send(b, tea.KeyPressMsg{Code: 'j', Text: "j"})
		}
	}
}

// The listing of the keys has its bar in the padding of its frame, beside the lines that scroll.
func TestTheScrollBarOfTheListing(t *testing.T) {
	m := openedHelp(t, update(helpBoards(t)["projects"], tea.WindowSizeMsg{Width: 100, Height: 24}))
	column := (100-helpWidth)/2 + helpWidth - 2
	room, most := m.helpRoom()
	for top := range most + 1 {
		rows := barsAt(m.render())[column]
		if len(rows) == 0 || (rows[0] == 2) != (top == 0) || (rows[len(rows)-1] == 1+room) != (top == most) {
			t.Errorf("from line %d of %d the bar is in rows %v", top, most, rows)
		}
		m, _ = m.handle(tea.KeyPressMsg{Code: 'j', Text: downKey})
	}
	if tall := update(m, tea.WindowSizeMsg{Width: 160, Height: 40}); len(barsAt(tall.render())) != 0 {
		t.Errorf("a listing that shows whole has a bar:\n%s", ansi.Strip(tall.render()))
	}
}

// A bar is quieter than the lesser text, and not in the color of a state. On the ground of what is
// selected it is as the lesser text is, which reads there.
func TestAScrollBarIsQuiet(t *testing.T) {
	m, _ := scrollBoard(t, numbered(300))
	for background, want := range map[color.Color]lipgloss.Style{nil: dim, color.Black: normal.Foreground(rail.dark), color.White: normal.Foreground(rail.light)} {
		m.background = background
		if line := m.barred("a", 3, nil); line != "a  "+want.Render(barMark) {
			t.Errorf("on %v the bar is drawn %q", background, line)
		}
		if line := m.barred("a", 3, m.deepGround()); line != "a  "+over(m.deepGround())(m.muted()).Render(barMark) {
			t.Errorf("on %v the bar is drawn %q on what is selected", background, line)
		}
	}
}
