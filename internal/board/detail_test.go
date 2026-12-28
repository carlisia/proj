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

// under returns the rows of the detail that a label has: its text, without the column of the
// labels, down to the empty row that ends it. It has none for a label that the detail lacks.
func under(detail []string, label string) []string {
	at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, " "+label+"  ") })
	if at < 0 {
		return nil
	}
	// The text starts where that of the first row does.
	column := len(detail[at]) - len(strings.TrimLeft(detail[at][1+len(label):], " "))
	var rows []string
	for _, line := range detail[at:] {
		if line == "" || len(line) < column {
			break
		}
		rows = append(rows, line[column:])
	}
	return rows
}

// quotedText returns the rows that the detail has under the heading of the latest message,
// each without the mark that quotes it. It fails the test for a row that has no mark.
func quotedText(t *testing.T, detail []string) []string {
	t.Helper()
	at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, " "+saidHeading) })
	if at < 0 {
		return nil
	}
	rest := detail[at+1 : len(detail)-1]
	for len(rest) > 0 && rest[len(rest)-1] == "" {
		rest = rest[:len(rest)-1]
	}
	var rows []string
	for _, line := range rest {
		text, quoted := strings.CutPrefix(line+" ", " "+quoteMark)
		if !quoted && !strings.HasPrefix(line, " ... ") {
			t.Fatalf("the row %q of the message has no mark:\n%s", line, strings.Join(detail, "\n"))
		}
		rows = append(rows, strings.TrimRight(text, " "))
	}
	return rows
}

// tall returns a board with rows enough for the detail to have the message of its first
// session whole.
func tall(m model) model {
	return update(m, tea.WindowSizeMsg{Width: m.width, Height: m.height + 8})
}

// The detail tells of the selected session what a row has no room for.
func TestDetailOfTheSelectedSession(t *testing.T) {
	m, _ := listBoard(t)
	m = tall(m)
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
		"tab B1", " Goal  We're building the shed from the kit.", " Asks  Paint it green?", saidHeading, " "+quoteMark+"The shed",
		quoteMark+"The kit has two paints:", quoteMark+"| paint | coats |", quoteMark+"| green | 2 |", " "+quoteMark+codeIndent+"paint --color green",
	); lacks != "" {
		t.Errorf("the detail lacks %q in its place:\n%s", lacks, strings.Join(detail, "\n"))
	}
	text := strings.Join(detail, "\n")
	// A fenced block has its lines whole, cut off, and neither its fence nor a heading's mark.
	if strings.Contains(text, "```") || strings.Contains(text, "#") || !strings.Contains(text, "the-whole-sh...\n") {
		t.Errorf("the message in the detail:\n%s", text)
	}
	// Every row of the message is after the mark that quotes it, the empty ones too.
	if said := quotedText(t, detail); len(said) != 8 || said[0] != "The shed" || said[1] != "" || said[4] != "| paint | coats |" {
		t.Errorf("the message is quoted as %q", said)
	}
	// Each label is between two empty lines.
	at := slices.Index(detail, " Asks  Paint it green?")
	if at < 3 || !slices.Equal(detail[at-3:at+2], []string{"", " Goal  We're building the shed from the kit.", "", detail[at], ""}) ||
		!strings.HasPrefix(detail[at+2], " "+saidHeading) {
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
		"C1":  {" fence quote  ", "x failed", "tab C1", " Failed  API Error: 529", failedButton + "  enter"},
		"D1":  {" recipe book  ", "$ commit ready", " Commit  feat: Add the index", commitButton + "  enter"},
		"A10": {" P-004 Kiln  ", "+ unread", "tab A10", saidHeading, "The kiln is booked for Friday.", " enter open   f fresh"},
		"A2":  {" P-002 Bread  ", "* working", " Doing  Read recipe.md", saidHeading, "Kneading now.", " enter open   f fresh"},
		"AA1": {
			" seed list  ", "* working", "tab AA1   seeds/ @ main", " Workers  2 running, 1 waits, 1 rests",
			"          count the seeds  waits: approve Bash: ls", "          watch the tray", "          npm run dev",
			"          sort the packets  rests", " enter open",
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
	if lacks := inOrder(cleared, "+ unread", " "+clearedLabel+"  "+clearedMark+" Paint it green?", " enter open   "+freshKey+" fresh   "+clearKey+" needs you again"); lacks != "" {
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

// What a session asks is in the hue of its state, a step toward the terminal's background
// and never bold: the mark of the state is the loud one, and it stays bold in all of the hue.
func TestDetailAsksInADimmerHue(t *testing.T) {
	m, _ := listBoard(t)
	m = tall(m)
	cleared := press(m, clearKey)
	for tab, tt := range map[string]struct {
		board      model
		hue        hue
		mark, asks string
	}{
		"B1":          {m, yellow, "! needs you", "Paint it green?"},
		"C1":          {m, red, "x failed", "API Error: 529"},
		"D1":          {m, purple, "$ commit ready", "feat: Add the index"},
		"B1, cleared": {cleared, green, "+ unread", "Paint it green?"},
	} {
		on := tt.board
		for range on.rows {
			if !strings.HasPrefix(tab, chosenTab(on)+",") && chosenTab(on) != tab {
				on = press(on, "j")
			}
		}
		for _, ground := range []color.Color{nil, color.Black, color.White} {
			if ground != nil {
				on = update(on, tea.BackgroundColorMsg{Color: ground})
			}
			full := on.ink(tt.hue)
			ink := on.askInk(full)
			got, isRGBA := ink.GetForeground().(color.RGBA)
			if !isRGBA || ink.GetBold() || ink.GetFaint() {
				t.Fatalf("%s on %v: what it asks is in %v, bold %v, faint %v", tab, ground, ink.GetForeground(), ink.GetBold(), ink.GetFaint())
			}
			// A terminal that does not tell its background has the hue as it is. On one that
			// does, the ink is between the hue and the ground, and nearer to the hue.
			if ground == nil && got != full {
				t.Errorf("%s with no background known: what it asks is in %v, want %v", tab, got, full)
			}
			if ground != nil {
				edge, _, _, _ := ground.RGBA()
				if near, far := int(got.G)-int(full.G), int(got.G)-int(edge>>8); near == 0 || near*near >= far*far {
					t.Errorf("%s on %v: what it asks is in %v, between %v and the ground", tab, ground, got, full)
				}
			}
			drawn := on.render()
			_, detail, _ := strings.Cut(drawn, rule)
			if !strings.Contains(detail, ink.Render(tt.asks)) || strings.Contains(detail, bold.Foreground(full).Render(tt.asks)) {
				t.Errorf("%s on %v: the detail lacks %q in the ink of what a session asks, or has it in bold:\n%q", tab, ground, tt.asks, detail)
			}
			if !strings.Contains(detail, bold.Foreground(full).Render(tt.mark)) {
				t.Errorf("%s on %v: the detail lacks %q in bold and in all of its hue:\n%q", tab, ground, tt.mark, detail)
			}
		}
	}
	if askShare <= 0.5 || askShare >= 1 {
		t.Errorf("what a session asks has %v of its hue", askShare)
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
		if asks = under(detail, "Asks"); asks == nil {
			t.Fatalf("the detail has no label for what is asked:\n%s", strings.Join(detail, "\n"))
		}
		return asks, quotedText(t, detail)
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
			[]string{"Paint the `door` green?"}, []string{"The shed is up."},
		},
		"an end of two lines": {
			"Waiting for you: the color of the door", []string{"Both coats are dry.", "", "Waiting for you:", "", "- the color of the door"},
			[]string{"Waiting for you: the color of the door"}, []string{"Both coats are dry."},
		},
		"a line after what it asks": {
			"Paint the door green?", []string{"Paint the door green?", "", "The brush is by the door."},
			[]string{"Paint the door green?"}, []string{"Paint the door green?", "", "The brush is by the door."},
		},
		"what Claude Code asks for": {
			"approve Bash: ls", []string{"I need to look.", "", "Paint the door green?"},
			[]string{"approve Bash: ls"}, []string{"I need to look.", "", "Paint the door green?"},
		},
		"the message alone": {"Paint the door green?", []string{"Paint the **door** green?"}, []string{"Paint the door green?"}, nil},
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
	if !slices.Equal(asks, []string{"Paint the door green?"}) || !slices.Equal(message, []string{"The shed is up."}) {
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
	// The count is in words beside the label, after the dot of a session that rests while a
	// task of it works, and the names are under it, where its text starts.
	if got, want := under(detail, tasksLabel), []string{
		pulse[0] + " 1 running, 2 wait, 1 rests", "sort the receipts  waits: approve Bash: mv", "file them  waits", "bind: page 3 of 9", "scan  rests: between two batches",
	}; !slices.Equal(got, want) || inOrder(detail, "o idle", " "+tasksLabel+"  "+pulse[0]+" 1 running", " enter open") != "" {
		t.Errorf("under %s the detail has %q, want %q:\n%s", tasksLabel, got, want, strings.Join(detail, "\n"))
	}
	for want, tasks := range map[string][]rex.Task{
		"1 waits":                        {{Name: "a", State: "blocked"}},
		"1 rests":                        {resting},
		"2 rest":                         {resting, {Name: "b", State: "idle"}},
		"1 waits, 2 rest":                {resting, {Name: "a", State: "blocked"}, {Name: "b", State: "idle"}},
		pulse[0] + " 1 running":          atWork("a"),
		pulse[0] + " 2 running":          atWork("a", "b"),
		pulse[0] + " 1 running, 1 waits": {{Name: "a", State: "working"}, {Name: "b", State: "blocked"}},
		pulse[0] + " 3 running, 2 wait":  append(atWork("a", "b", "c"), rex.Task{Name: "d", State: "blocked"}, rex.Task{Name: "e", State: "blocked"}),
		pulse[0] + " 1 running, 1 rests": {resting, {Name: "a", State: "working"}},
	} {
		if got := under(show(tasks...), tasksLabel); len(got) != len(tasks)+1 || got[0] != want {
			t.Errorf("the count of %d tasks reads %q, want %q", len(tasks), got, want)
		}
	}
	if detail := strings.Join(show(), "\n"); strings.Contains(detail, tasksLabel) || strings.Contains(detail, taskMark) {
		t.Errorf("a session that started nothing has a line for it:\n%s", detail)
	}
	// A name and a note too long for a row go on under the name, on a row more at most.
	long := under(show(rex.Task{Name: "paint the shed", State: "blocked", Note: "approve Bash: " + strings.Repeat("paint --coat ", 12)}, resting), tasksLabel)
	if len(long) != 2+maxTaskRows || !strings.HasPrefix(long[1], "paint the shed  waits: approve Bash: paint") ||
		!strings.HasPrefix(long[2], "paint --coat") || !strings.HasSuffix(long[2], "...") || long[3] != "scan  rests: between two batches" {
		t.Errorf("a task with a long note has %q", long)
	}
	// Past the lines there are for them, the last one counts the rest.
	var many []rex.Task
	for i := range maxDetailTasks + 2 {
		many = append(many, rex.Task{Name: "task " + string(rune('a'+i)), State: "working"})
	}
	if got := under(show(many...), tasksLabel); len(got) != maxDetailTasks+1 || got[1] != "task a" || got[maxDetailTasks-1] != "task e" || got[maxDetailTasks] != "3 more" {
		t.Errorf("under %s the detail of many tasks has %q", tasksLabel, got)
	}
}

// A session at work tells how long ago the session began, and not how long ago it last
// reported that it works, which it does at every step. One whose transcript tells no start
// counts from its report, as a session in any other state does.
func TestDetailTimesAWorkingSessionFromItsStart(t *testing.T) {
	m, _ := listBoard(t)
	first := func(session, tab string, pane rex.Pane, began time.Duration) string {
		t.Helper()
		look := listLook()
		did := look.did[session]
		if did.Began = (time.Time{}); began > 0 {
			did.Began = time.Now().Add(-began - 5*time.Second)
		}
		look.panes[session], look.did[session] = pane, did
		on := update(m, look)
		for range on.rows {
			if chosenTab(on) != tab {
				on = press(on, "j")
			}
		}
		if chosenTab(on) != tab {
			t.Fatalf("the board has no row for %s", tab)
		}
		return detailText(on)[0]
	}
	reported := time.Now().Add(-6*time.Minute - 5*time.Second)
	working := rex.Pane{Label: "A2 - P-002 Bread", State: "working", Since: reported}
	resting := rex.Pane{Label: "A2 - P-002 Bread", State: "working", Kind: background, Since: reported, Tasks: atWork("proof")}
	for name, tt := range map[string]struct {
		pane  rex.Pane
		began time.Duration
		want  string
	}{
		"at work":                         {working, 10 * time.Hour, "* working for 10 hours"},
		"at work, with no start":          {working, 0, "* working for 6 minutes"},
		"at work through what it started": {resting, 3 * 24 * time.Hour, "* working for 3 days"},
		"at work without its own report":  {rex.Pane{Label: "A2 - P-002 Bread", State: "working"}, 2 * time.Minute, "* working for 2 minutes"},
		"with neither time":               {rex.Pane{Label: "A2 - P-002 Bread", State: "working"}, 0, "* working"},
	} {
		if got := first("s2", "A2", tt.pane, tt.began); !strings.HasSuffix(got, "  "+tt.want) {
			t.Errorf("a session %s: the detail starts with %q, want %q at its end", name, got, tt.want)
		}
	}
	// A session in another state has been in it since its report, whenever it began.
	for name, tt := range map[string]struct {
		session, tab string
		pane         rex.Pane
		want         string
	}{
		"that waits":   {"s1", "B1", rex.Pane{Label: "B1 - P-001 Garden shed", State: "blocked", Kind: "question", Message: "Paint it green?", Since: reported}, "! needs you for 6 minutes"},
		"that rests":   {"s5", "A1", rex.Pane{Label: "A1 - tax forms", State: "idle", Since: reported}, "o idle for 6 minutes"},
		"that is done": {"s4", "A10", rex.Pane{Label: "A10 - P-004 Kiln", State: "done", Since: reported}, "+ unread for 6 minutes"},
	} {
		if got := first(tt.session, tt.tab, tt.pane, 10*time.Hour); !strings.HasSuffix(got, "  "+tt.want) {
			t.Errorf("a session %s: the detail starts with %q, want %q at its end", name, got, tt.want)
		}
	}
}

// Before its name, a task of the detail has how long ago it began: in dim, in a column as
// wide as the longest of the times, whatever the task does now. A task whose record tells
// no time leaves its place empty, and a list in which none tells has no column.
func TestDetailTimesTheTasksOfASession(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	show := func(tasks ...rex.Task) (model, []string) {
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
		return on, under(detailText(on), tasksLabel)
	}
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	on, got := show(
		rex.Task{Name: "scan", State: "idle", Note: "between two batches", Since: ago(40 * time.Second)},
		rex.Task{Name: "sort the receipts", State: "blocked", Note: "approve Bash: mv", Since: ago(9 * time.Minute)},
		rex.Task{Name: "bind", State: "working", Note: "page 3 of 9", Since: ago(3 * time.Hour)},
		rex.Task{Name: "file them", State: "blocked"},
		rex.Task{Name: "press", State: "working", Since: ago(50 * time.Hour)},
	)
	if want := []string{
		pulse[0] + " 2 running, 2 wait, 1 rests",
		" 9m  sort the receipts  waits: approve Bash: mv",
		"     file them  waits",
		" 3h  bind: page 3 of 9",
		" 2d  press",
		"40s  scan  rests: between two batches",
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has\n%s\nwant\n%s", tasksLabel, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if drawn := on.render(); !strings.Contains(drawn, dim.Render(" 9m  ")) || !strings.Contains(drawn, dim.Render("     ")+"file them") {
		t.Errorf("the time of a task is not in dim, or the place of one is not empty:\n%q", drawn)
	}

	// The rows of a long note go on under the name, and are cut within the width that the
	// column leaves.
	note := "approve Bash: " + strings.Repeat("paint --coat ", 12)
	_, long := show(rex.Task{Name: "paint the shed", State: "blocked", Note: note, Since: ago(12 * time.Minute)}, rex.Task{Name: "scan", State: "idle"})
	_, bare := show(rex.Task{Name: "paint the shed", State: "blocked", Note: note}, rex.Task{Name: "scan", State: "idle"})
	if len(long) != 2+maxTaskRows || !strings.HasPrefix(long[1], "12m  paint the shed  waits: approve Bash: paint") ||
		!strings.HasPrefix(long[2], "     ") || strings.TrimLeft(long[2], " ") != long[2][5:] || !strings.HasSuffix(long[2], "...") || long[3] != "     scan  rests" {
		t.Errorf("a task with a time and a long note has %q", long)
	}
	// Without a time the same rows start at the names, and are as wide at most.
	if len(bare) != len(long) || !strings.HasPrefix(bare[1], "paint the shed  waits") || bare[3] != "scan  rests" || len(long[1]) > max(len(bare[1]), len(bare[2])) {
		t.Errorf("without a time the task has %q, and with one %q", bare, long)
	}
	// The column is as wide as the longest time, wherever in the list that one is.
	if _, got := show(rex.Task{Name: "glue", State: "working", Since: ago(12 * time.Minute)}, rex.Task{Name: "trim", State: "working", Since: ago(5 * time.Minute)}); !slices.Equal(got[1:], []string{"12m  glue", " 5m  trim"}) {
		t.Errorf("two tasks with times of two widths have %q", got)
	}
	// The line that counts the tasks past those that are named is under the names.
	var many []rex.Task
	for i := range maxDetailTasks + 2 {
		many = append(many, rex.Task{Name: "task " + string(rune('a'+i)), State: "working", Since: ago(time.Duration(i+1) * time.Minute)})
	}
	if _, got := show(many...); len(got) != maxDetailTasks+1 || got[1] != "1m  task a" || got[maxDetailTasks-1] != "5m  task e" || got[maxDetailTasks] != "    3 more" {
		t.Errorf("under %s the detail of many tasks has %q", tasksLabel, got)
	}
}

// The detail is there when it has 50 columns beside the list, and the list has the board to
// itself when it does not. A detail too low for all of it keeps the question and the keys.
func TestDetailTakesTheRoomThereIs(t *testing.T) {
	m, _ := listBoard(t)
	for width, want := range map[int]int{80: 0, 117: 0, 118: 50, 130: 62, 169: 82, 300: 204} {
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
	}{30: {true, true}, 18: {true, true}, 14: {false, true}, 12: {false, true}, 10: {false, true}, 8: {false, true}, 7: {false, true}, 6: {false, false}} {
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
	if lacks := inOrder(detail, "Asks", saidHeading, "... 35 earlier lines", "Line 36 of it.", "Line 40 of it."); lacks != "" || strings.Contains(strings.Join(detail, "\n"), "Line 35 of it.") {
		t.Errorf("the detail of a long message lacks %q in its place, or has a line too many:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// The count has the lines that the message is not read back to.
	long.Earlier = 200
	look.did["s1"] = long
	if detail := detailText(update(m, look)); inOrder(detail, saidHeading, "... 235 earlier lines", "Line 36 of it.") != "" {
		t.Errorf("the detail of a message that is not read whole:\n%s", strings.Join(detail, "\n"))
	}
	// With no session in the list there is nothing to tell.
	if empty := update(m, panesMsg{}); empty.detailWidth() != 0 || strings.Contains(ansi.Strip(empty.render()), rule) {
		t.Errorf("an empty list has a detail:\n%s", ansi.Strip(empty.render()))
	}
}

// The latest message has a third of the detail's rows at most, with its heading, however
// many the labels leave to it. The rows under it are empty, down to the keys.
func TestSaidHasACeiling(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	long := look.did["s1"]
	long.Said = nil
	for i := range 40 {
		long.Said = append(long.Said, fmt.Sprintf("Line %d of it.", i+1))
	}
	for _, earlier := range []int{0, 200} {
		long.Earlier = earlier
		look.did["s1"] = long
		for _, height := range []int{18, 24, 30, 40, 46, 60, 90} {
			detail := detailText(update(update(m, look), tea.WindowSizeMsg{Width: 130, Height: height}))
			text := strings.Join(detail, "\n")
			at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, " "+saidHeading) })
			said := quotedText(t, detail)
			most := max(len(detail)/saidShare, minDetailSaid+1)
			if at < 0 || len(said)+1 != most {
				t.Fatalf("at %d rows the message has %d of the detail's %d, with its heading, want %d:\n%s", height, len(said)+1, len(detail), most, text)
			}
			// It says how many lines come earlier: those not shown, and those not read.
			first := 40 - (len(said) - 1) + 1
			if said[0] != fmt.Sprintf(" ... %d earlier lines", earlier+first-1) || said[1] != fmt.Sprintf("Line %d of it.", first) || said[len(said)-1] != "Line 40 of it." {
				t.Errorf("at %d rows the message is %q", height, said)
			}
			for _, line := range detail[at+1+len(said) : len(detail)-1] {
				if line != "" {
					t.Errorf("at %d rows the detail has %q under its message:\n%s", height, line, text)
				}
			}
			if !strings.Contains(detail[len(detail)-1], answerButton) || inOrder(detail, " Goal", " Asks", saidHeading) != "" {
				t.Errorf("at %d rows the detail reads:\n%s", height, text)
			}
		}
	}

	// The labels have their rows first: a message has no more than they leave.
	steps := long
	steps.Said, steps.Earlier = long.Said[:12], 0
	look.did["s1"] = steps
	pane := look.panes["s1"]
	for i := range 6 {
		pane.Tasks = append(pane.Tasks, rex.Task{Name: fmt.Sprintf("crewmate: lane %d", i+1), State: "working"})
	}
	look.panes["s1"] = pane
	detail := detailText(update(update(m, look), tea.WindowSizeMsg{Width: 130, Height: 27}))
	if said := quotedText(t, detail); len(detail) != 20 || len(said) != 3 || said[0] != " ... 10 earlier lines" || inOrder(detail, " Workers", "crewmate: lane 6", " Asks", saidHeading) != "" {
		t.Errorf("a detail with many labels has a message of %q:\n%s", said, strings.Join(detail, "\n"))
	}
}

// The end of a message may start at a line that starts a part of it.
func TestStarts(t *testing.T) {
	paragraphs := []string{"One.", "", "Two.", "Still two.", "", "Three."}
	for name, tt := range map[string]struct {
		said          []string
		whole         bool
		breaks, lines []int
	}{
		"paragraphs":                  {paragraphs, true, []int{0, 2, 5}, []int{0, 2, 3, 5}},
		"a message that is not whole": {paragraphs, false, []int{2, 5}, []int{0, 2, 3, 5}},
		"a heading, after any line":   {[]string{"One.", "## Two", "Text.", "", "# Three"}, false, []int{1, 4}, []int{0, 1, 2, 4}},
		"a list is one part": {
			[]string{"These:", "", "- one", "- two", "", "- three", "  more of three", "", "  and more", "", "After."},
			true, []int{0, 2, 10}, []int{0, 2, 3, 5, 10},
		},
		"a list right under a line": {[]string{"These:", "1. one", "2) two", "", "After."}, true, []int{0, 4}, []int{0, 1, 2, 4}},
		"a loose list of numbers":   {[]string{"Do:", "", "1. one", "", "2) two", "", "After."}, true, []int{0, 2, 6}, []int{0, 2, 4, 6}},
		"two lists":                 {[]string{"- one", "", "Then:", "", "* two", "", "+ three"}, true, []int{0, 2, 4}, []int{0, 2, 4, 6}},
		"a fenced block is one part": {
			[]string{"Run:", "", "```sh", "make", "", "make test", "```", "", "Then say so."},
			true, []int{0, 2, 8}, []int{0, 2, 8},
		},
		"a fenced block under an item": {
			[]string{"- one", "", "  ```", "  x", "", "  y", "  ```", "", "- two", "", "Done."},
			true, []int{0, 10}, []int{0, 8, 10},
		},
		"a table":           {[]string{"So:", "", "| a | b |", "| 1 | 2 |"}, true, []int{0, 2}, []int{0, 2, 3}},
		"strong text":       {[]string{"One.", "", "**Two** is not an item.", "", "---"}, true, []int{0, 2, 4}, []int{0, 2, 4}},
		"an indented start": {[]string{"  one", "", "  two"}, true, []int{0}, nil},
		"nothing":           {nil, true, nil, nil},
	} {
		if breaks, lines := starts(tt.said, tt.whole); !slices.Equal(breaks, tt.breaks) || !slices.Equal(lines, tt.lines) {
			t.Errorf("%s: parts start at %v and lines at %v, want %v and %v", name, breaks, lines, tt.breaks, tt.lines)
		}
	}
}

// The end of a message starts where a part of it does, and takes fewer rows than it may
// rather than start within one.
func TestSaidEnd(t *testing.T) {
	said := []string{
		"## The shed",
		"",
		"The kit has two paints, and both of them are on the shelf by the door of the shed.",
		"",
		"- green, two coats",
		"- red, one coat",
		"",
		"- blue, three coats",
		"",
		"```",
		"paint --color green",
		"",
		"paint --coats 2",
		"```",
		"",
		"Which one?",
	}
	m := model{}
	text := func(rows [][]span) []string {
		var text []string
		for _, row := range rows {
			line := ""
			for _, s := range row {
				line += s.text
			}
			text = append(text, strings.TrimRight(line, " "))
		}
		return text
	}
	all := text(m.saidLines(said, 40))
	if len(all) != 16 {
		t.Fatalf("the message takes %d rows: %q", len(all), all)
	}
	// What is laid out from the start of a part is the end of the message as it is laid out.
	breaks, _ := starts(said, true)
	if !slices.Equal(breaks, []int{0, 2, 4, 9, 15}) {
		t.Fatalf("its parts start at %v", breaks)
	}
	for _, at := range breaks {
		if end := text(m.saidLines(said[at:], 40)); !slices.Equal(end, all[len(all)-len(end):]) {
			t.Errorf("from line %d the message is laid out as %q, which is not the end of %q", at, end, all)
		}
	}
	for name, tt := range map[string]struct {
		earlier, height int
		first           string
		rows, before    int
	}{
		"all of it fits":                       {0, 16, "The shed", 16, 0},
		"a row short":                          {0, 15, "The kit has two paints, and both of them", 14, 2},
		"the paragraph and the count just fit": {0, 15, "The kit has two paints, and both of them", 14, 2},
		"not the paragraph":                    {0, 14, "- green, two coats", 10, 6},
		"the list just fits":                   {0, 11, "- green, two coats", 10, 6},
		"not the middle of the list":           {0, 10, codeIndent + "paint --color green", 5, 11},
		"the block just fits":                  {0, 6, codeIndent + "paint --color green", 5, 11},
		"not the middle of the block":          {0, 5, "Which one?", 1, 15},
		"its last line":                        {0, 2, "Which one?", 1, 15},
		"room for the count alone":             {0, 1, "", 0, 16},
		"a message that is not read whole":     {5, 17, "The shed", 16, 5},
		"which just does not fit":              {5, 16, "The kit has two paints, and both of them", 14, 7},
	} {
		rows, before := m.saidEnd(said, tt.earlier, 40, tt.height)
		got := text(rows)
		if len(got) != tt.rows || before != tt.before || len(got) > 0 && got[0] != tt.first {
			t.Errorf("%s: in %d rows the end is %q after %d earlier lines, want %d rows from %q after %d", name, tt.height, got, before, tt.rows, tt.first, tt.before)
		}
	}

	// A last part longer than the room starts at a line of its own, which in a list is an item.
	list := []string{"Do these:", "", "- one", "  and a half", "- two", "- three", "- four", "- five"}
	if rows, before := m.saidEnd(list, 0, 40, 4); !slices.Equal(text(rows), []string{"- three", "- four", "- five"}) || before != 5 {
		t.Errorf("the end of a long list is %q after %d earlier lines", text(rows), before)
	}
	if rows, before := m.saidEnd(list, 0, 40, 6); !slices.Equal(text(rows), []string{"- two", "- three", "- four", "- five"}) || before != 4 {
		t.Errorf("the end of a list does not start under an item: %q after %d earlier lines", text(rows), before)
	}
	// A line longer than the room has its last rows.
	long := []string{strings.TrimSpace(strings.Repeat("word ", 60))}
	if rows, before := m.saidEnd(long, 0, 40, 4); len(rows) != 3 || before != len(m.saidLines(long, 40))-3 || before < 4 {
		t.Errorf("the end of a long line is %q after %d earlier lines", text(rows), before)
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
	if drawn := m.render(); !strings.Contains(drawn, "\x1b[3;2m(The door sticks.)\x1b[m") || strings.Contains(ansi.Strip(drawn), "*(The") ||
		!strings.Contains(ansi.Strip(drawn), "Paint it green?") {
		t.Errorf("the detail draws the message as:\n%q", strings.Join(detailText(m), "\n"))
	}
	did.Said, did.Text = []string{"Paint it _green_?"}, "Paint it green?"
	look.did["s1"] = did
	if detail := strings.Join(detailText(update(m, look)), "\n"); strings.Contains(detail, saidHeading) {
		t.Errorf("a message that is the question alone is said twice:\n%s", detail)
	}
}

// The latest message is quoted, so that nothing in it is taken for the detail's own: each
// row is after a mark, in an ink a step dimmer than the terminal's text, which the detail's
// own words are in. What sets its words apart stays.
func TestSaidIsQuoted(t *testing.T) {
	row := []span{{"plain ", normal}, {"strong", bold}, {" slanted", normal.Italic(true)}}
	// While the terminal has not told both of its colors, the row is faint.
	for name, unknown := range map[string]model{"no color": {}, "no background": {foreground: color.White}, "no text color": {background: color.Black}} {
		if got, want := marked(unknown.quoted(row)), "~"+quoteMark+"~~plain ~*~strong~*/~ slanted~/"; got != want {
			t.Errorf("with %s the row reads %q, want %q", name, got, want)
		}
	}
	on := model{background: color.Black, foreground: color.White}
	band := on.mix(on.ink(gray), codeShare)
	ink := on.mix(color.RGBA{0xff, 0xff, 0xff, 0xff}, quoteShare)
	got := on.quoted(append(row, span{"code", normal.Background(band)}))
	if marked(got) != "~"+quoteMark+"~plain *strong*/ slanted/[code]" || got[4].style.GetBackground() != band {
		t.Errorf("on known colors the row reads %q, with code on %v", marked(got), got[4].style.GetBackground())
	}
	for _, s := range got[1:] {
		if s.style.GetForeground() != ink {
			t.Errorf("%q is in %v, want %v", s.text, s.style.GetForeground(), ink)
		}
	}
	// The ink is between the terminal's two colors, and nearer to that of its text.
	if r, _, _, _ := ink.RGBA(); r>>8 <= 0x80 || r>>8 >= 0xf0 {
		t.Errorf("the ink of a quoted row is %v on black, for white text", ink)
	}
	if empty := on.quoted(nil); len(empty) != 1 || empty[0].text != quoteMark {
		t.Errorf("an empty row is quoted as %v", empty)
	}

	// The board asks the terminal for the color of its text, and draws the message in the ink.
	m, _ := listBoard(t)
	m = tall(m)
	asks := false
	for _, cmd := range m.Init()().(tea.BatchMsg) {
		asks = asks || fmt.Sprintf("%T", cmd()) == fmt.Sprintf("%T", tea.RequestForegroundColor())
	}
	if !asks {
		t.Error("the board does not ask the terminal for the color of its text")
	}
	const inked = "38;2;183;183;183m"
	for name, tt := range map[string]struct {
		m    model
		want []string
	}{
		"unknown colors": {m, []string{"\x1b[2m" + quoteMark + "\x1b[m\x1b[1;2mThe shed\x1b[m", "\x1b[2mThe kit has two paints:\x1b[m"}},
		"known colors": {
			update(update(m, tea.BackgroundColorMsg{Color: color.Black}), tea.ForegroundColorMsg{Color: color.White}),
			[]string{"\x1b[2m" + quoteMark + "\x1b[m\x1b[1;" + inked + "The shed\x1b[m", "\x1b[" + inked + "The kit has two paints:\x1b[m"},
		},
	} {
		drawn := tt.m.render()
		for _, want := range append(tt.want, "\x1b[1mGoal  \x1b[mWe're building the shed from the kit. ") {
			if !strings.Contains(drawn, want) {
				t.Errorf("on %s the board lacks %q:\n%q", name, want, drawn)
			}
		}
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
		before  int
		want    []string
	}{
		"all of it fits":             {lines("a", "b", "c"), 0, 3, 0, []string{"a", "b", "c"}},
		"one line too many":          {lines("a", "b", "c", "d"), 0, 3, 2, []string{"c", "d"}},
		"far too many":               {lines("a", "b", "c", "d", "e", "f"), 0, 3, 4, []string{"e", "f"}},
		"an empty line at the cut":   {lines("a", "b", "", "d", "e"), 0, 4, 3, []string{"d", "e"}},
		"lines that are not read":    {lines("a", "b", "c"), 7, 3, 8, []string{"b", "c"}},
		"one line that is not read":  {lines("a", "b"), 1, 3, 1, []string{"a", "b"}},
		"room for the count alone":   {lines("a", "b"), 0, 1, 2, nil},
		"nothing but the lines read": {nil, 0, 3, 0, nil},
	} {
		var got []string
		rows, before := lastLines(tt.lines, tt.earlier, tt.height)
		for _, line := range rows {
			got = append(got, marked(line))
		}
		if !slices.Equal(got, tt.want) || before != tt.before {
			t.Errorf("%s: got %q after %d earlier lines, want %q after %d", name, got, before, tt.want, tt.before)
		}
	}
	for n, want := range map[int]string{1: "~... 1 earlier line~", 2: "~... 2 earlier lines~", 228: "~... 228 earlier lines~"} {
		if got := marked(counted(n)); got != want {
			t.Errorf("the count of %d earlier lines reads %q, want %q", n, got, want)
		}
	}
}

// What a recap tells of a session is under three labels of one style, each with its text
// wrapped beside it and none cut off.
func TestDetailLabels(t *testing.T) {
	plan := "Quit the editor, then run the plan that is saved under the notes of the first issue."
	// read writes the sections out, each as its rows, with a line of dashes between two.
	read := func(blocks [][][]span) []string {
		var lines []string
		for i, block := range blocks {
			if i > 0 {
				lines = append(lines, "--")
			}
			for _, line := range block {
				lines = append(lines, marked(line))
			}
		}
		return lines
	}
	got := read(labelled([]section{
		{goalLabel, told("", "Craft the first issue.", normal, 0)}, {stepLabel, told("", plan, normal, 0)},
		{doingLabel, nil}, {waitLabel, told("", "Your answers.", normal, 0)},
	}, 40))
	want := []string{
		"*Goal        *Craft the first issue.",
		"--",
		"*Next        *Quit the editor, then run",
		"*            *the plan that is saved under",
		"*            *the notes of the first",
		"*            *issue.",
		"--",
		"*Waiting on  *Your answers.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The column is as wide as the labels that have a text.
	short := read(labelled([]section{{goalLabel, told("", "Craft it.", normal, 0)}, {stepLabel, told("", "", normal, 0)}, {waitLabel, nil}}, 40))
	if !slices.Equal(short, []string{"*Goal  *Craft it."}) {
		t.Errorf("with a goal alone: %q", short)
	}
	if none := labelled([]section{{goalLabel, told("", "", normal, 0)}, {stepLabel, nil}}, 40); none != nil {
		t.Errorf("with no text: %v", none)
	}
	// A text goes after its note, which is dim, and is cut off after the most rows it may take.
	noted := read(labelled([]section{{clearedLabel, told(clearedMark, plan, bold, 2)}}, 40))
	if want := []string{"*Asked  *~(cleared) ~*Quit the editor, then*", "*       **run the plan that is saved und...*"}; !slices.Equal(noted, want) {
		t.Errorf("a text with a note, cut off: got %q, want %q", noted, want)
	}
	for name, tt := range map[string]struct {
		rows  [][]span
		most  int
		width int
		want  []string
	}{
		"fewer rows than the most": {[][]span{{{"one", normal}}, {{"two", normal}}}, 3, 10, []string{"one", "two"}},
		"as many as the most":      {[][]span{{{"one", normal}}, {{"two", normal}}}, 2, 10, []string{"one", "two"}},
		"one too many":             {[][]span{{{"one", normal}}, {{"two", bold}}, {{"three", normal}}}, 2, 10, []string{"one", "*two...*"}},
		"a last row that is full":  {[][]span{{{"one two", normal}, {" three", dim}}, {{"four", normal}}}, 1, 13, []string{"one two~ th...~"}},
		"dots at the edge":         {[][]span{{{"one two", normal}, {" three", dim}}, {{"four", normal}}}, 1, 10, []string{"one two..."}},
		"no room for a letter":     {[][]span{{{"one", normal}}, {{"two", normal}}}, 1, 3, []string{"..."}},
		"whole when most is 0":     {[][]span{{{"one", normal}}, {{"two", normal}}}, 0, 10, []string{"one", "two"}},
	} {
		var got []string
		for _, row := range capped(tt.rows, tt.most, tt.width) {
			if got = append(got, marked(row)); spanWidth(row) > tt.width {
				t.Errorf("%s: %q is wider than %d", name, marked(row), tt.width)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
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
		"",
		" Goal        Craft the first issue; a plan for the notes is",
		"             also ready.",
		"",
		" Next        Quit the editor, then run the plan.",
		"",
		" Waiting on  Your answers, asked in chat: the claim of the",
		"             issue in one sentence, and what the mayor said",
		"             about the bridge that summer.",
		"",
		" Asks        Paint it green?",
		"",
		saidHeading,
	); lacks != "" || strings.Contains(text, "...") || strings.Contains(text, "Awaiting") || strings.Contains(text, nextLabel) {
		t.Errorf("the detail lacks %q in its place, or cuts a line off:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// One empty row parts two labels, and none comes twice.
	for i := 1; i < len(detail)-1 && !strings.HasPrefix(detail[i], " "+saidHeading); i++ {
		if detail[i] == "" && detail[i-1] == "" {
			t.Errorf("two empty rows at %d of the detail:\n%s", i, strings.Join(detail, "\n"))
		}
	}
	// A card has the recap's next step as the recap tells it, with what it waits on.
	look.did["s4"] = claude.Activity{About: did.About, Next: "Run the plan. Awaiting your answer."}
	if cards := ansi.Strip(press(update(m, look), viewKey).render()); !strings.Contains(cards, nextLabel+"Run the plan. Awaiting your") {
		t.Errorf("the card of a session with a recap:\n%s", cards)
	}
}

// A step that the session may have taken since its recap is in the detail all the same,
// after a note in dim that says so, and so is what it waited on then.
func TestDetailNextMayBeDone(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	did := look.did["s1"]
	did.About, did.Next = "Crafting the first issue.", ""
	did.StaleNext = "Quit the editor, then run the plan. Awaiting your answers, asked in chat."
	look.did["s1"] = did
	stale := update(m, look)
	detail := detailText(stale)
	if lacks := inOrder(detail,
		" Goal        Crafting the first issue.",
		"",
		" Next        (may be done) Quit the editor, then run the",
		"             plan.",
		"",
		" Waiting on  (may be over) Your answers, asked in chat.",
		"",
		" Asks        Paint it green?",
	); lacks != "" {
		t.Errorf("the detail lacks %q in its place:\n%s", lacks, strings.Join(detail, "\n"))
	}
	for _, want := range []string{"\x1b[2m" + staleStep + " \x1b[mQuit the editor, then run the", "\x1b[2m" + staleWait + " \x1b[mYour answers, asked in chat."} {
		if drawn := stale.render(); !strings.Contains(drawn, want) {
			t.Errorf("the detail lacks %q:\n%q", want, drawn)
		}
	}
	// A step that is next for all the board knows has no note.
	did.Next, did.StaleNext = did.StaleNext, ""
	look.did["s1"] = did
	if text := strings.Join(detailText(update(m, look)), "\n"); strings.Contains(text, staleStep) || strings.Contains(text, staleWait) ||
		!strings.Contains(text, " Next        Quit the editor, then run the plan.") {
		t.Errorf("the detail of a session whose recap is its latest:\n%s", text)
	}
	// A recap that names no step has neither label.
	did.Next = ""
	look.did["s1"] = did
	if text := strings.Join(detailText(update(m, look)), "\n"); strings.Contains(text, " "+stepLabel+" ") || strings.Contains(text, waitLabel) {
		t.Errorf("the detail of a session whose recap names no step:\n%s", text)
	}

	// A card and a search have the step only while it is next: one that may be done is not
	// on the card, where what the session said since stands, and no query finds it.
	look.did["s4"] = claude.Activity{Text: "The plan has run.", About: did.About, StaleNext: "Run the plan."}
	cards := press(update(m, look), viewKey)
	if text := ansi.Strip(cards.render()); strings.Contains(text, "Run the plan.") || !strings.Contains(text, "The plan has run.") {
		t.Errorf("the card of a session that went on after its recap:\n%s", text)
	}
	for _, p := range cards.all {
		if strings.Contains(cards.says(p), "Run the plan.") {
			t.Errorf("%s says %q of its session", p.Name, cards.says(p))
		}
	}
}

// Doing is the step that a session is at: the latest thing it did, which its own words are
// not. It wraps under itself, is cut off after maxDoingRows rows, and is there only while
// the session itself works.
func TestDetailDoing(t *testing.T) {
	m, _ := listBoard(t)
	doing := func(pane rex.Pane, steps ...claude.Step) []string {
		look := listLook()
		did := look.did["s2"]
		did.Steps = steps
		look.panes["s2"], look.did["s2"] = pane, did
		on := update(m, look)
		for range on.rows {
			if chosenTab(on) != "A2" {
				on = press(on, "j")
			}
		}
		return under(detailText(on), doingLabel)
	}
	working := listLook().panes["s2"]
	read, weigh := claude.Step{Text: "Read recipe.md"}, claude.Step{Command: true, Note: "Weigh the flour", Text: "scale --grams 500"}
	if got := doing(working, read, weigh, claude.Step{Said: true, Text: "Kneading now."}); !slices.Equal(got, []string{"Weigh the flour"}) {
		t.Errorf("of two steps and what it said after them, the detail has %q", got)
	}
	fold := "Fold the dough over itself and turn the bowl."
	twice := fold + " " + fold
	if got := doing(working, read, claude.Step{Text: twice}); len(got) < 2 || strings.Join(got, " ") != twice {
		t.Errorf("a step of more than a row is %q", got)
	}
	long := doing(working, claude.Step{Text: strings.Repeat(fold+" ", 12)})
	if len(long) != maxDoingRows || !strings.HasPrefix(long[0], "Fold the dough") || !strings.HasSuffix(long[maxDoingRows-1], "...") {
		t.Errorf("a step of too many rows is %q", long)
	}
	for name, pane := range map[string]rex.Pane{
		"an idle session":            {Label: working.Label, State: "idle"},
		"a session that needs you":   {Label: working.Label, State: "blocked", Kind: "question", Message: "Knead it more?"},
		"a session whose tasks work": {Label: working.Label, State: "working", Kind: background, Tasks: atWork("proof the dough")},
	} {
		if got := doing(pane, read, weigh); got != nil {
			t.Errorf("%s has %q under %s", name, got, doingLabel)
		}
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
	if want := " " + saidHeading + " " + strings.Repeat(floor, width-len(saidHeading)-len("  1 day ago")) + " 1 day ago"; !slices.Contains(detail, want) {
		t.Errorf("the detail lacks the line %q:\n%s", want, strings.Join(detail, "\n"))
	}
	// How long the session has waited is on its first line, and what it asks has no age of its own.
	if text := strings.Join(detail, "\n"); !strings.HasSuffix(detail[0], "! needs you for 3 hours") || strings.Count(text, "3 hours") != 1 {
		t.Errorf("how long the session has waited:\n%s", text)
	}
	// A heading and a label are in bold, which its text is not.
	if drawn := m.render(); !strings.Contains(drawn, "\x1b[1m"+saidHeading+"\x1b[m") || !strings.Contains(drawn, "\x1b[1mAsks  \x1b[m") ||
		!strings.Contains(drawn, "\x1b[1mGoal  \x1b[m") {
		t.Errorf("the heading and the labels are not in bold:\n%q", drawn)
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
