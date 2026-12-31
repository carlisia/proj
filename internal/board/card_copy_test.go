package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// copyCards is everyState with a clipboard of its own, and what is on that.
func copyCards(t *testing.T) (m model, clipboard *string, opened *[]string) {
	t.Helper()
	m, opened = everyState(t)
	clipboard = new(string)
	m.opts.Copy = func(text string) error { *clipboard = text; return nil }
	return m, clipboard, opened
}

// cardCell returns the first cell of a text on the board, and its last.
func cardCell(t *testing.T, m model, text string) (x, last, y int) {
	t.Helper()
	x, y = point(t, m, text)
	return x, x + ansi.StringWidth(text) - 1, y
}

// A drag over a card copies the text that it went over, from any card, selected before or not, and
// in either direction. The state and the time are copied where the drag covers them.
func TestADragCopiesTextOfACard(t *testing.T) {
	base, clipboard, opened := copyCards(t)
	for _, tt := range []struct{ card, from, to, want, says string }{
		{"ask", "Paint", "green?", "Paint it green?", "1 line"},
		{"ask", "ask  ", "asks 5m", "ask ! asks 5m", "1 line"},
		{"ask", "Paint", "main", "Paint it green?\n& measure\nA1 shed/ @ main", "3 lines"},
		{"ask", "measure", "shed/", "measure\nA1 shed/", "2 lines"},
		{"commit", "feat", "index", "feat: Add the index", "1 line"},
		{"commit", "$ commit", "ready", "$ commit ready", "1 line"},
		{"fail", "API", "529", "API Error: 529", "1 line"},
		{"sign", "sign  ", "again", "sign ! asks 5m\nSign in again", "2 lines"},
		{"read", "It is", "notes.", "It is all in the notes.", "1 line"},
		{"work", "Kneading", "watch", "Kneading now.\n& watch", "2 lines"},
		{"rest", "We filed", "Send them", "We filed the forms.\nSend them", "2 lines"},
		{"rest", "Goal", "Send them", "Goal: We filed the forms.\nNext: Send them", "2 lines"},
		{"mute", "mute", "report", "mute ? no report", "1 line"},
	} {
		for _, picked := range []string{tt.card, "read", "shut"} {
			m := pick(t, base, picked)
			top := slices.IndexFunc(strings.Split(ansi.Strip(m.render()), "\n"), func(line string) bool {
				return strings.Contains(line, "\u2502 "+tt.card+" ") || strings.Contains(line, "\u2503 "+tt.card+" ")
			})
			cell := func(text string) (x, last, y int) {
				t.Helper()
				lines := strings.Split(ansi.Strip(m.render()), "\n")
				column := ansi.StringWidth(lines[top][:strings.Index(lines[top], " "+tt.card+" ")])
				for y := top; y < top+9; y++ {
					if before, _, found := strings.Cut(ansi.TruncateLeft(lines[y], column, ""), text); found {
						x = column + ansi.StringWidth(before)
						return x, x + ansi.StringWidth(text) - 1, y
					}
				}
				t.Fatalf("no %q on the card %s", text, tt.card)
				return 0, 0, 0
			}
			x, _, y := cell(tt.from)
			_, last, end := cell(tt.to)
			for _, way := range [][4]int{{x, y, last, end}, {last, end, x, y}} {
				*clipboard = ""
				held := pressAt(m, way[0], way[1])
				if held.selected() == nil || !strings.HasSuffix(held.selected().Name, " "+tt.card) {
					t.Errorf("a press on %s selects %v", tt.card, held.selected())
				}
				held = dragTo(held, way[2], way[3])
				if plain, was := body(held), body(m); plain != unheavy(was) {
					t.Errorf("%s with %s selected: the drag moves text:\n%s\nfrom\n%s", tt.card, picked, plain, was)
				}
				if shown := strings.Join(strings.Fields(strings.Join(selected(held), " ")), " "); shown != strings.Join(strings.Fields(tt.want), " ") {
					t.Errorf("%s with %s selected: %q shows as selected, want %q", tt.card, picked, shown, tt.want)
				}
				done := letGoAt(held, way[2], way[3])
				if *clipboard != tt.want || done.message != "copied "+tt.says || done.copying != nil {
					t.Errorf("%s with %s selected: from %q to %q copies %q and says %q, want %q", tt.card, picked, tt.from, tt.to, *clipboard, done.message, tt.want)
				}
			}
		}
	}
	if len(*opened) > 0 {
		t.Errorf("a drag opened %v", *opened)
	}
}

var thin = strings.NewReplacer("\u250e", "\u256d", "\u2503", "\u2502", "\u2516", "\u2570", "\u2510", "\u256e", "\u2518", "\u256f")

func unheavy(text string) string { return thin.Replace(text) }

// body returns the columns as text, whichever card is selected in them.
func body(m model) string {
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	return unheavy(strings.Join(lines[m.headerHeight():m.headerHeight()+m.bodyHeight()], "\n"))
}

// A text that takes several rows is copied as one line, with what a break took between two of them, and
// one that the card cuts off as it shows.
func TestACopyFromANarrowCard(t *testing.T) {
	const said = "Kneading the dough \u6771\u4eac for the second time, since it did not rise in the cold kitchen at all last night."
	m, clipboard, _ := copyCards(t)
	since := time.Now().Add(-5 * time.Minute)
	m = update(m, sessionsMsg{
		sessions: map[string]sessions.OpenSession{"s006": {Label: "B2 - work", State: "working", Since: since}},
		did:      map[string]claude.Activity{"s006": {Text: said, Dir: "/code/bread", Branch: "main"}},
	})
	for i := range m.all {
		if strings.HasSuffix(m.all[i].Name, " work") {
			m.all[i].Name = "P-006 a loaf of bread for the whole long week"
		}
	}
	m.place(m.all)
	for _, width := range []int{28, 40, 62, 90, 160} {
		m := update(m, tea.WindowSizeMsg{Width: width, Height: 40})
		m = pick(t, m, "week")
		x, _, y := cardCell(t, m, "a loaf")
		_, last, end := cardCell(t, m, "main")
		held := dragTo(pressAt(m, x, y), last, end)
		letGoAt(held, last, end)
		lines := strings.Split(*clipboard, "\n")
		if len(lines) != 3 && len(lines) != 4 || !strings.HasPrefix(lines[0], "a loaf of bread for") || lines[len(lines)-1] != "B2 bread/ @ main" {
			t.Errorf("%d columns: %q", width, *clipboard)
			continue
		}
		text := lines[len(lines)-2]
		if start, isCut := strings.CutSuffix(text, "..."); text != said && (!isCut || !strings.HasPrefix(said, start)) {
			t.Errorf("%d columns: the text is copied as %q", width, text)
		}
		if strings.ContainsAny(*clipboard, "\u2502\u2503\u200b\u2060\u2062\u2063\u2064") {
			t.Errorf("%d columns: layout is copied: %q", width, *clipboard)
		}
	}

	// A wide character is whole wherever in it the drag ends.
	m = update(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	x, last, y := cardCell(t, m, "\u6771")
	for _, at := range [][2]int{{x, last}, {last, last + 1}, {last, x}} {
		letGoAt(dragTo(pressAt(m, at[0], y), at[1], y), at[1], y)
		if !strings.HasPrefix(*clipboard, "\u6771") {
			t.Errorf("from %d to %d: %q", at[0], at[1], *clipboard)
		}
	}
}

// Outside the card a selection goes to the nearest cell of it, on another card too, and scrolls
// nothing. The rows that the board has no room for are not in it.
func TestADragOutOfACard(t *testing.T) {
	m, clipboard, _ := copyCards(t)
	x, _, y := cardCell(t, m, "Paint")
	_, _, top := cardCell(t, m, "asks 5m")
	for _, tt := range []struct {
		to   [2]int
		want string
	}{
		{[2]int{x, m.height - 1}, "Paint it green?\n& measure\nA"},
		{[2]int{m.width - 1, m.height - 1}, "Paint it green?\n& measure\nA1 shed/ @ main"},
		{[2]int{m.width - 1, y}, "Paint it green?"},
		{[2]int{m.width - 1, top - 1}, "m\nP"}, // the end of the title, which is before the press
		{[2]int{0, 0}, "ask ! asks 5m\nP"},
	} {
		held := dragTo(pressAt(m, x, y), tt.to[0], tt.to[1])
		if done := letGoAt(held, tt.to[0], tt.to[1]); *clipboard != tt.want || done.selected().Name != "P-001 ask" {
			t.Errorf("to %v: %q with %s selected, want %q", tt.to, *clipboard, done.selected().Name, tt.want)
		}
	}

	// A card that is cut off at the bottom of its column, and the wheel over it.
	low := pick(t, update(m, tea.WindowSizeMsg{Width: 160, Height: 11}), "ask")
	shown := ansi.Strip(low.render())
	if strings.Contains(shown, "shed/ @ main") {
		t.Fatalf("the card shows whole:\n%s", shown)
	}
	x, _, y = cardCell(t, low, "ask  ")
	held := dragTo(pressAt(low, x, y), low.width-1, low.height-1)
	turned := update(held, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	if body(turned) != body(held) {
		t.Error("the wheel scrolls the cards during a drag")
	}
	letGoAt(turned, low.width-1, low.height-1)
	for _, line := range strings.Split(*clipboard, "\n") {
		if words := strings.Fields(line); !strings.Contains(shown, words[len(words)-1]) {
			t.Errorf("%q is copied and does not show in\n%s", line, shown)
		}
	}
}

// A drag that comes back to the cell of the press selects nothing, and so does one that begins on the
// button. Neither opens anything, and a click on the button does.
func TestADragThatSelectsNothing(t *testing.T) {
	m, clipboard, opened := copyCards(t)
	m = pick(t, m, "ask")
	*clipboard = "as it was"
	x, _, y := cardCell(t, m, "Paint")
	back := dragTo(dragTo(pressAt(m, x, y), x+9, y+1), x, y)
	if shown := selected(back); len(shown) > 0 {
		t.Errorf("back on the cell of the press %q is selected", shown)
	}
	if done := letGoAt(back, x, y); done.opens > 0 || done.message != "" {
		t.Errorf("a drag that came back opens %d and says %q", done.opens, done.message)
	}
	bx, _, by := cardCell(t, m, answerButton)
	for _, to := range [][2]int{{bx + 1, by}, {x, y}, {bx + 60, by - 3}} {
		held := dragTo(pressAt(m, bx, by), to[0], to[1])
		if shown := selected(held); len(shown) > 0 || held.copying != nil {
			t.Errorf("a drag from the button to %v selects %q", to, shown)
		}
		if done := letGoAt(held, to[0], to[1]); done.opens > 0 || done.message != "" {
			t.Errorf("a drag from the button to %v opens %d and says %q", to, done.opens, done.message)
		}
	}
	if *clipboard != "as it was" || len(*opened) > 0 {
		t.Errorf("%q is on the clipboard, and %v were opened", *clipboard, *opened)
	}
	for _, at := range [][2]int{{bx, by}, {x, y}} {
		if done, _ := pressAt(m, at[0], at[1]).Update(tea.MouseReleaseMsg{X: at[0], Y: at[1], Button: tea.MouseLeft}); done.(model).opens != 1 {
			t.Errorf("a click at %v does not open the card", at)
		}
	}
}

// While text is selected on a card, neither a look nor a message moves or changes it. The board has
// what is new once the button is let go.
func TestALookDuringADragOnACard(t *testing.T) {
	m, clipboard, opened := copyCards(t)
	for i := range m.all {
		m.all[i].Status = project.Active
	}
	m.place(m.all)
	m = pick(t, m, "ask")
	for _, size := range [][2]int{{160, 80}, {40, 80}, {62, 24}} {
		m := update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.report("a message\nof more\nlines", nil)
		m.settle()
		x, _, y := cardCell(t, m, "Paint")
		held := dragTo(pressAt(m, x, y), x+7, y)
		was := selected(held)
		rows := strings.Split(body(held), "\n")

		next := map[string]sessions.OpenSession{"s001": {Label: "A1 - ask", State: "working", Since: time.Now()}}
		for i := range 8 {
			next[fmt.Sprintf("s%03d", i+2)] = sessions.OpenSession{Label: fmt.Sprintf("C%d - other", i), State: "blocked", Message: "Now what?", Since: time.Now()}
		}
		after := update(held, sessionsMsg{sessions: next})
		after.report("something else\nin the footer\nof the board\nat length", nil)
		now := strings.Split(body(after), "\n")
		if room := min(len(rows), len(now)); !slices.Equal(now[:room], rows[:room]) || !slices.Equal(selected(after), was) || len(was) != 1 {
			t.Errorf("%v: a look changes the cards, with %q selected and then %q:\n%s", size, was, selected(after), strings.Join(now, "\n"))
		}
		done := letGoAt(after, x+7, y)
		if *clipboard != "Paint it" {
			t.Errorf("%v: %q is copied", size, *clipboard)
		}
		if text := ansi.Strip(done.render()); strings.Contains(text, "Paint it green?") || done.selected().Name != "P-001 ask" {
			t.Errorf("%v: after the release the board has the old card, or %s selected:\n%s", size, done.selected().Name, text)
		}
		// A key or another size ends the selection.
		if on := update(held, tea.KeyPressMsg{Code: 'j', Text: downKey}); on.copying != nil {
			t.Errorf("%v: a key leaves the selection", size)
		}
		if on := update(held, tea.WindowSizeMsg{Width: size[0] + 1, Height: size[1]}); on.copying != nil {
			t.Errorf("%v: another size leaves the selection", size)
		}
	}
	if len(*opened) > 0 {
		t.Errorf("%v were opened", *opened)
	}
}

// A question in the footer goes with the press on another card: a yes is never for that one.
func TestAPressOnACardEndsTheQuestion(t *testing.T) {
	m, _ := allBoard(t, openIn("n"), three)
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[2:5]
	}
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s005": {State: "idle"}, "s004": {State: "idle"}}})
	m = press(clickOn(t, m, "kiln"), inactiveKey)
	if m.aimed.key == "" {
		t.Fatal("nothing is asked")
	}
	x, y := point(t, m, "press ")
	if held := pressAt(m, x, y); held.aimed.key != "" || held.selected().Name != "P-005 press" {
		t.Errorf("a press on another card leaves the question, with %s selected", held.selected().Name)
	}
}
