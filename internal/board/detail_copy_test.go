package board

import (
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// copyBoard is scrollBoard with a clipboard of its own, and what is on that.
func copyBoard(t *testing.T, said ...string) (model, *string) {
	t.Helper()
	m, _ := scrollBoard(t, said)
	m.background = color.Black // so that code has its band
	clipboard := new(string)
	m.opts.Copy = func(text string) error { *clipboard = text; return nil }
	return m, clipboard
}

// cellOf returns the first cell of a text in the detail, from the top, and its last.
func cellOf(t *testing.T, m model, text string) (x, last, y int) {
	t.Helper()
	for i, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if i < m.headerHeight() {
			continue
		}
		right := ansi.TruncateLeft(line, m.listWidth()+ruleWidth, "")
		if before, _, found := strings.Cut(right, text); found {
			x = m.listWidth() + ruleWidth + ansi.StringWidth(before)
			return x, x + ansi.StringWidth(text) - 1, i
		}
	}
	t.Fatalf("no %q in the detail:\n%s", text, strings.Join(panel(m), "\n"))
	return 0, 0, 0
}

func pressAt(m model, x, y int) model {
	return update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func dragTo(m model, x, y int) model {
	return update(m, tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// letGoAt releases the button, and does what comes of that.
func letGoAt(m model, x, y int) model {
	next, cmd := m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m = next.(model); cmd != nil {
		if msg, copied := cmd().(copiedMsg); copied {
			m = update(m, msg)
		}
	}
	return m
}

// selected returns what the board shows as selected, line by line.
func selected(m model) []string {
	var lines []string
	for _, line := range strings.Split(m.render(), "\n") {
		if _, rest, found := strings.Cut(line, "\x1b[7m"); found {
			text, _, _ := strings.Cut(rest, "\x1b[")
			lines = append(lines, text)
		}
	}
	return lines
}

// What is copied is the text that the pointer went over, and not how the detail lays it out.
func TestADragCopiesText(t *testing.T) {
	said := []string{
		"A first paragraph that is so long that the detail needs more than one row for it, since nobody would read a row as wide as that, and then goes on for a while.",
		"",
		"Run **this** `now`:",
		"```sh",
		"for f in *; do",
		"\techo  \"$f\"   # two  spaces",
		"",
		"",
		"  done",
		"```",
		"- one",
		"  - a nested item that is so long as well that it takes the detail more than a single row to have the whole of it here",
		"- three",
		"",
		"\u7a91\u5143 is hot \U0001f525 now",
		"| a  | b |",
	}
	m, clipboard := copyBoard(t, said...)
	for name, tt := range map[string]struct {
		from, to string
		copies   string
		shows    int // rows
	}{
		"a word":              {"paragraph", "paragraph", "paragraph", 1},
		"a wrapped paragraph": {"A first", "a while.", said[0], 2},
		"part of one":         {"is so long that", "goes on", said[0][strings.Index(said[0], "is so long"):strings.Index(said[0], " for a while")], 2},
		"what is dressed":     {"Run", "now", "Run this now", 1},
		"a block of code":     {"for f in", "done", "for f in *; do\n\techo  \"$f\"   # two  spaces\n\n\n  done", 5},
		"part of a line":      {"echo", "spaces", "echo  \"$f\"   # two  spaces", 1},
		"a list":              {"- one", "- three", "- one\n" + said[11] + "\n- three", 4},
		"wide characters":     {"\u7a91\u5143", "\U0001f525", "\u7a91\u5143 is hot \U0001f525", 1},
		"a line of a table":   {"| a", "b |", "| a  | b |", 1},
	} {
		x, _, y := cellOf(t, m, tt.from)
		_, last, end := cellOf(t, m, tt.to)
		for _, up := range []bool{false, true} {
			*clipboard = ""
			ax, ay, bx, by := x, y, last, end
			if up {
				ax, ay, bx, by = bx, by, ax, ay
			}
			held := dragTo(dragTo(pressAt(m, ax, ay), ax+1, ay), bx, by)
			shown := selected(held)
			if len(shown) != tt.shows {
				t.Errorf("%s, up %v: %d rows show as selected, want %d: %q", name, up, len(shown), tt.shows, shown)
			}
			if plain, was := ansi.Strip(held.render()), ansi.Strip(m.render()); plain != was {
				t.Errorf("%s: the selection changes the text of the board", name)
			}
			done := letGoAt(held, bx, by)
			if *clipboard != tt.copies {
				t.Errorf("%s, up %v: copied %q\nwant %q", name, up, *clipboard, tt.copies)
			}
			if want := "copied " + linesOf(tt.copies); done.message != want || done.copying != nil || selected(done) != nil {
				t.Errorf("%s: the board says %q and shows %q, want %q", name, done.message, selected(done), want)
			}
		}
	}

	// Half of a wide character is all of it.
	x, _, y := cellOf(t, m, "\u5143")
	if letGoAt(dragTo(pressAt(m, x+1, y), x+3, y), x+3, y); *clipboard != "\u5143 i" {
		t.Errorf("from the second half of a wide character: %q", *clipboard)
	}
}

// A line that the detail cuts off is copied with its rest, once the selection has its end. One that
// the board has without its middle is not whole, and the footer says so.
func TestADragCopiesWhatIsCutOff(t *testing.T) {
	long := "tar --exclude=" + strings.Repeat("kiln ", 60) + "end"
	huge := strings.Repeat("a", claudeLine) + " ... " + strings.Repeat("b", claudeLine)
	m, clipboard := copyBoard(t, "Run:", "```", long, huge, "```", "Done.")
	x, _, y := cellOf(t, m, "tar")
	if done := letGoAt(dragTo(pressAt(m, x, y), m.width-1, y), m.width-1, y); *clipboard != long || done.message != "copied 1 line" {
		t.Errorf("copied %q, and says %q", *clipboard, done.message)
	}
	if letGoAt(dragTo(pressAt(m, x, y), x+7, y), x+7, y); *clipboard != "tar --ex" {
		t.Errorf("the start of it: %q", *clipboard)
	}
	if done := letGoAt(dragTo(pressAt(m, x, y), m.width-1, y+1), m.width-1, y+1); *clipboard != long+"\n"+huge || !strings.HasPrefix(done.message, "copied 2 lines, without the middle") {
		t.Errorf("with a line that lacks its middle the board says %q", done.message)
	}
}

const claudeLine = 2100 // half of a line that claude.IsCut reports

// Over the message a wrapped text is one line too, what is at the right of a row comes after its
// text, and a label is copied only when the drag covers it.
func TestADragOverTheMessage(t *testing.T) {
	goal := "We build the kiln from the plan that the potter drew, with the bricks that are in the yard, and light it before the first frost of the winter."
	note := "carries the bricks from the yard to the place where the kiln goes, forty at a time"
	m := crewBoard(t, []sessions.Worker{{Name: "bricks", State: "working", Note: note, Model: "claude-opus-5-6"}, {Name: "mortar", State: "working"}}, 5)
	look := detailLook()
	did, open := look.did["s4"], look.sessions["s4"]
	did.Goal, did.Next, did.Said, did.Text = goal, "Light the kiln.", numbered(5), "It is done."
	open.Workers = []sessions.Worker{{Name: "bricks", State: "working", Note: note, Model: "claude-opus-5-6"}, {Name: "mortar", State: "working"}}
	look.did["s4"], look.sessions["s4"] = did, open
	var clipboard string
	m.opts.Copy = func(text string) error { clipboard = text; return nil }
	m = detailOn(t, update(m, look), "A10")

	model := m.workerDetail(m.rows[m.row()], 90, 10)[1]
	name := unmarked(model[len(model)-1].text)
	for what, tt := range map[string]struct{ from, to, copies string }{
		"the text":               {"We build", "Light the kiln.", goal + "\n\nLight the kiln."},
		"with the labels":        {"Goal", "Light the kiln.", "Goal " + goal + "\n\nNext Light the kiln."},
		"a label alone":          {"Goal", "Goal", "Goal"},
		"a worker":               {"bricks: ", "at a time", "bricks: " + note + " " + name},
		"on into the message":    {"mortar", "Line 2 of it.", "mortar\n\nLast message\n\nLine 1 of it.\nLine 2 of it."},
		"the count of the lines": {"2 running", "2 running", "2 running"},
	} {
		x, _, y := cellOf(t, m, tt.from)
		_, last, end := cellOf(t, m, tt.to)
		letGoAt(dragTo(pressAt(m, x, y), last, end), last, end)
		if clipboard != tt.copies {
			t.Errorf("%s: copied %q\nwant %q", what, clipboard, tt.copies)
		}
	}
}

// Past an end of the message the drag scrolls it, and the selection goes on. It stops where the
// message does.
func TestADragPastTheMessageScrollsIt(t *testing.T) {
	m, clipboard := copyBoard(t, numbered(120)...)
	pull := func(m model) model {
		t.Helper()
		for range 200 {
			if !m.pulling {
				return m
			}
			m = update(m, pullMsg{})
		}
		t.Fatal("the message never stops scrolling")
		return m
	}
	x, last, y := cellOf(t, m, "Line 119 of it.")
	held := dragTo(pressAt(m, last, y), x, m.headerHeight()+2)
	if !held.pulling {
		t.Fatal("the message does not scroll for a pointer over it")
	}
	one := update(held, pullMsg{})
	if a, b := selected(held), selected(one); len(b) <= len(a)-2 || a[0] == b[0] {
		t.Errorf("a step of the scroll takes the selection from %q to %q", a[0], b[0])
	}
	top := pull(held)
	if _, rows := saidPart(t, top); rows[0] != "Line 1 of it." {
		t.Errorf("the message scrolls up to %q", rows[0])
	}
	// The pointer comes back to the message, which stays where it is.
	fx, _, fy := cellOf(t, top, "Line 3 of it.")
	letGoAt(dragTo(top, fx, fy), fx, fy)
	if want := strings.Join(numbered(119)[2:], "\n"); *clipboard != want {
		t.Errorf("copied %d lines, from %.20q", strings.Count(*clipboard, "\n")+1, *clipboard)
	}

	// Down again, from its start: to the end and no further.
	for range 120 {
		m = press(m, moveUpKey)
	}
	x, _, y = cellOf(t, m, "Line 2 of it.")
	held = pull(dragTo(pressAt(m, x, y), x+3, m.height-1))
	letGoAt(held, x+3, m.height-1)
	if want := strings.Join(numbered(120)[1:], "\n"); *clipboard != want {
		t.Errorf("down to the end: copied %d lines, to %q", strings.Count(*clipboard, "\n")+1, (*clipboard)[max(0, len(*clipboard)-20):])
	}
	// A drag from over the message has the rows of it that show, and not those that come earlier.
	m, clipboard = copyBoard(t, numbered(120)...)
	x, _, y = cellOf(t, m, saidHeading)
	_, last, end := cellOf(t, m, "Line 100 of it.")
	_, rows := saidPart(t, m)
	letGoAt(dragTo(pressAt(m, x, y), last, end), last, end)
	if lines := strings.Split(*clipboard, "\n"); lines[2] != rows[0] || lines[len(lines)-1] != "Line 100 of it." {
		t.Errorf("from the heading: copied %q", lines)
	}
}

// While the button is down the detail stays as it is, whatever a look finds. Then it has what is new.
func TestALookDuringADrag(t *testing.T) {
	m, clipboard := copyBoard(t, numbered(60)...)
	x, _, y := cellOf(t, m, "Line 50 of it.")
	held := dragTo(pressAt(m, x, y), x+6, y)
	before := panel(held)
	look := detailLook()
	look.did["s4"] = claude.Activity{Text: "Another.", Said: []string{"Another."}, Goal: "A new goal."}
	for _, found := range []sessionsMsg{look, {sessions: map[string]sessions.OpenSession{"s9": {Claude: "s9", State: "idle"}}}} {
		on := update(held, found)
		if after := panel(on); !slices.Equal(after, before) {
			t.Errorf("a look changes the detail under the pointer:\n%s", strings.Join(after, "\n"))
		}
		*clipboard = ""
		_, _, end := cellOf(t, on, "Line 52 of it.")
		done := letGoAt(dragTo(on, x+6, end), x+6, end)
		if want := "Line 50 of it.\nLine 51 of it.\nLine 52"; *clipboard != want {
			t.Errorf("copied %q, want %q", *clipboard, want)
		}
		if after := panel(done); slices.Equal(after, before) {
			t.Error("after the release the detail is still the old one")
		}
	}
	// With no session left there is no detail to copy from.
	*clipboard = ""
	if done := letGoAt(dragTo(update(held, sessionsMsg{sessions: map[string]sessions.OpenSession{}}), x, y+1), x, y+1); *clipboard != "" || done.copying != nil {
		t.Errorf("without a session %q is copied", *clipboard)
	}
	// Another size, a key and another press end the selection.
	for what, msg := range map[string]tea.Msg{
		"a size": tea.WindowSizeMsg{Width: 150, Height: 40}, "a key": tea.KeyPressMsg{Code: 'j', Text: "j"},
		"a press": tea.MouseClickMsg{X: 3, Y: m.headerHeight() + 2, Button: tea.MouseLeft},
	} {
		if on := update(held, msg); on.copying != nil || selected(on) != nil {
			t.Errorf("%s leaves the selection", what)
		}
	}
}

// A drag selects in the detail alone, wherever it goes, and one that begins in the list selects
// nothing and opens nothing in the detail.
func TestADragBetweenTheListAndTheDetail(t *testing.T) {
	m, clipboard := copyBoard(t, numbered(60)...)
	var opened int
	m.opts.Open = func(p project.Project, _ bool) (string, error) { opened++; return "", nil }
	_, last, y := cellOf(t, m, "Line 50 of it.")
	out := dragTo(pressAt(m, last, y), 2, y+1)
	if shown := selected(out); len(shown) != 2 || shown[1] != "L" {
		t.Errorf("over the list the selection is %q", shown)
	}
	if letGoAt(out, 2, y+1); *clipboard != ".\nL" || opened != 0 {
		t.Errorf("copied %q, and opened %d", *clipboard, opened)
	}
	*clipboard = ""
	row := slices.IndexFunc(strings.Split(listText(m), "\n"), func(line string) bool { return strings.Contains(line, "A10") })
	in := dragTo(pressAt(m, 5, row), last, y)
	done, cmd := in.Update(tea.MouseReleaseMsg{X: last, Y: row, Button: tea.MouseLeft})
	if cmd != nil || *clipboard != "" || selected(in) != nil || chosenTab(done.(model)) != "A10" {
		t.Errorf("a drag from the list selects %q, copies %q, or does something", selected(in), *clipboard)
	}
	if _, cmd := pressAt(m, 5, row).Update(tea.MouseReleaseMsg{X: 5, Y: row, Button: tea.MouseLeft}); cmd == nil {
		t.Error("a click on the selected row opens nothing")
	}
}

// A press that does not move copies nothing, and the release on a button presses it, also when the
// pointer moved within it. One let go elsewhere does not.
func TestAPressInTheDetail(t *testing.T) {
	m, clipboard := copyBoard(t, numbered(60)...)
	x, _, y := cellOf(t, m, "Line 50 of it.")
	if done := letGoAt(pressAt(m, x, y), x, y); *clipboard != "" || done.message != "" || done.copying != nil {
		t.Errorf("a press copies %q", *clipboard)
	}
	m.opts.Open = func(project.Project, bool) (string, error) { return "", nil }
	x, last, y := cellOf(t, m, openButton)
	for name, tt := range map[string]struct {
		x, y  int
		opens bool
	}{"there": {x, y, true}, "beside it, on the button": {last, y, true}, "under it": {x, y + 1, false}} {
		held := dragTo(pressAt(m, x, y), tt.x, tt.y)
		if done := letGoAt(held, tt.x, tt.y); (done.opening != "") != tt.opens {
			t.Errorf("let go %s: opens is %v", name, done.opening != "")
		}
	}
}

// Without the clipboard there is what went wrong, and none of the text.
func TestACopyThatFails(t *testing.T) {
	m, _ := copyBoard(t, "A secret line.")
	m.opts.Copy = func(string) error { return errors.New("not copied: pbcopy did not answer") }
	x, last, y := cellOf(t, m, "A secret line.")
	if done := letGoAt(dragTo(pressAt(m, x, y), last, y), last, y); done.message != "not copied: pbcopy did not answer" || !done.failed {
		t.Errorf("the board says %q", done.message)
	}
	// Where the terminal is asked, the board does not say that it is done.
	m.opts.Copy = nil
	next, cmd := dragTo(pressAt(m, x, y), last, y).Update(tea.MouseReleaseMsg{X: last, Y: y, Button: tea.MouseLeft})
	var asked, says string
	for _, one := range cmd().(tea.BatchMsg) {
		switch msg := one().(type) {
		case copiedMsg:
			says = update(next.(model), msg).message
		default:
			asked = fmt.Sprint(msg)
		}
	}
	if asked != "A secret line." || says != "asked the terminal to copy 1 line" {
		t.Errorf("the terminal is asked for %q, and the board says %q", asked, says)
	}
}

// copyKey copies the message as Claude wrote it, however much of it the detail has.
func TestTheKeyCopiesTheWholeMessage(t *testing.T) {
	m, clipboard := copyBoard(t, numbered(60)...)
	whole := "# All\n\n" + strings.Repeat("a **bold** line\n", 1500)
	var asked string
	m.opts.Message = func(session string) (string, error) { asked = session; return whole, nil }
	does := func(m model) model {
		next, cmd := m.press(copyKey)
		if cmd == nil {
			return next
		}
		return update(next, cmd())
	}
	if done := does(m); *clipboard != whole || asked != "s4" || done.message != "copied the whole last message, 1502 lines" {
		t.Errorf("copied %d bytes of %q, and says %q", len(*clipboard), asked, done.message)
	}
	narrow := update(m, tea.WindowSizeMsg{Width: 90, Height: 30})
	if *clipboard = ""; does(narrow).message == "" || *clipboard != whole {
		t.Error("a board without the detail does not copy the message")
	}
	m.opts.Message = func(string) (string, error) { return "", errors.New("read the last message: gone") }
	if done := does(m); done.message != "read the last message: gone" || !done.failed {
		t.Errorf("without the message the board says %q", done.message)
	}
	silent, clipboard := copyBoard(t)
	silent.opts.Message = m.opts.Message
	if done := does(silent); done.message != "this session has no last message" || *clipboard != "" {
		t.Errorf("without one the board says %q", done.message)
	}
	// The projects have no message to copy.
	m.show(projectsView)
	if done, cmd := m.press(copyKey); cmd != nil || done.message != "" {
		t.Errorf("on the projects the key says %q", done.message)
	}
}

// A command that waits for a yes comes out in one line, as it is to be run.
func TestADragCopiesACommandToApprove(t *testing.T) {
	command := "find ./kiln -name '*.tmp'  -newer plan.md -exec trash {} ';' && echo \"all of the leftovers of the last firing are gone\""
	for _, background := range []color.Color{nil, color.Black} {
		m := detailBoard(t)
		look := detailLook()
		s := look.sessions["s4"]
		s.State, s.Message = "blocked", "approve Bash: "+command
		look.sessions["s4"] = s
		var clipboard string
		m.opts.Copy = func(text string) error { clipboard = text; return nil }
		m.background = background
		m = detailOn(t, update(update(m, tea.WindowSizeMsg{Width: 130, Height: 40}), look), "A10")
		x, _, y := cellOf(t, m, "find ./kiln")
		_, last, end := cellOf(t, m, "gone\"")
		if end == y {
			t.Fatal("the command is in one row")
		}
		if letGoAt(dragTo(pressAt(m, x, y), last, end), last, end); clipboard != command {
			t.Errorf("on %v: copied %q\nwant %q", background, clipboard, command)
		}
	}
}

// A button of the detail does nothing to the session that takes the place of its own while it is
// held down: one that closed, or that /clear replaced in its pane. The board says so then.
func TestAButtonIsOfTheSessionItWasPressedOn(t *testing.T) {
	for name, leave := range map[string]func(*rexTabs){
		"closed": func(r *rexTabs) { delete(r.open, "s2") },
		"replaced": func(r *rexTabs) {
			now := r.open["s2"]
			now.Claude = "s9"
			delete(r.open, "s2")
			r.open["s9"] = now
		},
		"there": func(*rexTabs) {},
	} {
		for _, button := range []string{"enter Open", "c Mark", "R Fresh", "d Close the tab", "p Project"} {
			m, r := closeBoard(t)
			m = update(onTab(t, m, "A1"), tea.WindowSizeMsg{Width: 200, Height: 30})
			x, _, y := cellOf(t, m, button)
			m = pressAt(m, x, y)
			leave(r)
			m = update(m, m.loadSessions()())
			m.message = ""
			on := letGoAt(m, x, y)
			nothing := on.message == "another session is selected now, so the click did nothing"
			acts := on.opens > 0 || on.aimed.tab != nil || on.message != "" && !nothing || on.view != m.view
			if acts != (name == "there") || nothing == acts {
				t.Errorf("%s, %s: it acts %v on %s, and the board says %q", name, button, acts, chosenTab(m), on.message)
			}
		}
	}
}

// Control characters that Claude repeated from a page or a file are not on the screen, so the key does
// not copy them either. The ends of lines and tabs stay.
func TestTheKeyCopiesNoControlCharacters(t *testing.T) {
	m, clipboard := copyBoard(t, "a line")
	m.opts.Message = func(string) (string, error) {
		return "make\r\n\tcheck\x1b[2J\x00\x7f \u009b1m\u7a6f\n", nil
	}
	next, cmd := m.press(copyKey)
	if update(next, cmd()); *clipboard != "make\n\tcheck[2J 1m\u7a6f\n" {
		t.Errorf("copied %q", *clipboard)
	}
}
