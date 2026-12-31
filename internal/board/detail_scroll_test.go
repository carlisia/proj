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

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/rex"
)

// numbered returns a message of so many lines, each a row of the detail that says which it is.
func numbered(lines int) []string {
	var said []string
	for i := range lines {
		said = append(said, fmt.Sprintf("Line %d of it.", i+1))
	}
	return said
}

// scrollBoard returns the detail's world in 160 columns and 40 rows with the session in tab A10
// selected, whose last message has these lines, and the look that found that.
func scrollBoard(t *testing.T, said []string) (model, sessionsMsg) {
	t.Helper()
	look := detailLook()
	look.did["s4"] = claude.Activity{Text: "It is done.", Said: said, SaidAt: time.Now().Add(-5*time.Minute - time.Second)}
	m := update(detailBoard(t), tea.WindowSizeMsg{Width: 160, Height: 40})
	return detailOn(t, update(m, look), "A10"), look
}

// panel returns the detail as the board has it, without its styles.
func panel(m model) []string { return detailLines(m, m.detailWidth()-ruleWidth, m.bodyHeight()) }

// saidPart returns the heading of the message in the detail, and the rows under it.
func saidPart(t *testing.T, m model) (heading string, rows []string) {
	t.Helper()
	detail := panel(m)
	at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, "  "+saidHeading) })
	if at < 0 {
		t.Fatalf("the detail has no message:\n%s", strings.Join(detail, "\n"))
	}
	rows, _ = saidText(t, detail)
	return strings.Join(strings.Fields(detail[at]), " "), rows
}

// wheelAt turns the wheel by one, down or up, over the list or over the detail.
func wheelAt(m model, over string, button tea.MouseButton) model {
	x := 3
	if over == "detail" {
		x = m.listWidth() + 10
	}
	return update(m, tea.MouseWheelMsg{X: x, Y: m.headerHeight() + 5, Button: button})
}

// The last message scrolls a line at a time, by its keys and by the wheel over the detail, from
// its end up to its first line and back. All else in the detail stays.
func TestTheLastMessageScrolls(t *testing.T) {
	keys := func(key tea.KeyPressMsg) func(model) model {
		return func(m model) model { return update(m, key) }
	}
	wheel := func(button tea.MouseButton) func(model) model {
		return func(m model) model { return wheelAt(m, "detail", button) }
	}
	for by, tt := range map[string]struct{ up, down func(model) model }{
		"K and J":          {keys(tea.KeyPressMsg{Code: 'K', Text: "K"}), keys(tea.KeyPressMsg{Code: 'J', Text: "J"})},
		"shift+k, shift+j": {keys(tea.KeyPressMsg{Code: 'k', Mod: tea.ModShift}), keys(tea.KeyPressMsg{Code: 'j', Mod: tea.ModShift})},
		"shift and arrows": {keys(tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}), keys(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})},
		"the wheel":        {wheel(tea.MouseWheelUp), wheel(tea.MouseWheelDown)},
	} {
		m, _ := scrollBoard(t, numbered(300))
		first := m.render()
		heading, rows := saidPart(t, m)
		room := len(rows)
		is := func(when string, top int, want string) {
			t.Helper()
			got, shown := saidPart(t, m)
			if got != want || !slices.Equal(shown, numbered(300)[top:top+room]) {
				t.Errorf("%s, %s: under %q the message goes from %q to %q, want %q from line %d", by, when, got, shown[0], shown[len(shown)-1], want, top+1)
			}
		}
		end := 300 - room
		is("at first", end, fmt.Sprintf("%s %d earlier lines 5m ago", saidHeading, end))
		before := panel(m)
		m = tt.up(m)
		is("a line up", end-1, fmt.Sprintf("%s %d earlier lines, 1 below 5m ago", saidHeading, end-1))
		for i, line := range panel(m) {
			if strings.HasPrefix(line, "  "+saidHeading) {
				break
			}
			if line != before[i] {
				t.Errorf("%s: line %d of the detail is %q, and was %q", by, i, line, before[i])
			}
		}
		if chosenTab(m) != "A10" {
			t.Errorf("%s: the session in %s is selected", by, chosenTab(m))
		}
		for range end - 2 {
			m = tt.up(m)
		}
		is("under the first line", 1, fmt.Sprintf("%s 1 earlier line, %d below 5m ago", saidHeading, end-1))
		for range 5 {
			m = tt.up(m)
		}
		is("at the start", 0, fmt.Sprintf("%s %d lines below 5m ago", saidHeading, end))
		m = tt.down(m)
		is("a line down from the start", 1, fmt.Sprintf("%s 1 earlier line, %d below 5m ago", saidHeading, end-1))
		for range end + 5 {
			m = tt.down(m)
		}
		if m.render() != first {
			t.Errorf("%s: back at the end, the board is not as it was under %q:\n%s", by, heading, ansi.Strip(m.render()))
		}
		m = tt.up(m)
		is("up from the end again", end-1, fmt.Sprintf("%s %d earlier lines, 1 below 5m ago", saidHeading, end-1))
	}
}

// The heading counts the lines that the message is not read back to, also over the first of those
// that it is.
func TestAMessageThatIsNotReadWhole(t *testing.T) {
	m, look := scrollBoard(t, numbered(300))
	did := look.did["s4"]
	did.Earlier = 50
	look.did["s4"] = did
	m = update(m, look)
	heading, rows := saidPart(t, m)
	end := 300 - len(rows)
	if want := fmt.Sprintf("%s %d earlier lines 5m ago", saidHeading, end+50); heading != want {
		t.Errorf("at its end the heading is %q, want %q", heading, want)
	}
	for range end + 5 {
		m = press(m, "K")
	}
	heading, rows = saidPart(t, m)
	if want := fmt.Sprintf("%s 50 earlier lines, %d below 5m ago", saidHeading, end); heading != want || rows[0] != "Line 1 of it." {
		t.Errorf("at its top the heading is %q over %q, want %q", heading, rows[0], want)
	}
}

// The place in a message stays while the message is the same, and another session or another
// message comes up at its end.
func TestThePlaceInTheLastMessage(t *testing.T) {
	const up = 40
	scrolled := func(t *testing.T) (model, sessionsMsg, string) {
		m, look := scrollBoard(t, numbered(300))
		for range up {
			m = press(m, "K")
		}
		_, rows := saidPart(t, m)
		return m, look, rows[0]
	}
	// change returns a look in which the session of the message has changed.
	change := func(look sessionsMsg, by func(*rex.OpenSession, *claude.Activity)) sessionsMsg {
		now := detailLook()
		s, did := look.sessions["s4"], look.did["s4"]
		did.Said = slices.Clone(did.Said)
		by(&s, &did)
		now.sessions["s4"], now.did["s4"] = s, did
		return now
	}
	for what, tt := range map[string]struct {
		does  func(model, sessionsMsg) model
		stays bool
	}{
		"the same look": {func(m model, look sessionsMsg) model { return update(m, look) }, true},
		"it is read again": {func(m model, look sessionsMsg) model {
			return update(m, change(look, func(*rex.OpenSession, *claude.Activity) {}))
		}, true},
		"it goes to work, with workers and a goal": {func(m model, look sessionsMsg) model {
			return update(m, change(look, func(s *rex.OpenSession, did *claude.Activity) {
				s.State, s.Workers = "working", atWork("watch the tray", "npm run dev")
				did.Goal, did.Steps = "We fire the pots.", []claude.Step{{Text: "Read kiln.md"}}
			}))
		}, true},
		"a turn of the spinner": {func(m model, _ sessionsMsg) model { return update(m, spinMsg{}) }, true},
		"the listing of the keys, and back": {func(m model, _ sessionsMsg) model {
			return update(update(m, tea.KeyPressMsg{Code: '?', Text: "?"}), escPress)
		}, true},
		"the next session, and back": {func(m model, _ sessionsMsg) model { return press(m, "j", "k") }, false},
		"a click on another, and back": {func(m model, _ sessionsMsg) model {
			return detailOn(t, press(detailOn(t, m, "B1"), "z"), "A10")
		}, false},
		"another message": {func(m model, look sessionsMsg) model {
			return update(m, change(look, func(_ *rex.OpenSession, did *claude.Activity) {
				did.Said, did.SaidAt = append(did.Said, "And one more."), did.SaidAt.Add(time.Minute)
			}))
		}, false},
		"the same words, said again": {func(m model, look sessionsMsg) model {
			return update(m, change(look, func(_ *rex.OpenSession, did *claude.Activity) { did.SaidAt = did.SaidAt.Add(time.Minute) }))
		}, false},
		"other words of no known time": {func(m model, look sessionsMsg) model {
			return update(m, change(look, func(_ *rex.OpenSession, did *claude.Activity) { did.Said[299] = "Line 300, and the end." }))
		}, false},
	} {
		m, look, top := scrolled(t)
		m = tt.does(m, look)
		heading, rows := saidPart(t, m)
		if stays := rows[0] == top; stays != tt.stays || strings.Contains(heading, "below") != tt.stays {
			t.Errorf("%s: the message starts with %q under %q, and was at %q", what, rows[0], heading, top)
		}
	}
}

// What a session asks is over its message where the message ends with it. Clearing that, or an
// answer to it, moves nothing of what the user reads.
func TestThePlaceStaysAsAQuestionGoes(t *testing.T) {
	look := detailLook()
	did := look.did["s1"]
	did.Said = append(numbered(100), "", "Paint it green?")
	look.did["s1"] = did
	m := update(detailBoard(t), tea.WindowSizeMsg{Width: 160, Height: 40})
	m = press(update(m, look), "K", "K", "K")
	heading, rows := saidPart(t, m)
	if !strings.Contains(heading, ", 3 below") {
		t.Fatalf("three lines up, the heading is %q", heading)
	}
	if _, cleared := saidPart(t, press(m, clearKey)); cleared[0] != rows[0] {
		t.Errorf("once cleared the message starts with %q, and was at %q", cleared[0], rows[0])
	}
	s := look.sessions["s1"]
	s.State, s.Message, s.Kind = "working", "", ""
	look.sessions["s1"] = s
	if _, answered := saidPart(t, update(m, look)); answered[0] != rows[0] {
		t.Errorf("once answered the message starts with %q, and was at %q", answered[0], rows[0])
	}
}

// Another size of the board keeps the place in range: the rows are full, and a message that fits
// shows whole and without a count.
func TestResizingAScrolledMessage(t *testing.T) {
	said := numbered(60)
	for i := range said[:59] {
		said[i] += strings.Repeat(" And it goes on for some words more", i%4)
	}
	m, _ := scrollBoard(t, said)
	for range 100 {
		m = press(m, "K")
	}
	m = press(m, "J", "J", "J")
	for _, size := range [][2]int{{160, 40}, {300, 40}, {104, 40}, {160, 20}, {160, 14}, {160, 60}, {90, 30}, {60, 30}, {160, 40}} {
		m = update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		out := m.render()
		if m.detailWidth() == 0 || !strings.Contains(out, saidHeading) {
			m = press(m, "K", "J")
			continue
		}
		heading, rows := saidPart(t, m)
		if detail := panel(m); strings.Contains(heading, "below") && detail[len(detail)-2] == "" && rows[len(rows)-1] != "" {
			t.Errorf("at %v rows are empty under %q:\n%s", size, heading, strings.Join(detail, "\n"))
		}
	}
	if heading, _ := saidPart(t, m); !strings.HasPrefix(heading, saidHeading+" 3 earlier lines, ") {
		t.Errorf("back at the first size the heading is %q", heading)
	}
	m = update(m, tea.WindowSizeMsg{Width: 300, Height: 150})
	heading, rows := saidPart(t, m)
	if heading != saidHeading+" 5m ago" || !strings.HasPrefix(rows[0], "Line 1 ") || !strings.HasPrefix(rows[len(rows)-1], "Line 60 ") {
		t.Errorf("with room for all of it, the message goes from %q to %q under %q", rows[0], rows[len(rows)-1], heading)
	}
	// Scrolled to its last lines, a higher board has no room under them.
	m, _ = scrollBoard(t, numbered(300))
	m = update(press(m, "K"), tea.WindowSizeMsg{Width: 160, Height: 50})
	if heading, rows := saidPart(t, m); rows[len(rows)-1] != "Line 300 of it." || strings.Contains(heading, "below") {
		t.Errorf("on a higher board the message ends with %q under %q", rows[len(rows)-1], heading)
	}
}

// A message that fits does not scroll, and neither does a session without one or a board without
// room for the detail: the board stays as it is, to the byte, and says nothing.
func TestAShortMessageDoesNotScroll(t *testing.T) {
	exact, _ := scrollBoard(t, numbered(300))
	_, rows := saidPart(t, exact)
	for what, tt := range map[string]struct {
		said  []string
		width int
	}{
		"three lines":   {numbered(3), 160},
		"as many as go": {numbered(len(rows)), 160},
		"no message":    {nil, 160},
		"no detail":     {numbered(300), 80},
	} {
		m, _ := scrollBoard(t, tt.said)
		m = update(m, tea.WindowSizeMsg{Width: tt.width, Height: 40})
		before := m.render()
		for _, key := range []string{"K", "J", "shift+up", "shift+down"} {
			if m = press(m, key); m.render() != before {
				t.Errorf("%s: %s changes the board:\n%s", what, key, ansi.Strip(m.render()))
			}
		}
		if m.detailWidth() == 0 {
			continue
		}
		for _, button := range []tea.MouseButton{tea.MouseWheelUp, tea.MouseWheelDown} {
			if m = wheelAt(m, "detail", button); m.render() != before {
				t.Errorf("%s: the wheel changes the board:\n%s", what, ansi.Strip(m.render()))
			}
		}
	}
}

// A line of a message looks the same wherever the message is scrolled to: one of a fenced block
// is on its band, or indented where there is none, also where the block starts above.
func TestAScrolledMessageKeepsItsLook(t *testing.T) {
	said := numbered(20)
	for i := range 6 {
		said = append(said, "", "Run this, which is **bold** and `code`:", "", "```sh")
		for j := range 30 {
			said = append(said, fmt.Sprintf("echo %d.%d # **not bold**", i, j))
		}
		said = append(said, "```", "- and so on")
	}
	for _, background := range []tea.Msg{nil, tea.BackgroundColorMsg{Color: ansi.Black}} {
		m, _ := scrollBoard(t, said)
		if background != nil {
			m = update(m, background)
		}
		width := m.detailWidth() - ruleWidth
		rowsOf := func(height int) []string {
			drawn := strings.Split(detailDrawn(m, width, height), "\n")
			at := slices.IndexFunc(drawn, func(line string) bool { return strings.Contains(line, saidHeading) })
			return drawn[at+2:]
		}
		whole := rowsOf(400)
		for len(whole) > 0 && whole[len(whole)-1] == "" {
			whole = whole[:len(whole)-1]
		}
		room := len(rowsOf(m.bodyHeight())) - 1 // the last one is empty
		for top := len(whole) - room; top >= 0; top-- {
			if got := rowsOf(m.bodyHeight()); got[room] != "" || !slices.Equal(got[:room], whole[top:top+room]) {
				t.Fatalf("background %v: from line %d on the message is\n%s\nand of the whole one these are\n%s", background, top, strings.Join(got, "\n"), strings.Join(whole[top:top+room], "\n"))
			}
			m = press(m, "K")
		}
	}
}

// A search, a question of the board and the listing of the keys have the keys and the wheel for
// themselves, and the wheel over the list scrolls the list.
func TestWhatElseTakesTheKeysOfTheMessage(t *testing.T) {
	place := func(m model) string {
		m.finding, m.query, m.helping, m.aimed, m.message = false, "", false, aim{}, ""
		heading, rows := saidPart(t, m)
		return heading + rows[0]
	}
	start, _ := scrollBoard(t, numbered(300))
	start = press(start, "K", "K", "K")
	was := place(start)

	if m := typed(start, "/JK"); m.query != "JK" {
		t.Errorf("a search for JK looks for %q", m.query)
	}
	m := typed(start, "/A10")
	for range 3 {
		m = wheelAt(m, "detail", tea.MouseWheelUp)
	}
	at, _ := saidPart(t, m)
	for _, key := range []rune{tea.KeyUp, tea.KeyDown} {
		m = update(m, tea.KeyPressMsg{Code: key, Mod: tea.ModShift})
	}
	if now, _ := saidPart(t, m); m.query != "A10" || now != at || !strings.Contains(at, "3 below") {
		t.Errorf("in a search for %q the message is under %q, and was under %q", m.query, now, at)
	}

	asks := press(start, freshKey)
	if asks.aimed == (aim{}) {
		t.Fatal("the board asks nothing before a fresh start")
	}
	if m := press(asks, escKey); m.aimed != (aim{}) || place(m) != was {
		t.Errorf("after esc at a question the message is at %q, and was at %q", place(m), was)
	}

	m = openedHelp(t, update(start, tea.WindowSizeMsg{Width: 160, Height: 24}))
	small := update(start, tea.WindowSizeMsg{Width: 160, Height: 24})
	top := m.helpTop
	if m = wheelAt(m, "detail", tea.MouseWheelDown); m.helpTop != top+1 {
		t.Errorf("the wheel over the detail leaves the listing at line %d", m.helpTop)
	}
	for _, key := range []string{"J", "K", "K"} {
		m = update(m, tea.KeyPressMsg{Code: rune(key[0]), Text: key})
	}
	if place(m) != place(small) {
		t.Errorf("under the listing the message went to %q, from %q", place(m), place(small))
	}

	low := update(start, tea.WindowSizeMsg{Width: 160, Height: 22})
	if m := wheelAt(low, "list", tea.MouseWheelDown); m.top == low.top {
		t.Errorf("the wheel over the list leaves it at row %d", m.top)
	}
	if m := wheelAt(low, "detail", tea.MouseWheelDown); m.top != low.top || chosenTab(m) != chosenTab(low) || place(m) == place(low) {
		t.Errorf("the wheel over the detail has the list at row %d, and the message at %q", m.top, place(m))
	}
}

// In the narrowest detail the heading has both counts of a long message, without the age.
func TestTheHeadingOfAScrolledMessageInANarrowDetail(t *testing.T) {
	t.Parallel()
	m, _ := scrollBoard(t, numbered(10000))
	for width := 160; m.detailWidth() > minDetailWidth; width-- {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 40})
	}
	for range 1200 {
		m = press(m, "K")
	}
	heading, rows := saidPart(t, m)
	if want := fmt.Sprintf("%s %d earlier lines, 1200 below", saidHeading, 10000-1200-len(rows)); heading != want {
		t.Errorf("in %d columns the heading is %q, want %q", m.detailWidth(), heading, want)
	}
}

// A message is laid out again for another width, another background and other words, and is kept
// for a draw of the same.
func TestTheLinesOfAMessageAreKept(t *testing.T) {
	m, _ := scrollBoard(t, nil)
	said := append(numbered(3), "```", "echo `one`", "```", "And **so** on, for some words more than a narrow line has room for.")
	other := slices.Clone(said)
	other[1] = "Line 2, in other words."
	lit := update(m, tea.BackgroundColorMsg{Color: ansi.Black})
	lit.drawn = m.drawn
	for i, on := range []struct {
		m     model
		said  []string
		width int
	}{{m, said, 60}, {m, said, 30}, {lit, said, 30}, {lit, other, 30}, {m, other, 30}, {m, other[:4], 30}, {m, said, 60}} {
		got := on.m.laidOut(on.said, on.width).lines
		if want := on.m.saidLines(on.said, on.width).lines; !slices.EqualFunc(got, want, func(a, b []span) bool { return row(on.width, nil, a, nil) == row(on.width, nil, b, nil) }) {
			t.Errorf("step %d: the lines are those of another draw: %d, want %d", i, len(got), len(want))
		}
		if again := on.m.laidOut(slices.Clone(on.said), on.width).lines; &again[0] != &got[0] {
			t.Errorf("step %d: the same message is laid out again", i)
		}
	}
}

// An empty row is between the last message and the foot of the board, wherever the message is scrolled
// to and at every size that has room for it, with the rule beside it and no scroll bar. The pointer has
// no line of the message there: a selection that goes to it scrolls on, or ends with the message.
func TestTheRowUnderTheMessage(t *testing.T) {
	t.Parallel()
	for _, dark := range []color.Color{color.Black, color.White} {
		for _, size := range [][2]int{{120, 30}, {160, 40}, {160, 24}, {300, 60}} {
			m, _ := scrollBoard(t, numbered(200))
			m = update(update(m, tea.BackgroundColorMsg{Color: dark}), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for _, keys := range []int{0, 1, 300, -1} {
				for range max(keys, -keys) {
					m = press(m, map[bool]string{true: "K", false: "J"}[keys > 0])
				}
				detail := panel(m)
				if last := len(detail) - 1; detail[last] != "" || detail[last-1] == "" {
					t.Errorf("at %v after %d keys the detail ends with %q", size, keys, detail[last-1:])
				}
				foot := strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight()+m.bodyHeight()-1]
				if _, after, isThere := strings.Cut(ansi.TruncateLeft(foot, m.listWidth(), ""), rule); !isThere || strings.TrimSpace(after) != "" {
					t.Errorf("at %v after %d keys the last row reads %q", size, keys, foot)
				}
			}
		}
	}

	m, _ := scrollBoard(t, numbered(200))
	_, rows := saidPart(t, m)
	x, y := m.listWidth()+ruleWidth+detailEdge, m.headerHeight()+m.bodyHeight()-1
	drag := func(m model) model {
		m = update(m, tea.MouseClickMsg{X: x, Y: y - 2, Button: tea.MouseLeft})
		return update(m, tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	atEnd := drag(m)
	if text, _ := atEnd.copying.text(atEnd.drawDetail(atEnd.detailWidth()-ruleWidth, atEnd.bodyHeight())); text != strings.Join(rows[len(rows)-2:], "\n") || atEnd.copying.pull != 0 {
		t.Errorf("at the end of the message the row under it takes %q", text)
	}
	if up := drag(press(m, "K", "K", "K")); up.copying.pull != 1 {
		t.Errorf("with lines below, the row under the message scrolls by %d", up.copying.pull)
	}
}
