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

	"github.com/carlisia/proj/internal/claude"
	"github.com/carlisia/proj/internal/rex"
)

// detailText returns the detail of the selected session as text: what is past the rule on
// each line of the board's body. It is nil on a board that has the list alone.
func detailText(m model) []string {
	if m.detailWidth() == 0 {
		return nil
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	var detail []string
	for _, line := range lines[m.headerHeight() : m.headerHeight()+m.bodyHeight()] {
		_, text, _ := strings.Cut(line, rule)
		detail = append(detail, strings.TrimRight(text, " "))
	}
	return detail
}

// inOrder reports the first of some texts that the lines lack, or have before the one that
// is to come before it.
func inOrder(lines []string, texts ...string) string {
	at := 0
	for _, text := range texts {
		i := slices.IndexFunc(lines[at:], func(line string) bool { return strings.Contains(line, text) })
		if i < 0 {
			return text
		}
		at += i + 1
	}
	return ""
}

// The detail tells of the selected session what a row has no room for.
func TestDetailOfTheSelectedSession(t *testing.T) {
	m, _ := listBoard(t)
	detail := detailText(m)
	if len(detail) != m.bodyHeight() || m.listWidth()+m.detailWidth() != m.width {
		t.Fatalf("the detail has %d lines beside a body of %d, in %d and %d of %d columns",
			len(detail), m.bodyHeight(), m.detailWidth(), m.listWidth(), m.width)
	}
	if first := detail[0]; !strings.HasPrefix(first, " P-001 Garden shed  ") || !strings.HasSuffix(first, "! needs you") {
		t.Errorf("the detail starts with %q", first)
	}
	if last := detail[len(detail)-1]; last != " "+answerButton+"  enter   "+freshKey+" fresh   "+clearKey+" clear" {
		t.Errorf("the detail ends with %q", last)
	}
	if lacks := inOrder(detail,
		"tab B1", "We're building the shed from the kit.", "Asks", "Paint it green?", saidHeading, " The shed", "The kit has two paints:",
		"| paint | coats |", "| green | 2 |", " "+codeIndent+"paint --color green",
	); lacks != "" {
		t.Errorf("the detail lacks %q in its place:\n%s", lacks, strings.Join(detail, "\n"))
	}
	text := strings.Join(detail, "\n")
	// A fenced block has its lines whole, cut off, and neither its fence nor a heading's mark.
	if strings.Contains(text, "```") || strings.Contains(text, "#") || !strings.Contains(text, "the-whole-shed-inside-an...\n") {
		t.Errorf("the message in the detail:\n%s", text)
	}
	// What it asks is between two empty lines.
	at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, " Asks "+floor) })
	if at < 1 || !slices.Equal(detail[at-1:at+3], []string{"", detail[at], " Paint it green?", ""}) || !strings.HasPrefix(detail[at+3], " "+saidHeading) {
		t.Errorf("what it asks is at line %d of the detail:\n%s", at, strings.Join(detail, "\n"))
	}
	// The message ends with it, and the pane has it once.
	if n := strings.Count(text, "Paint it green?"); n != 1 {
		t.Errorf("the detail has what it asks %d times:\n%s", n, text)
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if floor := []rune(lines[m.headerHeight()+m.bodyHeight()]); string(floor[m.listWidth()]) != floorJoint {
		t.Errorf("the line under the body has %q where the rule ends", string(floor[m.listWidth()]))
	}

	// Each has the name and the state of its session on the first line, and then these.
	for tab, want := range map[string][]string{
		"C1":  {" fence quote  ", "x failed", "tab C1", "Failed", "API Error: 529", failedButton + "  enter"},
		"D1":  {" recipe book  ", "$ commit ready", "Commit ready", "feat: Add the index", commitButton + "  enter"},
		"A10": {" P-004 Kiln  ", "+ unread", "tab A10", saidHeading, "The kiln is booked for Friday.", " enter open   f fresh"},
		"A2":  {" P-002 Bread  ", "* working", doingMark + "Read recipe.md", saidHeading, "Kneading now.", " enter open   f fresh"},
		"AA1": {
			" seed list  ", "* working", "tab AA1   seeds/ @ main", taskMark + "2 in the background, 1 waits, 1 rests",
			"   count the seeds  waits: approve Bash: ls", "   watch the tray", "   npm run dev", "   sort the packets  rests", " enter open",
		},
		"A1": {" tax forms  ", "o idle", "We filed the forms.", " enter open"},
		"E1": {" old notes  ", "? no report", "tab E1", " enter open"},
	} {
		on := m
		for range on.rows {
			if chosenTab(on) != tab {
				on = press(on, "j")
			}
		}
		detail := detailText(on)
		if !strings.HasPrefix(detail[0], want[0]) || !strings.HasSuffix(detail[0], want[1]) {
			t.Errorf("the detail of %s starts with %q", tab, detail[0])
		}
		if lacks := inOrder(detail[1:], want[2:]...); lacks != "" {
			t.Errorf("the detail of %s lacks %q in its place:\n%s", tab, lacks, strings.Join(detail, "\n"))
		}
		// Only a session of a project has the key that starts a fresh one.
		if last := detail[len(detail)-1]; strings.Contains(last, freshKey+" fresh") != strings.HasPrefix(want[0], " P-") {
			t.Errorf("the keys of %s are %q", tab, last)
		}
		if has := strings.Contains(strings.Join(detail, "\n"), "Asks"); has {
			t.Errorf("the detail of %s has a question:\n%s", tab, strings.Join(detail, "\n"))
		}
	}

	// A cleared session keeps what it asked, and has the key that takes the clearing back.
	cleared := detailText(press(m, clearKey))
	if lacks := inOrder(cleared, "+ unread", clearedHeading, "Paint it green?", " enter open   "+freshKey+" fresh   "+clearKey+" needs you again"); lacks != "" {
		t.Errorf("the detail of a cleared session lacks %q in its place:\n%s", lacks, strings.Join(cleared, "\n"))
	}

	// How long the session has been in its state is in words.
	look := listLook()
	waiting := look.panes["s1"]
	waiting.Since = time.Now().Add(-9*time.Minute - 5*time.Second)
	look.panes["s1"] = waiting
	if first := detailText(update(m, look))[0]; !strings.HasSuffix(first, "! needs you for 9 minutes") {
		t.Errorf("the detail starts with %q", first)
	}
	for d, want := range map[time.Duration]string{
		0: "0 seconds", time.Second: "1 second", 59 * time.Second: "59 seconds", time.Minute: "1 minute", 90 * time.Minute: "1 hour",
		47 * time.Hour: "1 day", 49 * time.Hour: "2 days",
	} {
		if got := lasting(d); got != want {
			t.Errorf("%v reads %q, want %q", d, got, want)
		}
	}
}

// The pane says once what a message ends with: under what the session asks, as the message
// has it, and the message then ends before it. A message that goes on after what it asks
// is whole, and so is one whose end takes more rows than what a session asks has.
func TestDetailSaysTheEndOfAMessageOnce(t *testing.T) {
	m, _ := listBoard(t)
	// show returns what the pane has under what the session asks, and under its last
	// message, for a session that asks a text and said these lines.
	show := func(m model, asked string, said ...string) (asks, message []string) {
		t.Helper()
		look := listLook()
		pane, did := look.panes["s1"], look.did["s1"]
		pane.Message, did.Text, did.Said = asked, asked, said
		look.panes["s1"], look.did["s1"] = pane, did
		detail := detailText(update(m, look))
		at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, " Asks "+floor) })
		if at < 0 {
			t.Fatalf("the detail has no heading for what is asked:\n%s", strings.Join(detail, "\n"))
		}
		rest := detail[at+1 : len(detail)-1]
		for len(rest) > 0 && rest[len(rest)-1] == "" {
			rest = rest[:len(rest)-1]
		}
		if i := slices.IndexFunc(rest, func(line string) bool { return strings.HasPrefix(line, " "+saidHeading) }); i >= 0 {
			return rest[:i-1], rest[i+1:]
		}
		return rest, nil
	}
	long := strings.Repeat("Shall I paint the door of the shed green ", 9) + "now?"
	for name, tt := range map[string]struct {
		asked   string
		said    []string
		asks    []string
		message []string
	}{
		"the end of a message": {
			"Paint the door green?", []string{"The shed is up.", "", "- Paint the `door` _green_?"},
			[]string{" Paint the `door` green?"}, []string{" The shed is up."},
		},
		"an end of two lines": {
			"Waiting for you: the color of the door", []string{"Both coats are dry.", "", "Waiting for you:", "", "- the color of the door"},
			[]string{" Waiting for you: the color of the door"}, []string{" Both coats are dry."},
		},
		"a line after what it asks": {
			"Paint the door green?", []string{"Paint the door green?", "", "The brush is by the door."},
			[]string{" Paint the door green?"}, []string{" Paint the door green?", "", " The brush is by the door."},
		},
		"what Claude Code asks for": {
			"approve Bash: ls", []string{"I need to look.", "", "Paint the door green?"},
			[]string{" approve Bash: ls"}, []string{" I need to look.", "", " Paint the door green?"},
		},
		"the message alone": {"Paint the door green?", []string{"Paint the **door** green?"}, []string{" Paint the door green?"}, nil},
	} {
		if asks, message := show(m, tt.asked, tt.said...); !slices.Equal(asks, tt.asks) || !slices.Equal(message, tt.message) {
			t.Errorf("%s: it asks %q under a message of %q, want %q and %q", name, asks, message, tt.asks, tt.message)
		}
	}
	// An end too long for what a session asks is cut off there, and whole in the message.
	asks, message := show(m, long, "The shed is up.", "", long)
	if len(asks) != maxAskLines || !strings.HasSuffix(asks[len(asks)-1], "...") || len(message) < 3 || !strings.HasSuffix(message[len(message)-1], "now?") {
		t.Errorf("a long end: it asks %q under a message of %q", asks, message)
	}
	// On a known background what it asks has its code on a band, as the message has.
	on := update(m, tea.BackgroundColorMsg{Color: color.Black})
	asks, message = show(on, "Paint the door green?", "The shed is up.", "", "Paint the `door` green?")
	if !slices.Equal(asks, []string{" Paint the door green?"}) || !slices.Equal(message, []string{" The shed is up."}) {
		t.Errorf("on a known background: it asks %q under a message of %q", asks, message)
	}
}

// The detail names what a session started, also for a session that is quiet itself: first
// what waits and for what, then what works, and last what rests, which no count of a row has.
func TestDetailNamesTheTasksOfASession(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	show := func(tasks ...rex.Task) []string {
		t.Helper()
		pane := look.panes["s5"]
		pane.Tasks = tasks
		look.panes["s5"] = pane
		on := update(m, look)
		for range on.rows {
			if chosenTab(on) != "A1" {
				on = press(on, "j")
			}
		}
		if row := strings.Split(listText(on), "\n")[on.headerHeight():]; chosenTab(on) != "A1" || !slices.ContainsFunc(row, func(line string) bool {
			return strings.Contains(line, "tax forms") && strings.Contains(line, taskMark) == (pane.Count("working")+pane.Count("blocked") > 0)
		}) {
			t.Fatalf("the row of the session:\n%s", listText(on))
		}
		return detailText(on)
	}
	resting := rex.Task{Name: "scan", State: "idle", Note: "between two batches"}
	detail := show(resting, rex.Task{Name: "sort the receipts", State: "blocked", Note: "approve Bash: mv"},
		rex.Task{Name: "bind", State: "working", Note: "page 3 of 9"}, rex.Task{Name: "file them", State: "blocked"})
	if lacks := inOrder(detail, "o idle", taskMark+"1 in the background, 2 wait, 1 rests", "   sort the receipts  waits: approve Bash: mv",
		"   file them  waits", "   bind: page 3 of 9", "   scan  rests: between two batches", " enter open"); lacks != "" {
		t.Errorf("the detail lacks %q in its place:\n%s", lacks, strings.Join(detail, "\n"))
	}
	for want, tasks := range map[string][]rex.Task{
		taskMark + "1 waits":                           {{Name: "a", State: "blocked"}},
		taskMark + "1 rests":                           {resting},
		taskMark + "2 rest":                            {resting, {Name: "b", State: "idle"}},
		taskMark + "1 waits, 2 rest":                   {resting, {Name: "a", State: "blocked"}, {Name: "b", State: "idle"}},
		pulse[0] + " " + taskMark + "2 in the backgro": atWork("a", "b"),
	} {
		if detail := show(tasks...); !slices.ContainsFunc(detail, func(line string) bool { return strings.HasPrefix(line, " "+want) }) {
			t.Errorf("no line that starts with %q in the detail:\n%s", want, strings.Join(detail, "\n"))
		}
	}
	if detail := strings.Join(show(), "\n"); strings.Contains(detail, taskMark) {
		t.Errorf("a session that started nothing has a line for it:\n%s", detail)
	}
	// Past the lines there are for them, the last one counts the rest.
	var many []rex.Task
	for i := range maxDetailTasks + 2 {
		many = append(many, rex.Task{Name: "task " + string(rune('a'+i)), State: "working"})
	}
	if lacks := inOrder(show(many...), "   task a", "   task e", "   3 more"); lacks != "" {
		t.Errorf("the detail of many tasks lacks %q", lacks)
	}
}

// The detail is there when it has 50 columns beside the list, and the list has the board to
// itself when it does not. A detail too low for all of it keeps the question and the keys.
func TestDetailTakesTheRoomThereIs(t *testing.T) {
	m, _ := listBoard(t)
	for width, want := range map[int]int{80: 0, 105: 0, 106: 50, 130: 72, 169: 93, 300: 216} {
		sized := update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		if got := sized.detailWidth(); got != want || sized.listWidth() != width-want {
			t.Errorf("at %d columns the detail has %d and the list %d, want %d", width, got, sized.listWidth(), want)
		}
		for _, line := range strings.Split(ansi.Strip(sized.render()), "\n") {
			if got := len([]rune(line)); got > width {
				t.Errorf("at %d columns a line is %d wide: %q", width, got, line)
			}
		}
		if text := ansi.Strip(sized.render()); strings.Contains(text, rule) != (want > 0) || strings.Contains(text, floorJoint) != (want > 0) {
			t.Errorf("at %d columns the board has a rule, or lacks one:\n%s", width, text)
		}
	}
	if narrow := update(m, tea.WindowSizeMsg{Width: 105, Height: 30}); detailText(narrow) != nil ||
		!strings.Contains(listText(narrow), "We're building the shed from the kit.") {
		t.Errorf("a board too narrow for the detail:\n%s", ansi.Strip(narrow.render()))
	}

	keys := " " + answerButton + "  enter   " + freshKey + " fresh   " + clearKey + " clear"
	for height, want := range map[int]struct {
		said, asks bool
	}{30: {true, true}, 18: {true, true}, 14: {false, true}, 12: {false, true}, 10: {false, true}, 8: {false, true}, 7: {false, false}, 6: {false, false}} {
		low := update(m, tea.WindowSizeMsg{Width: 130, Height: height})
		detail := detailText(low)
		text := strings.Join(detail, "\n")
		if len(detail) != low.bodyHeight() || detail[len(detail)-1] != keys {
			t.Errorf("at %d rows the detail has %d lines for a body of %d, and ends with %q", height, len(detail), low.bodyHeight(), detail[len(detail)-1])
		}
		// What it asks is under its heading, or neither is there.
		if strings.Contains(text, saidHeading) != want.said || strings.Contains(text, " Asks") != want.asks || strings.Contains(text, "Paint it green?") != want.asks {
			t.Errorf("at %d rows the detail reads:\n%s", height, text)
		}
	}
	if gone := update(m, tea.WindowSizeMsg{Width: 130, Height: 4}); strings.Contains(ansi.Strip(gone.render()), answerButton) {
		t.Errorf("a board with no room for its body has a detail:\n%s", ansi.Strip(gone.render()))
	}

	// A message longer than its room shows its end, under a count.
	look := listLook()
	long := look.did["s1"]
	long.Said = nil
	for i := range 40 {
		long.Said = append(long.Said, fmt.Sprintf("Line %d of it.", i+1))
	}
	look.did["s1"] = long
	detail := detailText(update(m, look))
	if lacks := inOrder(detail, "Asks", saidHeading, "... 28 earlier lines", "Line 29 of it.", "Line 40 of it."); lacks != "" || strings.Contains(strings.Join(detail, "\n"), "Line 28 of it.") {
		t.Errorf("the detail of a long message lacks %q in its place, or has a line too many:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// The count has the lines that the message is not read back to.
	long.Earlier = 200
	look.did["s1"] = long
	if detail := detailText(update(m, look)); inOrder(detail, saidHeading, "... 228 earlier lines", "Line 29 of it.") != "" {
		t.Errorf("the detail of a message that is not read whole:\n%s", strings.Join(detail, "\n"))
	}
	// With no session in the list there is nothing to tell.
	if empty := update(m, panesMsg{}); empty.detailWidth() != 0 || strings.Contains(ansi.Strip(empty.render()), rule) {
		t.Errorf("an empty list has a detail:\n%s", ansi.Strip(empty.render()))
	}
}

// A click on the button of the detail opens the session, as enter does.
func TestDetailButtonOpensTheSession(t *testing.T) {
	m, opened := listBoard(t)
	x, y, width := m.detailButton()
	if text := strings.Split(ansi.Strip(m.render()), "\n")[y]; width != len(answerButton) || string([]rune(text)[x:x+width]) != answerButton {
		t.Fatalf("the button is said to be at %d, %d on %q", x, y, text)
	}
	for _, miss := range [][2]int{{x - 1, y}, {x + width, y}, {x, y - 1}, {x + 20, y - 8}} {
		next, cmd := m.Update(tea.MouseClickMsg{X: miss[0], Y: miss[1], Button: tea.MouseLeft})
		if cmd != nil || chosenTab(next.(model)) != "B1" {
			t.Errorf("a click at %v beside the button does something", miss)
		}
	}
	for _, hit := range []int{x, x + width - 1} {
		next, cmd := m.Update(tea.MouseClickMsg{X: hit, Y: y, Button: tea.MouseLeft})
		if cmd == nil {
			t.Fatalf("a click at %d on the button does nothing", hit)
		}
		m = update(next.(model), cmd())
	}
	if !slices.Equal(*opened, []string{"P-001 Garden shed", "P-001 Garden shed"}) {
		t.Errorf("the clicks opened %v", *opened)
	}
	// A session that does not wait has no button.
	if _, _, width := press(m, "G").detailButton(); width != 0 {
		t.Error("the detail of a session with no report has a button")
	}
}

// marked writes spans as text, with marks for the styles that dress it: slanted between
// slashes, bold between stars, and dim between tildes.
func marked(spans []span) string {
	var text strings.Builder
	for _, s := range spans {
		open, shut := "", ""
		for _, dress := range []struct {
			on   bool
			mark string
		}{{s.style.GetItalic(), "/"}, {s.style.GetBold(), "*"}, {s.style.GetFaint(), "~"}} {
			if dress.on {
				open, shut = open+dress.mark, dress.mark+shut
			}
		}
		// What is on a ground of its own is between brackets.
		if hasBackground(s.style) {
			open, shut = "["+open, shut+"]"
		}
		text.WriteString(open + s.text + shut)
	}
	return text.String()
}

// What a message emphasises is slanted, without the marks that say so. A mark that sets
// nothing off stays: that of a list, of a name, of a glob. Code is as it was written.
func TestSaidEmphasis(t *testing.T) {
	fence := "```"
	for name, tt := range map[string]struct {
		said []string
		want []string
	}{
		"an aside in asterisks":    {[]string{"Done. *(More on that later.)*"}, []string{"Done. /(More on that later.)/"}},
		"a word in underscores":    {[]string{"It is _not_ merged."}, []string{"It is /not/ merged."}},
		"strong":                   {[]string{"**Next:** merge it."}, []string{"*Next:* merge it."}},
		"strong and slanted":       {[]string{"***Stop.*** Read _**this**_."}, []string{"/*Stop.*/ Read /*this*/."}},
		"a bullet of an asterisk":  {[]string{"* one", "* *two*"}, []string{"* one", "* /two/"}},
		"a bullet of a dash":       {[]string{"- one", "  - _two_"}, []string{"- one", "  - /two/"}},
		"a numbered item":          {[]string{"1. *one*"}, []string{"1. /one/"}},
		"a name with underscores":  {[]string{"I renamed read_file and _write_file."}, []string{"I renamed read_file and _write_file."}},
		"a glob":                   {[]string{"Apply 0*.patch and *.diff, 2*3 times."}, []string{"Apply 0*.patch and *.diff, 2*3 times."}},
		"a code span":              {[]string{"Run `go test ./... -run _x_` and *wait*."}, []string{"Run `go test ./... -run _x_` and /wait/."}},
		"a fenced block":           {[]string{fence, "x := *p + _y_", fence}, []string{"  x := *p + _y_"}},
		"a heading":                {[]string{"## The *one* thing"}, []string{"*The */*one*/* thing*"}},
		"a row of a table":         {[]string{"| *a* | b_c |"}, []string{"| /a/ | b_c |"}},
		"a mark without a partner": {[]string{"An *open mark, and 5 * 3."}, []string{"An *open mark, and 5 * 3."}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, line := range (model{}).saidLines(tt.said, 60) {
				got = append(got, marked(line))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	// Slanted text that takes more than a line is slanted on each, and breaks where plain
	// text does.
	long := "The plan holds. *(One thing to know: the second step waits on the first, and the third on both.)* That is all."
	var got, text []string
	for _, line := range (model{}).saidLines([]string{long}, 40) {
		got, text = append(got, marked(line)), append(text, strings.ReplaceAll(marked(line), "/", ""))
	}
	want := []string{
		"The plan holds. /(One thing to know: the/",
		"/second step waits on the first, and the/",
		"/third on both.)/ That is all.",
	}
	if plain := strings.Split(ansi.Wrap(undressed(long), 40, ""), "\n"); !slices.Equal(got, want) || !slices.Equal(text, plain) {
		t.Errorf("got %q, want %q, with the breaks of %q", got, want, plain)
	}
	// A table is cut off at the width with its styles.
	if got := marked(clip(dressed("| *slanted* | and a long cell |", normal, nil), 20)); got != "| /slanted/ | and a..." {
		t.Errorf("a row cut off reads %q", got)
	}

	// The board draws it so, and says a message once that is the question alone.
	m, _ := listBoard(t)
	look := listLook()
	did := look.did["s1"]
	did.Said = []string{"The shed is up. *(The door sticks.)*", "", "Paint it _green_?"}
	look.did["s1"] = did
	m = update(m, look)
	if drawn := m.render(); !strings.Contains(drawn, "\x1b[3m(The door sticks.)\x1b[m") || strings.Contains(ansi.Strip(drawn), "*(The") ||
		!strings.Contains(ansi.Strip(drawn), "Paint it green?") {
		t.Errorf("the detail draws the message as:\n%q", strings.Join(detailText(m), "\n"))
	}
	did.Said, did.Text = []string{"Paint it _green_?"}, "Paint it green?"
	look.did["s1"] = did
	if detail := strings.Join(detailText(update(m, look)), "\n"); strings.Contains(detail, saidHeading) {
		t.Errorf("a message that is the question alone is said twice:\n%s", detail)
	}
}

// The end of a message shows, under a line that counts what comes before it.
func TestLastLines(t *testing.T) {
	lines := func(texts ...string) [][]span {
		var lines [][]span
		for _, text := range texts {
			if text == "" {
				lines = append(lines, nil)
				continue
			}
			lines = append(lines, []span{{text, normal}})
		}
		return lines
	}
	for name, tt := range map[string]struct {
		lines   [][]span
		earlier int
		height  int
		want    []string
	}{
		"all of it fits":             {lines("a", "b", "c"), 0, 3, []string{"a", "b", "c"}},
		"one line too many":          {lines("a", "b", "c", "d"), 0, 3, []string{"~... 2 earlier lines~", "c", "d"}},
		"far too many":               {lines("a", "b", "c", "d", "e", "f"), 0, 3, []string{"~... 4 earlier lines~", "e", "f"}},
		"an empty line at the cut":   {lines("a", "b", "", "d", "e"), 0, 4, []string{"~... 3 earlier lines~", "d", "e"}},
		"lines that are not read":    {lines("a", "b", "c"), 7, 3, []string{"~... 8 earlier lines~", "b", "c"}},
		"one line that is not read":  {lines("a", "b"), 1, 3, []string{"~... 1 earlier line~", "a", "b"}},
		"room for the count alone":   {lines("a", "b"), 0, 1, []string{"~... 2 earlier lines~"}},
		"nothing but the lines read": {nil, 0, 3, nil},
	} {
		var got []string
		for _, line := range lastLines(tt.lines, tt.earlier, tt.height) {
			got = append(got, marked(line))
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

// What a recap tells of a session is under three labels of one style, each with its text
// wrapped beside it and none cut off.
func TestDetailLabels(t *testing.T) {
	plan := "Quit the editor, then run the plan that is saved under the notes of the first issue."
	got := labelled([][2]string{{goalLabel, "Craft the first issue."}, {stepLabel, plan}, {waitLabel, "Your answers."}}, 40)
	var lines []string
	for _, line := range got {
		lines = append(lines, marked(line))
	}
	want := []string{
		"*Goal        *Craft the first issue.",
		"*Next        *Quit the editor, then run",
		"*            *the plan that is saved under",
		"*            *the notes of the first",
		"*            *issue.",
		"*Waiting on  *Your answers.",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	// The column is as wide as the labels that have a text.
	short := labelled([][2]string{{goalLabel, "Craft it."}, {stepLabel, ""}, {waitLabel, ""}}, 40)
	if len(short) != 1 || marked(short[0]) != "*Goal  *Craft it." {
		t.Errorf("with a goal alone: %d lines, %v", len(short), short)
	}
	if none := labelled([][2]string{{goalLabel, ""}, {stepLabel, ""}}, 40); none != nil {
		t.Errorf("with no text: %v", none)
	}
	for about, want := range map[string]string{
		"Goal: craft the first issue.":      "Craft the first issue.",
		"goal:  Craft it.":                  "Craft it.",
		"We're building the shed.":          "We're building the shed.",
		"Goals: two of them.":               "Goals: two of them.",
		"Goal:":                             "Goal:",
		"":                                  "",
		"Goal: \u00e9crire le num\u00e9ro.": "\u00c9crire le num\u00e9ro.",
	} {
		if got := goal(about); got != want {
			t.Errorf("the goal of %q is %q, want %q", about, got, want)
		}
	}

	// On the board: the recap's waiting is apart from its next step, and whole.
	m, _ := listBoard(t)
	look := listLook()
	did := look.did["s1"]
	did.About = "Goal: craft the first issue; a plan for the notes is also ready."
	did.Next = "Quit the editor, then run the plan. Awaiting your answers, asked in chat: the claim of the issue in one sentence, " +
		"and what the mayor said about the bridge that summer."
	look.did["s1"] = did
	detail := detailText(update(m, look))
	text, _, _ := strings.Cut(strings.Join(detail, "\n"), saidHeading)
	if lacks := inOrder(detail,
		" Goal        Craft the first issue; a plan for the notes is also",
		"             ready.",
		" Next        Quit the editor, then run the plan.",
		" Waiting on  Your answers, asked in chat: the claim of the issue in",
		"             one sentence, and what the mayor said about the bridge",
		"             that summer.",
		saidHeading,
	); lacks != "" || strings.Contains(text, "...") || strings.Contains(text, "Awaiting") || strings.Contains(text, nextLabel) {
		t.Errorf("the detail lacks %q in its place, or cuts a line off:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// A card has the recap's next step as the recap tells it, with what it waits on.
	look.did["s4"] = claude.Activity{About: did.About, Next: "Run the plan. Awaiting your answer."}
	if cards := ansi.Strip(press(update(m, look), viewKey).render()); !strings.Contains(cards, nextLabel+"Run the plan. Awaiting your") {
		t.Errorf("the card of a session with a recap:\n%s", cards)
	}
}

// A section of the detail starts with a line that has its name in bold, a rule, and how long
// ago its text came.
func TestDetailHeadings(t *testing.T) {
	ago := time.Now().Add(-5*time.Minute - time.Second)
	for name, tt := range map[string]struct {
		at    time.Time
		width int
		want  string
	}{
		"with an age":        {ago, 40, "*Asks*~ " + strings.Repeat(floor, 21) + "~~ 5 minutes ago~"},
		"without one":        {time.Time{}, 40, "*Asks*~ " + strings.Repeat(floor, 35) + "~~~"},
		"the shortest rule":  {ago, 22, "*Asks*~ " + strings.Repeat(floor, 3) + "~~ 5 minutes ago~"},
		"no room for both":   {ago, 21, "*Asks*~ " + strings.Repeat(floor, 16) + "~~~"},
		"no room for a rule": {ago, 5, "*Asks*~~"},
	} {
		if got := marked(heading("Asks", tt.at, tt.width)); got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}

	m, _ := listBoard(t)
	look := listLook()
	pane, did := look.panes["s1"], look.did["s1"]
	pane.Since, did.SaidAt = time.Now().Add(-3*time.Hour-time.Minute), time.Now().Add(-26*time.Hour)
	look.panes["s1"], look.did["s1"] = pane, did
	m = update(m, look)
	detail := detailText(m)
	width := min(m.detailWidth()-ruleWidth-2, maxDetailText)
	for _, want := range []string{
		" " + saidHeading + " " + strings.Repeat(floor, width-len(saidHeading)-len("  1 day ago")) + " 1 day ago",
		" Asks " + strings.Repeat(floor, width-len("Asks")-len("  3 hours ago")) + " 3 hours ago",
	} {
		if !slices.Contains(detail, want) {
			t.Errorf("the detail lacks the line %q:\n%s", want, strings.Join(detail, "\n"))
		}
	}
	// The name of a section is in bold, which its text is not.
	if drawn := m.render(); !strings.Contains(drawn, "\x1b[1m"+saidHeading+"\x1b[m") || !strings.Contains(drawn, "\x1b[1mAsks\x1b[m") {
		t.Errorf("the headings are not in bold:\n%q", drawn)
	}
}

// Code in a message is as bright as the text around it, and on a band: a code span as wide
// as its text, and a fenced block as wide as the text goes. Without a band, a block is
// indented, and a span keeps its marks.
func TestSaidCode(t *testing.T) {
	fence := "```"
	said := []string{
		"Run `go test ./...` and **`make lint`**, then _read `x_y`_.",
		fence + "sh",
		"go test ./... -run TestOneWithAVeryLongNameThatGoesOn",
		"",
		"  make lint",
		fence,
		"| `a` | b |",
	}
	on := model{background: color.Black}
	var got []string
	for _, line := range on.saidLines(said, 40) {
		got = append(got, marked(line))
	}
	want := []string{
		"Run [go test ./...] and [*make lint*], then",
		"/read /[/x_y/].",
		"[ go test ./... -run TestOneWithAVery... ]",
		"[                                        ]",
		"[   make lint                            ]",
		"| [a] | b |",
	}
	if !slices.Equal(got, want) {
		t.Errorf("on a known background:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range on.saidLines(said, 40) {
		for _, s := range line {
			if s.style.GetFaint() {
				t.Errorf("%q is dim", s.text)
			}
		}
	}
	// The band is the gray of the board on the terminal's background, and fills its line.
	block := on.saidLines(said[1:6], 40)
	if ground := block[0][0].style.GetBackground(); ground != on.mix(on.ink(gray), codeShare) || spanWidth(block[0]) != 40 {
		t.Errorf("the band is %v, %d wide", ground, spanWidth(block[0]))
	}

	got = nil
	for _, line := range (model{}).saidLines(said, 40) {
		got = append(got, marked(line))
	}
	want = []string{
		"Run `go test ./...` and *`make lint`*,",
		"then /read //`x_y`/.",
		"  go test ./... -run TestOneWithAVery...",
		"",
		"    make lint",
		"| `a` | b |",
	}
	if !slices.Equal(got, want) {
		t.Errorf("on an unknown background:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A line of a message that takes more than one row goes on under its text: past the mark
// of a list item, and past its indent.
func TestSaidHangingIndent(t *testing.T) {
	said := []string{
		"A paragraph that is long enough to wrap starts each of its rows at the edge.",
		"- A bullet whose text is long enough to wrap goes on under its text.",
		"* So does one with an *asterisk for a mark*, slanted text and all.",
		"  - A nested one goes on under its own text, further in.",
		"    More of the nested item, on a line of its own in the message.",
		"1. A numbered item goes on past its number and the dot.",
		"12) And a longer number takes its item further in still.",
		"- [ ] A task goes on under its box, which is part of its text.",
		"-not a list item, since nothing parts the dash from the text of it.",
	}
	var got []string
	for _, line := range (model{}).saidLines(said, 40) {
		got = append(got, marked(line))
	}
	want := []string{
		"A paragraph that is long enough to wrap",
		"starts each of its rows at the edge.",
		"- A bullet whose text is long enough to",
		"  wrap goes on under its text.",
		"* So does one with an /asterisk for a/",
		"  /mark/, slanted text and all.",
		"  - A nested one goes on under its own",
		"    text, further in.",
		"    More of the nested item, on a line",
		"    of its own in the message.",
		"1. A numbered item goes on past its",
		"   number and the dot.",
		"12) And a longer number takes its item",
		"    further in still.",
		"- [ ] A task goes on under its box,",
		"  which is part of its text.",
		"-not a list item, since nothing parts",
		"the dash from the text of it.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range got {
		if w := ansi.StringWidth(strings.NewReplacer("/", "").Replace(line)); w > 40 {
			t.Errorf("%q is %d wide", line, w)
		}
	}
	// A line with too little room beside its indent wraps from the edge.
	deep := strings.Repeat(" ", 26) + "- far in, with a text that is long"
	got = nil
	for _, line := range (model{}).saidLines([]string{deep}, 40) {
		got = append(got, marked(line))
	}
	if want := strings.Split(ansi.Wrap(deep, 40, ""), "\n"); !slices.Equal(got, want) || len(got) < 2 {
		t.Errorf("a line far in: got %q, want %q", got, want)
	}
}
