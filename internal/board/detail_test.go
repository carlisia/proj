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

// The detail tells of the selected session what a row has no room for.
func TestDetailOfTheSelectedSession(t *testing.T) {
	m := detailBoard(t)
	detail := detailLines(m, detailWide, detailTall)
	if len(detail) != detailTall {
		t.Fatalf("the detail has %d lines in a height of %d", len(detail), detailTall)
	}
	if first := detail[0]; !strings.HasPrefix(first, " P-001 Garden shed  ") || !strings.HasSuffix(first, "! asks") {
		t.Errorf("the detail starts with %q", first)
	}
	if last := detail[len(detail)-1]; last != " "+answerButton+"  enter   "+freshKey+" reset   "+clearKey+" clear" {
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
	// The message ends with it, and the detail has it once.
	if n := strings.Count(text, "Paint it green?"); n != 1 {
		t.Errorf("the detail has what it asks %d times:\n%s", n, text)
	}

	// Each has the name and the state of its session on the first line, and then these.
	for tab, want := range map[string][]string{
		"C1":  {" fence quote  ", "x failed", "tab C1", " Failed  API Error: 529", failedButton + "  enter"},
		"D1":  {" recipe book  ", "$ commit ready", " Commit  feat: Add the index", commitButton + "  enter"},
		"A10": {" P-004 Kiln  ", "+ unread", "tab A10", saidHeading, "The kiln is booked for Friday.", " enter open   " + freshKey + " reset"},
		"A2":  {" P-002 Bread  ", "* working", " Doing  Read recipe.md", saidHeading, "Kneading now.", " enter open   " + freshKey + " reset"},
		"AA1": {
			" seed list  ", "* working", "tab AA1   seeds/ @ main", " Workers  2 running, 1 waits, 1 rests",
			"          count the seeds  waits: approve Bash: ls", "          watch the tray", "          npm run dev",
			"          sort the packets  rests", " enter open",
		},
		"A1": {" tax forms  ", "o idle", "We filed the forms.", " enter open"},
		"E1": {" old notes  ", "? no report", "tab E1", " enter open"},
	} {
		detail := detailLines(detailOn(t, m, tab), detailWide, detailTall)
		if !strings.HasPrefix(detail[0], want[0]) || !strings.HasSuffix(detail[0], want[1]) {
			t.Errorf("the detail of %s starts with %q", tab, detail[0])
		}
		if lacks := inOrder(detail[1:], want[2:]...); lacks != "" {
			t.Errorf("the detail of %s lacks %q in its place:\n%s", tab, lacks, strings.Join(detail, "\n"))
		}
		// Only a session of a project has the key that starts a fresh one.
		if last := detail[len(detail)-1]; strings.Contains(last, freshKey+" reset") != strings.HasPrefix(want[0], " P-") {
			t.Errorf("the keys of %s are %q", tab, last)
		}
		if has := strings.Contains(strings.Join(detail, "\n"), "Asks"); has {
			t.Errorf("the detail of %s has a question:\n%s", tab, strings.Join(detail, "\n"))
		}
	}

	// A cleared session keeps what it asked, and has the key that takes the clearing back.
	cleared := detailLines(press(m, clearKey), detailWide, detailTall)
	if lacks := inOrder(cleared, "+ unread", " "+clearedLabel+"  "+clearedMark+" Paint it green?", " enter open   "+freshKey+" reset   "+clearKey+" needs you again"); lacks != "" {
		t.Errorf("the detail of a cleared session lacks %q in its place:\n%s", lacks, strings.Join(cleared, "\n"))
	}

	// How long the session has been in its state is in words.
	look := detailLook()
	waiting := look.sessions["s1"]
	waiting.Since = time.Now().Add(-9*time.Minute - 5*time.Second)
	look.sessions["s1"] = waiting
	if first := detailLines(update(m, look), detailWide, detailTall)[0]; !strings.HasSuffix(first, "! asks for 9 minutes") {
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
	m := detailBoard(t)
	cleared := press(m, clearKey)
	for tab, tt := range map[string]struct {
		board      model
		hue        hue
		mark, asks string
	}{
		"B1":          {m, yellow, "! asks", "Paint it green?"},
		"C1":          {m, red, "x failed", "API Error: 529"},
		"D1":          {m, purple, "$ commit ready", "feat: Add the index"},
		"B1, cleared": {cleared, green, "+ unread", "Paint it green?"},
	} {
		at, _, _ := strings.Cut(tab, ",")
		on := detailOn(t, tt.board, at)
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
			detail := detailDrawn(on, detailWide, detailTall)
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

// The detail says once what a message ends with: under what the session asks, as the message
// has it, and the message then ends before it. A message that goes on after what it asks
// is whole, and so is one whose end takes more rows than what a session asks has.
func TestDetailSaysTheEndOfAMessageOnce(t *testing.T) {
	m := detailBoard(t)
	// show returns what the detail has under what the session asks, and under its last
	// message, for a session that asks a text and said these lines.
	show := func(m model, asked string, said ...string) (asks, message []string) {
		t.Helper()
		look := detailLook()
		session, did := look.sessions["s1"], look.did["s1"]
		session.Message, did.Text, did.Said = asked, asked, said
		look.sessions["s1"], look.did["s1"] = session, did
		detail := detailLines(update(m, look), detailWide, detailHigh)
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
func TestDetailNamesTheWorkersOfASession(t *testing.T) {
	m := detailBoard(t)
	look := detailLook()
	show := func(workers ...rex.Worker) []string {
		t.Helper()
		session := look.sessions["s5"]
		session.Workers = workers
		look.sessions["s5"] = session
		return detailLines(detailOn(t, update(m, look), "A1"), detailWide, detailHigh)
	}
	resting := rex.Worker{Name: "scan", State: "idle", Note: "between two batches"}
	detail := show(resting, rex.Worker{Name: "sort the receipts", State: "blocked", Note: "approve Bash: mv"},
		rex.Worker{Name: "bind", State: "working", Note: "page 3 of 9"}, rex.Worker{Name: "file them", State: "blocked"})
	// The count is in words beside the label, after the dot of a session that rests while a
	// worker of it works, and the names are under it, where its text starts.
	if got, want := under(detail, workersLabel), []string{
		pulse[0] + " 1 running, 2 wait, 1 rests", "sort the receipts  waits: approve Bash: mv", "file them  waits", "bind: page 3 of 9", "scan  rests: between two batches",
	}; !slices.Equal(got, want) || inOrder(detail, "o idle", " "+workersLabel+"  "+pulse[0]+" 1 running", " enter open") != "" {
		t.Errorf("under %s the detail has %q, want %q:\n%s", workersLabel, got, want, strings.Join(detail, "\n"))
	}
	for want, workers := range map[string][]rex.Worker{
		"1 waits":                        {{Name: "a", State: "blocked"}},
		"1 rests":                        {resting},
		"2 rest":                         {resting, {Name: "b", State: "idle"}},
		"1 waits, 2 rest":                {resting, {Name: "a", State: "blocked"}, {Name: "b", State: "idle"}},
		pulse[0] + " 1 running":          atWork("a"),
		pulse[0] + " 2 running":          atWork("a", "b"),
		pulse[0] + " 1 running, 1 waits": {{Name: "a", State: "working"}, {Name: "b", State: "blocked"}},
		pulse[0] + " 3 running, 2 wait":  append(atWork("a", "b", "c"), rex.Worker{Name: "d", State: "blocked"}, rex.Worker{Name: "e", State: "blocked"}),
		pulse[0] + " 1 running, 1 rests": {resting, {Name: "a", State: "working"}},
	} {
		if got := under(show(workers...), workersLabel); len(got) != len(workers)+1 || got[0] != want {
			t.Errorf("the count of %d workers reads %q, want %q", len(workers), got, want)
		}
	}
	if detail := strings.Join(show(), "\n"); strings.Contains(detail, workersLabel) || strings.Contains(detail, workerMark) {
		t.Errorf("a session that started nothing has a line for it:\n%s", detail)
	}
	// A name and a note too long for a row go on under the name, on a row more at most.
	long := under(show(rex.Worker{Name: "paint the shed", State: "blocked", Note: "approve Bash: " + strings.Repeat("paint --coat ", 12)}, resting), workersLabel)
	if len(long) != 2+maxWorkerRows || !strings.HasPrefix(long[1], "paint the shed  waits: approve Bash: paint") ||
		!strings.HasPrefix(long[2], "paint --coat") || !strings.HasSuffix(long[2], "...") || long[3] != "scan  rests: between two batches" {
		t.Errorf("a worker with a long note has %q", long)
	}
	// Past the lines there are for them, the last one counts the rest.
	var many []rex.Worker
	for i := range detailHigh {
		many = append(many, rex.Worker{Name: "worker " + string(rune('a'+i)), State: "working"})
	}
	if detail := show(many...); detail[len(detail)-2] != "          8 more" {
		t.Errorf("above the keys the detail of many workers has %q", detail[len(detail)-2])
	}
	if got := under(show(many...)[:detailHigh-1], workersLabel); len(got) != 17 || got[1] != "worker a" || got[15] != "worker o" || got[16] != "8 more" {
		t.Errorf("under %s the detail of many workers has %q", workersLabel, got)
	}
}

// A session at work tells how long ago the session began, and not how long ago it last
// reported that it works, which it does at every step. One whose transcript tells no start
// counts from its report, as a session in any other state does.
func TestDetailTimesAWorkingSessionFromItsStart(t *testing.T) {
	m := detailBoard(t)
	first := func(session, tab string, open rex.OpenSession, began time.Duration) string {
		t.Helper()
		look := detailLook()
		did := look.did[session]
		if did.Began = (time.Time{}); began > 0 {
			did.Began = time.Now().Add(-began - 5*time.Second)
		}
		look.sessions[session], look.did[session] = open, did
		return detailLines(detailOn(t, update(m, look), tab), detailWide, detailHigh)[0]
	}
	reported := time.Now().Add(-6*time.Minute - 5*time.Second)
	working := rex.OpenSession{Label: "A2 - P-002 Bread", State: "working", Since: reported}
	resting := rex.OpenSession{Label: "A2 - P-002 Bread", State: "working", Kind: onlyWorkers, Since: reported, Workers: atWork("proof")}
	for name, tt := range map[string]struct {
		open  rex.OpenSession
		began time.Duration
		want  string
	}{
		"at work":                         {working, 10 * time.Hour, "* working for 10 hours"},
		"at work, with no start":          {working, 0, "* working for 6 minutes"},
		"at work through what it started": {resting, 3 * 24 * time.Hour, "* working for 3 days"},
		"at work without its own report":  {rex.OpenSession{Label: "A2 - P-002 Bread", State: "working"}, 2 * time.Minute, "* working for 2 minutes"},
		"with neither time":               {rex.OpenSession{Label: "A2 - P-002 Bread", State: "working"}, 0, "* working"},
	} {
		if got := first("s2", "A2", tt.open, tt.began); !strings.HasSuffix(got, "  "+tt.want) {
			t.Errorf("a session %s: the detail starts with %q, want %q at its end", name, got, tt.want)
		}
	}
	// A session in another state has been in it since its report, whenever it began.
	for name, tt := range map[string]struct {
		session, tab string
		open         rex.OpenSession
		want         string
	}{
		"that waits":   {"s1", "B1", rex.OpenSession{Label: "B1 - P-001 Garden shed", State: "blocked", Kind: "question", Message: "Paint it green?", Since: reported}, "! asks for 6 minutes"},
		"that rests":   {"s5", "A1", rex.OpenSession{Label: "A1 - tax forms", State: "idle", Since: reported}, "o idle for 6 minutes"},
		"that is done": {"s4", "A10", rex.OpenSession{Label: "A10 - P-004 Kiln", State: "done", Since: reported}, "+ unread for 6 minutes"},
	} {
		if got := first(tt.session, tt.tab, tt.open, 10*time.Hour); !strings.HasSuffix(got, "  "+tt.want) {
			t.Errorf("a session %s: the detail starts with %q, want %q at its end", name, got, tt.want)
		}
	}
}

// Before its name, a worker of the detail has how long ago it began: in a column as wide as
// the longest of the times, and in dim unless the worker works. A worker whose record tells
// no time leaves its place empty, and a list in which none tells has no column.
func TestDetailTimesTheWorkersOfASession(t *testing.T) {
	m := detailBoard(t)
	look := detailLook()
	show := func(workers ...rex.Worker) (model, []string) {
		t.Helper()
		session := look.sessions["s5"]
		session.Workers = workers
		look.sessions["s5"] = session
		on := detailOn(t, update(m, look), "A1")
		return on, under(detailLines(on, detailWide, detailHigh)[:detailHigh-1], workersLabel)
	}
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	on, got := show(
		rex.Worker{Name: "scan", State: "idle", Note: "between two batches", Since: ago(40 * time.Second)},
		rex.Worker{Name: "sort the receipts", State: "blocked", Note: "approve Bash: mv", Since: ago(9 * time.Minute)},
		rex.Worker{Name: "bind", State: "working", Note: "page 3 of 9", Since: ago(3 * time.Hour)},
		rex.Worker{Name: "file them", State: "blocked"},
		rex.Worker{Name: "press", State: "working", Since: ago(50 * time.Hour)},
	)
	if want := []string{
		pulse[0] + " 2 running, 2 wait, 1 rests",
		" 9m  sort the receipts  waits: approve Bash: mv",
		"     file them  waits",
		" 3h  bind: page 3 of 9",
		" 2d  press",
		"40s  scan  rests: between two batches",
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has\n%s\nwant\n%s", workersLabel, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if drawn := detailDrawn(on, detailWide, detailHigh); !strings.Contains(drawn, dim.Render(" 9m  ")) || !strings.Contains(drawn, dim.Render("     ")+"file them") {
		t.Errorf("the time of a worker is not in dim, or the place of one is not empty:\n%q", drawn)
	}

	// The rows of a long note go on under the name, and are cut within the width that the
	// column leaves.
	note := "approve Bash: " + strings.Repeat("paint --coat ", 12)
	_, long := show(rex.Worker{Name: "paint the shed", State: "blocked", Note: note, Since: ago(12 * time.Minute)}, rex.Worker{Name: "scan", State: "idle"})
	_, bare := show(rex.Worker{Name: "paint the shed", State: "blocked", Note: note}, rex.Worker{Name: "scan", State: "idle"})
	if len(long) != 2+maxWorkerRows || !strings.HasPrefix(long[1], "12m  paint the shed  waits: approve Bash: paint") ||
		!strings.HasPrefix(long[2], "     ") || strings.TrimLeft(long[2], " ") != long[2][5:] || !strings.HasSuffix(long[2], "...") || long[3] != "     scan  rests" {
		t.Errorf("a worker with a time and a long note has %q", long)
	}
	// Without a time the same rows start at the names, and are as wide at most.
	if len(bare) != len(long) || !strings.HasPrefix(bare[1], "paint the shed  waits") || bare[3] != "scan  rests" || len(long[1]) > max(len(bare[1]), len(bare[2])) {
		t.Errorf("without a time the worker has %q, and with one %q", bare, long)
	}
	// The column is as wide as the longest time, wherever in the list that one is.
	if _, got := show(rex.Worker{Name: "glue", State: "working", Since: ago(12 * time.Minute)}, rex.Worker{Name: "trim", State: "working", Since: ago(5 * time.Minute)}); !slices.Equal(got[1:], []string{"12m  glue", " 5m  trim"}) {
		t.Errorf("two workers with times of two widths have %q", got)
	}
	// The line that counts the workers past those that are named is under the names.
	var many []rex.Worker
	for i := range detailHigh {
		many = append(many, rex.Worker{Name: "worker " + string(rune('a'+i)), State: "working", Since: ago(time.Duration(i+1) * time.Second)})
	}
	if _, got := show(many...); len(got) != 17 || got[1] != " 1s  worker a" || got[15] != "15s  worker o" || got[16] != "     8 more" {
		t.Errorf("under %s the detail of many workers has %q", workersLabel, got)
	}
}

// The time of a worker that waits or rests counts from when it came to that state, and from
// when it began where no record tells. That of a worker at work counts from when it began.
func TestDetailTimesAWorkerInItsState(t *testing.T) {
	m := detailBoard(t)
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	began, came := ago(9*time.Hour), ago(5*time.Minute)
	for name, tt := range map[string]struct {
		worker rex.Worker
		want   string
	}{
		"at work":                 {rex.Worker{State: "working", Since: began, Changed: came}, "9h  w"},
		"rests":                   {rex.Worker{State: "idle", Since: began, Changed: came}, "5m  w  rests"},
		"waits":                   {rex.Worker{State: "blocked", Since: began, Changed: came}, "5m  w  waits"},
		"rests, no change known":  {rex.Worker{State: "idle", Since: began}, "9h  w  rests"},
		"waits, no change known":  {rex.Worker{State: "blocked", Since: began}, "9h  w  waits"},
		"rests, no start known":   {rex.Worker{State: "idle", Changed: came}, "5m  w  rests"},
		"at work, no start known": {rex.Worker{State: "working", Changed: came}, "w"},
	} {
		tt.worker.Name = "w"
		look := detailLook()
		session := look.sessions["s5"]
		session.Workers = []rex.Worker{tt.worker}
		look.sessions["s5"] = session
		if got := under(detailLines(detailOn(t, update(m, look), "A1"), detailWide, detailHigh), workersLabel); len(got) != 2 || got[1] != tt.want {
			t.Errorf("a worker that %s has %q, want %q", name, got, tt.want)
		}
	}
}

// The time and the name of a worker at work are in a green between the board's own and the
// ground. Its model and its note are as those of any worker, and a worker that waits or
// rests has none of the green.
func TestDetailHasTheWorkersAtWorkInGreen(t *testing.T) {
	m := detailBoard(t)
	look := detailLook()
	session := look.sessions["s5"]
	began := time.Now().Add(-9*time.Hour - time.Minute)
	session.Workers = []rex.Worker{
		{Name: "bind", State: "working", Note: "page 3 of 9", Model: "Opus 5.6", Since: began},
		{Name: "scan", State: "idle", Note: "between two batches", Model: "Opus 5.6", Since: began},
		{Name: "sort", State: "blocked", Note: "approve Bash: mv", Model: "Opus 5.6", Since: began},
	}
	look.sessions["s5"] = session
	on := detailOn(t, update(m, look), "A1")
	for _, ground := range []color.Color{nil, color.Black, color.White} {
		if ground != nil {
			on = update(on, tea.BackgroundColorMsg{Color: ground})
		}
		atWork := normal.Foreground(on.ink(green))
		if ground != nil {
			atWork = normal.Foreground(on.mix(on.ink(green), askShare))
		}
		drawn := detailDrawn(on, detailWide, detailHigh)
		model, yellow := on.modelInk().Render("opus 5.6")+normal.Render("  "), on.ink(yellow)
		for _, want := range []string{
			atWork.Render("9h  ") + model + atWork.Render("bind") + dim.Render(": page 3 of 9"),
			dim.Render("9h  ") + model + dim.Render("scan") + dim.Render(" "+restsNote) + dim.Render(": between two batches"),
			dim.Render("9h  ") + model + normal.Render("sort") + bold.Foreground(yellow).Render(" "+waitsNote) + normal.Foreground(yellow).Render(": approve Bash: mv"),
		} {
			if !strings.Contains(drawn, want) {
				t.Errorf("on %v the detail lacks %q:\n%q", ground, want, drawn)
			}
		}
	}
}

// The detail has as many lines as the height that it is given, and none wider than the width
// that it is given. A detail that is too low for all of it keeps the question and the keys.
func TestDetailTakesTheRoomThereIs(t *testing.T) {
	m := detailBoard(t)
	for _, width := range []int{49, 61, 81, 203} {
		drawn := m.renderDetail(width, detailHigh)
		if len(drawn) != detailHigh {
			t.Errorf("in %d columns the detail has %d lines, in a height of %d", width, len(drawn), detailHigh)
		}
		for _, line := range drawn {
			if got := ansi.StringWidth(line); got > width {
				t.Errorf("in %d columns a line of the detail is %d wide: %q", width, got, ansi.Strip(line))
			}
		}
	}

	keys := " " + answerButton + "  enter   " + freshKey + " reset   " + clearKey + " clear"
	for height, want := range map[int]struct {
		said, asks bool
	}{23: {true, true}, 13: {true, true}, 9: {false, true}, 7: {false, true}, 5: {false, true}, 4: {false, true}, 3: {false, true}, 2: {false, false}} {
		detail := detailLines(m, detailWide, height)
		text := strings.Join(detail, "\n")
		if len(detail) != height || detail[len(detail)-1] != keys {
			t.Errorf("in %d rows the detail has %d lines, and ends with %q", height, len(detail), detail[len(detail)-1])
		}
		// What it asks is under its heading, or neither is there.
		if strings.Contains(text, saidHeading) != want.said || strings.Contains(text, " Asks") != want.asks || strings.Contains(text, "Paint it green?") != want.asks {
			t.Errorf("in %d rows the detail reads:\n%s", height, text)
		}
	}

	// A message longer than its room shows its end, under a count.
	look := detailLook()
	long := look.did["s1"]
	long.Said = nil
	for i := range 40 {
		long.Said = append(long.Said, fmt.Sprintf("Line %d of it.", i+1))
	}
	look.did["s1"] = long
	detail := detailLines(update(m, look), detailWide, detailHigh)
	if lacks := inOrder(detail, "Asks", saidHeading, "... 28 earlier lines", "Line 29 of it.", "Line 40 of it."); lacks != "" || strings.Contains(strings.Join(detail, "\n"), "Line 28 of it.") {
		t.Errorf("the detail of a long message lacks %q in its place, or has a line too many:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// The count has the lines that the message is not read back to.
	long.Earlier = 200
	look.did["s1"] = long
	if detail := detailLines(update(m, look), detailWide, detailHigh); inOrder(detail, saidHeading, "... 228 earlier lines", "Line 29 of it.") != "" {
		t.Errorf("the detail of a message that is not read whole:\n%s", strings.Join(detail, "\n"))
	}
}

// spareLook is a look in which the session in tab B1 runs as many workers as named, each at
// work, and its latest message has a number of lines, of which some more come earlier.
func spareLook(workers, lines, earlier int) sessionsMsg {
	look := detailLook()
	session, did := look.sessions["s1"], look.did["s1"]
	did.Said, did.Earlier = nil, earlier
	for i := range lines {
		did.Said = append(did.Said, fmt.Sprintf("Line %d of it.", i+1))
	}
	for i := range workers {
		session.Workers = append(session.Workers, rex.Worker{Name: fmt.Sprintf("crewmate: lane %d", i+1), State: "working"})
	}
	look.sessions["s1"], look.did["s1"] = session, did
	return look
}

// The rows that the detail has to spare go to its workers until each is named, and then to its
// latest message until that is whole: the message waits for the last name at every height.
// Neither is cut short for more than the row over the keys, which are on the last row whatever
// the two take.
func TestDetailSpareRows(t *testing.T) {
	m := detailBoard(t)
	for _, workers := range []int{0, 1, 3, 7, 12} {
		for _, lines := range []int{0, 1, 3, 40} {
			for _, earlier := range []int{0, 200} {
				if lines == 0 && earlier > 0 {
					continue
				}
				on := update(m, spareLook(workers, lines, earlier))
				wasNamed, wasSaid := 0, 0
				for height := 9; height <= 70; height++ {
					detail := detailLines(on, detailWide, height)
					at := fmt.Sprintf("%d workers and %d lines after %d, in %d rows", workers, lines, earlier, height)
					fail := func(what string) {
						t.Helper()
						t.Errorf("%s: %s:\n%s", at, what, strings.Join(detail, "\n"))
					}
					if len(detail) != height || !strings.Contains(detail[height-1], answerButton) {
						fail("the keys are not on the last row")
					}
					// What of the workers is there: the count, and each by name or as one of the rest.
					named, more := 0, 0
					rows := under(detail, workersLabel)
					if workers > 0 && (len(rows) == 0 || rows[0] != fmt.Sprintf("%s %d running", pulse[0], workers)) {
						fail("the count of the workers is not there")
					}
					for _, row := range rows {
						if strings.HasPrefix(row, "crewmate: lane ") {
							named++
						}
						_, _ = fmt.Sscanf(row, "%d more", &more)
					}
					if len(rows) > 1 && named+more != workers {
						fail(fmt.Sprintf("%d workers are named and %d counted", named, more))
					}
					// What of the message is there.
					quoted := quotedText(t, detail)
					said := 0
					for _, row := range quoted {
						if strings.HasPrefix(row, "Line ") {
							said++
						}
					}
					if len(quoted) > 0 && said < lines+earlier && quoted[0] != fmt.Sprintf(" ... %d earlier lines", lines+earlier-said) && lines+earlier-said > 1 {
						fail("the message does not say how many lines come earlier")
					}
					// A taller detail has no less of either.
					if named < wasNamed {
						fail(fmt.Sprintf("%d workers are named, and %d were in a row less", named, wasNamed))
					}
					if said < wasSaid {
						fail(fmt.Sprintf("%d lines of the message are there, and %d were in a row less", said, wasSaid))
					}
					wasNamed, wasSaid = named, said
					if named < workers && len(quoted) > 0 {
						fail("the message is there before each worker is named")
					}
					// No row is empty while a worker is left out, and the one for the keys while a line is.
					if named < workers && detail[height-2] == "" || len(quoted) > 0 && said < lines && detail[height-3] == "" {
						fail("a row is empty, and something is left out")
					}
				}
				if wasNamed != workers || wasSaid != lines {
					t.Errorf("in 70 rows %d of %d workers are named, and %d of %d lines are there", wasNamed, workers, wasSaid, lines)
				}
			}
		}
	}

	// Seven workers show with room for them, over the least of a long message.
	seven := update(m, spareLook(7, 40, 0))
	detail := detailLines(seven, detailWide, 22)
	if got := under(detail, workersLabel); len(got) != 8 || got[7] != "crewmate: lane 7" {
		t.Errorf("under %s the detail has %q", workersLabel, got)
	}
	if got := quotedText(t, detail); !slices.Equal(got, []string{" ... 38 earlier lines", "Line 39 of it.", "Line 40 of it."}) {
		t.Errorf("under seven workers the message is %q", got)
	}
	// In fewer rows the workers keep their names, and the message has what it needs or is gone.
	for height, want := range map[int]struct{ named, quoted int }{
		14: {4, 0}, 15: {5, 0}, 16: {7, 0}, 17: {7, 0}, 18: {7, 0}, 19: {7, 0}, 20: {7, 0}, 21: {7, 0}, 22: {7, 3}, 23: {7, 4},
	} {
		detail := detailLines(seven, detailWide, height)
		named, quoted := strings.Count(strings.Join(detail, "\n"), "crewmate: lane "), len(quotedText(t, detail))
		if named != want.named || quoted != want.quoted {
			t.Errorf("in %d rows %d workers are named over %d rows of the message, want %d over %d:\n%s",
				height, named, quoted, want.named, want.quoted, strings.Join(detail, "\n"))
		}
	}
	// A worker keeps its name over the message where its note has to give up its second row.
	noted7 := spareLook(7, 40, 0)
	for i := range noted7.sessions["s1"].Workers {
		noted7.sessions["s1"].Workers[i].Note = strings.Repeat("mixing the paint ", 5)
	}
	if detail := detailLines(update(m, noted7), detailWide, 22); strings.Count(strings.Join(detail, "\n"), "crewmate: lane ") != 7 || len(quotedText(t, detail)) != 3 {
		t.Errorf("seven workers with notes over a message:\n%s", strings.Join(detail, "\n"))
	}
	// Rows past the workers are the message's, down to the empty one.
	if got := quotedText(t, detailLines(seven, detailWide, 31)); len(got) != 12 || got[0] != " ... 29 earlier lines" || got[11] != "Line 40 of it." {
		t.Errorf("with nine rows more the message is %q", got)
	}

	// Each worker has a row before one has a second for its note.
	look := spareLook(4, 0, 0)
	session := look.sessions["s1"]
	for i := range session.Workers {
		session.Workers[i].Note = strings.Repeat("mixing the paint ", 5)
	}
	look.sessions["s1"] = session
	noted := update(m, look)
	for height, want := range map[int]int{12: 4, 13: 5, 14: 5, 15: 6, 17: 8, 18: 9, 19: 9} {
		got := under(detailLines(noted, detailWide, height), workersLabel)
		names := 0
		for _, row := range got {
			if strings.HasPrefix(row, "crewmate: lane ") {
				names++
			}
		}
		if len(got) != want || height > 12 && names != 4 || height == 12 && got[3] != "2 more" {
			t.Errorf("in %d rows the workers with notes have %q, want %d rows", height, got, want)
		}
	}

	// Texts too long for the detail are cut for the count of the workers, not the count for them.
	look = spareLook(3, 40, 0)
	did := look.did["s1"]
	did.Goal = strings.Repeat("We're building the shed from the kit. ", 20)
	look.did["s1"] = did
	if detail := detailLines(update(m, look), detailWide, 14); inOrder(detail, " Goal", " "+workersLabel+"  "+pulse[0]+" 3 running", " Asks", answerButton) != "" {
		t.Errorf("under a long goal the detail has:\n%s", strings.Join(detail, "\n"))
	}
}

// A worker has the model that it runs on between its time and its name: as the session's own
// model is drawn, in a column that the names line up after. A worker whose record names none
// leaves its place empty, and a list in which none does has no column.
func TestDetailNamesTheModelsOfTheWorkers(t *testing.T) {
	m := detailBoard(t)
	show := func(m model, workers ...rex.Worker) (model, []string) {
		t.Helper()
		look := detailLook()
		session, did := look.sessions["s5"], look.did["s5"]
		session.Workers, did.Model = workers, "Fable 5.2"
		look.sessions["s5"], look.did["s5"] = session, did
		on := detailOn(t, update(m, look), "A1")
		return on, under(detailLines(on, detailWide, detailHigh), workersLabel)
	}
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	reader := rex.Worker{Name: "reader fixes", State: "working", Model: "Opus 5.6", Since: ago(15 * time.Minute)}
	waits := rex.Worker{Name: "sort", State: "blocked", Note: "approve Bash: " + strings.Repeat("mv ", 12) + "now", Model: "Sonnet 5.6", Since: ago(6 * time.Minute)}
	bare := rex.Worker{Name: "npm run dev", State: "working", Since: ago(3 * time.Hour)}
	on, got := show(m, reader, waits, bare)
	if want := []string{
		pulse[0] + " 2 running, 1 waits",
		" 6m  sonnet 5.6  sort  waits: approve Bash: mv mv",
		"                 mv mv mv mv mv mv mv mv mv mv now",
		"15m  opus 5.6    reader fixes",
		" 3h              npm run dev",
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has\n%s\nwant\n%s", workersLabel, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The ink is that of the session's own model, on a known background too.
	for name, on := range map[string]model{"unknown": on, "black": update(on, tea.BackgroundColorMsg{Color: color.Black})} {
		drawn := detailDrawn(on, detailWide, detailHigh)
		for _, model := range []string{"fable 5.2", "opus 5.6", "sonnet 5.6"} {
			if !strings.Contains(drawn, on.modelInk().Render(model)) {
				t.Errorf("on a background that is %s the detail lacks %q in the ink of a model:\n%q", name, model, drawn)
			}
		}
	}
	// Without a model a list is as it is without the column.
	if _, got := show(m, bare); !slices.Equal(got[1:], []string{"3h  npm run dev"}) {
		t.Errorf("a worker without a model has %q", got)
	}
	// A worker that tells no time has its model first, and one of any length leaves room for names.
	long := rex.Worker{Name: "scan", State: "working", Model: strings.Repeat("a long name ", 9)}
	if _, got := show(m, long); len(got) != 2 || got[1] != "a long name a lon...  scan" {
		t.Errorf("a worker with a long model has %q", got)
	}
}

// A shell command has "shell" where the model of another worker stands, in the same ink, and
// the names line up whatever the kinds are. A worker of no known model has nothing there.
func TestDetailTellsTheShellsOfASession(t *testing.T) {
	m := detailBoard(t)
	show := func(workers ...rex.Worker) (model, []string) {
		t.Helper()
		look := detailLook()
		session := look.sessions["s5"]
		session.Workers = workers
		look.sessions["s5"] = session
		on := detailOn(t, update(m, look), "A1")
		return on, under(detailLines(on, detailWide, detailHigh), workersLabel)
	}
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	builder := rex.Worker{Name: "brew the tea", State: "working", Model: "Opus 5.6", Since: ago(12 * time.Minute)}
	shell := rex.Worker{Name: "watch the kettle", State: "working", Shell: true, Since: ago(4 * time.Minute)}
	waits := rex.Worker{Name: "pour", State: "blocked", Note: "approve " + strings.Repeat("cup ", 7) + "now", Shell: true, Since: ago(time.Minute)}
	bare := rex.Worker{Name: "count the cups", State: "working", Since: ago(2 * time.Hour)}
	on, got := show(builder, shell, bare, waits)
	if want := []string{
		pulse[0] + " 3 running, 1 waits",
		" 1m  shell     pour  waits: approve cup cup cup",
		"               cup cup cup cup now",
		"12m  opus 5.6  brew the tea",
		" 4m  shell     watch the kettle",
		" 2h            count the cups",
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has\n%s\nwant\n%s", workersLabel, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if drawn := detailDrawn(on, detailWide, detailHigh); !strings.Contains(drawn, on.modelInk().Render(shellNote)) {
		t.Errorf("the detail lacks %q in the ink of a model:\n%q", shellNote, drawn)
	}
	// Shells alone have the column, and a worker of no known model alone has none.
	if _, got := show(shell); !slices.Equal(got[1:], []string{"4m  shell  watch the kettle"}) {
		t.Errorf("a shell alone has %q", got)
	}
	if _, got := show(bare); !slices.Equal(got[1:], []string{"2h  count the cups"}) {
		t.Errorf("a worker of no known model alone has %q", got)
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
		"an empty line at the cut":   {lines("a", "b", "", "d", "e"), 0, 4, 2, []string{"", "d", "e"}},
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
		{goalLabel, told("", "Craft the first issue.", normal, 0)}, {nextLabel, told("", plan, normal, 0)},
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
	short := read(labelled([]section{{goalLabel, told("", "Craft it.", normal, 0)}, {nextLabel, told("", "", normal, 0)}, {waitLabel, nil}}, 40))
	if !slices.Equal(short, []string{"*Goal  *Craft it."}) {
		t.Errorf("with a goal alone: %q", short)
	}
	if none := labelled([]section{{goalLabel, told("", "", normal, 0)}, {nextLabel, nil}}, 40); none != nil {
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
	for said, want := range map[string]string{
		"Goal: craft the first issue.":      "Craft the first issue.",
		"goal:  Craft it.":                  "Craft it.",
		"We're building the shed.":          "We're building the shed.",
		"Goals: two of them.":               "Goals: two of them.",
		"Goal:":                             "Goal:",
		"":                                  "",
		"Goal: \u00e9crire le num\u00e9ro.": "\u00c9crire le num\u00e9ro.",
	} {
		if got := goal(said); got != want {
			t.Errorf("the goal of %q is %q, want %q", said, got, want)
		}
	}

	// In the detail: what the recap waits on is apart from its next step, and whole.
	m := detailBoard(t)
	look := detailLook()
	did := look.did["s1"]
	did.Goal = "Goal: craft the first issue; a plan for the notes is also ready."
	did.Next = "Quit the editor, then run the plan. Awaiting your answers, asked in chat: the claim of the issue in one sentence, " +
		"and what the mayor said about the bridge that summer."
	look.did["s1"] = did
	detail := detailLines(update(m, look), detailWide, detailHigh)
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
	); lacks != "" || strings.Contains(text, "...") || strings.Contains(text, "Awaiting") || strings.Contains(text, nextLead) {
		t.Errorf("the detail lacks %q in its place, or cuts a line off:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// One empty row parts two labels, and none comes twice.
	for i := 1; i < len(detail)-1 && !strings.HasPrefix(detail[i], " "+saidHeading); i++ {
		if detail[i] == "" && detail[i-1] == "" {
			t.Errorf("two empty rows at %d of the detail:\n%s", i, strings.Join(detail, "\n"))
		}
	}
}

// A step that the session may have taken since its recap is in the detail all the same,
// after a note in dim that says so, and so is what it waited on then.
func TestDetailNextMayBeDone(t *testing.T) {
	m := detailBoard(t)
	look := detailLook()
	did := look.did["s1"]
	did.Goal, did.Next = "Crafting the first issue.", ""
	did.StaleNext = "Quit the editor, then run the plan. Awaiting your answers, asked in chat."
	look.did["s1"] = did
	stale := update(m, look)
	detail := detailLines(stale, detailWide, detailHigh)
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
	for _, want := range []string{"\x1b[2m" + staleNext + " \x1b[mQuit the editor, then run the", "\x1b[2m" + staleWait + " \x1b[mYour answers, asked in chat."} {
		if drawn := detailDrawn(stale, detailWide, detailHigh); !strings.Contains(drawn, want) {
			t.Errorf("the detail lacks %q:\n%q", want, drawn)
		}
	}
	// A step that is next for all the board knows has no note.
	did.Next, did.StaleNext = did.StaleNext, ""
	look.did["s1"] = did
	if text := strings.Join(detailLines(update(m, look), detailWide, detailHigh), "\n"); strings.Contains(text, staleNext) || strings.Contains(text, staleWait) ||
		!strings.Contains(text, " Next        Quit the editor, then run the plan.") {
		t.Errorf("the detail of a session whose recap is its latest:\n%s", text)
	}
	// A recap that names no step has neither label.
	did.Next = ""
	look.did["s1"] = did
	if text := strings.Join(detailLines(update(m, look), detailWide, detailHigh), "\n"); strings.Contains(text, " "+nextLabel+" ") || strings.Contains(text, waitLabel) {
		t.Errorf("the detail of a session whose recap names no step:\n%s", text)
	}
}

// Doing is the latest step of a session: the last thing it did, which its own words are
// not. It wraps under itself, is cut off after maxDoingRows rows, and is dim outside of a
// turn of the session's own.
func TestDetailDoing(t *testing.T) {
	m := detailBoard(t)
	show := func(session rex.OpenSession, steps ...claude.Step) model {
		t.Helper()
		look := detailLook()
		did := look.did["s2"]
		did.Steps = steps
		look.sessions["s2"], look.did["s2"] = session, did
		return detailOn(t, update(m, look), "A2")
	}
	doing := func(session rex.OpenSession, steps ...claude.Step) []string {
		t.Helper()
		return under(detailLines(show(session, steps...), detailWide, detailHigh), doingLabel)
	}
	// inks reports whether the detail has a text as it is, and whether it has it in dim.
	inks := func(session rex.OpenSession, text string, steps ...claude.Step) (plain, faint bool) {
		t.Helper()
		drawn := detailDrawn(show(session, steps...), detailWide, detailHigh)
		return strings.Contains(drawn, "\x1b[m"+text), strings.Contains(drawn, dim.Render(text))
	}
	working := detailLook().sessions["s2"]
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
	said := claude.Step{Said: true, Text: "Kneading now."}
	if plain, faint := inks(working, "Weigh the flour", read, weigh, said); !plain || faint {
		t.Errorf("in a turn the step is plain: %v, dim: %v", plain, faint)
	}
	for name, session := range map[string]rex.OpenSession{
		"an idle session":              {Label: working.Label, State: "idle"},
		"an unread session":            {Label: working.Label, State: "done"},
		"a session that needs you":     {Label: working.Label, State: "blocked", Kind: "question", Message: "Knead it more?"},
		"a session whose workers work": {Label: working.Label, State: "working", Kind: onlyWorkers, Workers: atWork("proof the dough")},
	} {
		if got := doing(session, read, weigh, said); !slices.Equal(got, []string{"Weigh the flour"}) {
			t.Errorf("%s has %q under %s", name, got, doingLabel)
		}
		if plain, faint := inks(session, "Weigh the flour", read, weigh, said); plain || !faint {
			t.Errorf("%s has its step plain: %v, dim: %v", name, plain, faint)
		}
		if got := doing(session, claude.Step{Text: strings.Repeat(fold+" ", 12)}); len(got) != maxDoingRows || !strings.HasSuffix(got[maxDoingRows-1], "...") {
			t.Errorf("%s has a step of too many rows as %q", name, got)
		}
		// Without a step there is no label either.
		for _, steps := range [][]claude.Step{nil, {said}} {
			if detail := detailLines(show(session, steps...), detailWide, detailHigh); inOrder(detail, doingLabel) == "" {
				t.Errorf("%s with no step to tell has the label %s:\n%s", name, doingLabel, strings.Join(detail, "\n"))
			}
		}
	}
}

// An empty row keeps the keys apart from what is above them: a message that goes on past the
// rows there are, one that just fits, or what the session asks. Only two things take that row:
// a worker that has no other for its name, and the session's own name.
func TestDetailKeysAreApart(t *testing.T) {
	m := detailBoard(t)
	for _, workers := range []int{0, 1, 3, 7, 12} {
		for _, lines := range []int{0, 1, 2, 3, 40} {
			on := update(m, spareLook(workers, lines, 0))
			for height := 2; height <= 70; height++ {
				detail := detailLines(on, detailWide, height)
				at := fmt.Sprintf("%d workers and %d lines, in %d rows", workers, lines, height)
				if len(detail) != height || !strings.Contains(detail[height-1], answerButton) || !strings.HasPrefix(detail[0], " P-001 Garden shed") {
					t.Errorf("%s: the name or the keys are not in their place:\n%s", at, strings.Join(detail, "\n"))
				}
				// Over the workers and under them are the name, the tab, the goal and what it asks,
				// each with its empty row but the first, and the count of the workers and the keys.
				allNamed := 3 + 2 + 1 + workers + 1 + 1 + 1
				isFull := height <= 3 || workers > 0 && height <= allNamed
				if detail[height-2] != "" && !isFull {
					t.Errorf("%s: the keys are right under %q:\n%s", at, detail[height-2], strings.Join(detail, "\n"))
				}
				// The row does not come from the one that parts what it asks from the texts over it.
				if asks := slices.Index(detail, " Asks  Paint it green?"); workers == 0 && height > 5 && (asks < 1 || detail[asks-1] != "") {
					t.Errorf("%s: what it asks is at %d and not apart:\n%s", at, asks, strings.Join(detail, "\n"))
				}
				if named := strings.Count(strings.Join(detail, "\n"), "crewmate: lane "); height >= allNamed && named != workers {
					t.Errorf("%s: %d workers are named:\n%s", at, named, strings.Join(detail, "\n"))
				}
			}
		}
	}

	// A session that asks nothing has its message, its workers or its goal over the keys.
	look := detailLook()
	kiln := look.did["s4"]
	kiln.Said = nil
	for i := range 40 {
		kiln.Said = append(kiln.Said, fmt.Sprintf("- Line %d of it.", i+1))
	}
	look.did["s4"] = kiln
	on := update(m, look)
	for tab, from := range map[string]int{"A10": 3, "A1": 3, "E1": 3, "AA1": 10} {
		for height := from; height <= 60; height++ {
			if detail := detailLines(detailOn(t, on, tab), detailWide, height); detail[height-2] != "" || !strings.HasPrefix(detail[height-1], " enter open") {
				t.Errorf("in %d rows the detail of %s ends with %q", height, tab, detail[height-2:])
			}
		}
	}
	// The message gives up one row for it, and no more: its last line is over the empty one.
	if detail := detailLines(detailOn(t, on, "A10"), detailWide, detailHigh); !strings.HasSuffix(detail[detailHigh-3], "- Line 40 of it.") {
		t.Errorf("the message ends over %q:\n%s", detail[detailHigh-3:], strings.Join(detail, "\n"))
	}
}

// A past step takes its rows before the workers and the message share the rest: at every
// height the keys are on the last row, and no message is there before each worker is named.
func TestDetailSpareRowsUnderAPastStep(t *testing.T) {
	m := detailBoard(t)
	look := spareLook(7, 40, 0)
	did := look.did["s1"]
	did.Steps = []claude.Step{{Text: strings.Repeat("Fold the dough over itself. ", 20)}}
	look.did["s1"] = did
	on := update(m, look)
	named, said := 0, 0
	for height := 9; height <= 70; height++ {
		detail := detailLines(on, detailWide, height)
		wasNamed, wasSaid := named, said
		named, said = strings.Count(strings.Join(detail, "\n"), "crewmate: lane "), len(quotedText(t, detail))
		if len(detail) != height || !strings.Contains(detail[height-1], answerButton) || len(under(detail, doingLabel)) > maxDoingRows ||
			named < wasNamed || said < wasSaid && said != 40 || named < 7 && said > 0 {
			t.Errorf("in %d rows %d workers are named over %d rows of the message:\n%s", height, named, said, strings.Join(detail, "\n"))
		}
	}
	if named != 7 || said != 40 {
		t.Errorf("in 70 rows %d of 7 workers are named, and %d of 40 lines are there", named, said)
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

	m := detailBoard(t)
	look := detailLook()
	session, did := look.sessions["s1"], look.did["s1"]
	session.Since, did.SaidAt = time.Now().Add(-3*time.Hour-time.Minute), time.Now().Add(-26*time.Hour)
	look.sessions["s1"], look.did["s1"] = session, did
	m = update(m, look)
	detail := detailLines(m, detailWide, detailHigh)
	width := min(detailWide-2, maxDetailText)
	if want := " " + saidHeading + " " + strings.Repeat(floor, width-len(saidHeading)-len("  1 day ago")) + " 1 day ago"; !slices.Contains(detail, want) {
		t.Errorf("the detail lacks the line %q:\n%s", want, strings.Join(detail, "\n"))
	}
	// How long the session has waited is on its first line, and what it asks has no age of its own.
	if text := strings.Join(detail, "\n"); !strings.HasSuffix(detail[0], "! asks for 3 hours") || strings.Count(text, "3 hours") != 1 {
		t.Errorf("how long the session has waited:\n%s", text)
	}
	// A heading and a label are in bold, which its text is not.
	if drawn := detailDrawn(m, detailWide, detailHigh); !strings.Contains(drawn, "\x1b[1m"+saidHeading+"\x1b[m") || !strings.Contains(drawn, "\x1b[1mAsks  \x1b[m") ||
		!strings.Contains(drawn, "\x1b[1mGoal  \x1b[m") {
		t.Errorf("the heading and the labels are not in bold:\n%q", drawn)
	}
}
