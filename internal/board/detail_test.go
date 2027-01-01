package board

import (
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// The detail shows for the selected session what a row has no room for.
func TestDetailOfTheSelectedSession(t *testing.T) {
	m := idleRevealed(detailBoard(t))
	detail := detailLines(m, detailWide, detailTall)
	if len(detail) != detailTall {
		t.Fatalf("the detail has %d lines in a height of %d", len(detail), detailTall)
	}
	// From the top: the name, the state, where it is, what the user can do, and what it asks. What
	// there is to read comes after that.
	if want := []string{
		"  Garden shed - P-001  B1", "  ! asks", "", buttonsText, "", "  Paint it green?", "",
		"  Goal      We're building the shed from the kit.", "", "  " + saidHeading, "", "  The shed", "", "  The kit has two paints:", "",
		"  | paint | coats |", "  | green | 2 |", "", "  " + codeIndent + "paint --color green --coats 2 --surface the-whole-shed...", "",
	}; !slices.Equal(detail[:len(want)], want) {
		t.Errorf("the detail reads:\n%s\nwant:\n%s", strings.Join(detail, "\n"), strings.Join(want, "\n"))
	}
	// The message ends with what it asks, and the detail has that once.
	text := strings.Join(detail, "\n")
	if n := strings.Count(text, "Paint it green?"); n != 1 {
		t.Errorf("the detail has what it asks %d times:\n%s", n, text)
	}

	// Each has the name, the state and the place of its session first, and then these.
	for tab, want := range map[string][]string{
		"C1":  {"fence quote - no project  C1", "x failed", "", " enter" + openButton, "", "API Error: 529"},
		"D1":  {"recipe book - no project  D1", "$ commit ready", "", " enter" + commitButton + "   c Clear", "", "feat: Add the index"},
		"A10": {"Kiln - P-004  A10", "+ unread", "", " enter" + openButton + "   p Project   c Mark read   R Fresh", "", saidHeading, "", "The kiln is booked for Friday."},
		"A2":  {"Bread - P-002  A2", "* working", "", " enter" + openButton + "   p Project   R Fresh", "", "Doing     Read recipe.md", "", saidHeading, "", "Kneading now."},
		"AA1": {
			"seed list - no project  AA1", "* working", "", " enter" + openButton, "", "Workers   2 running, 1 waits, 1 idle   r Hide",
			"          !  count the seeds: approve Bash: ls", "          *  watch the tray", "          *  npm run dev", "          o  sort the packets",
		},
		"A1": {"tax forms - no project  A1", "o idle", "", " enter" + openButton + "   c Mark unread", "", "Goal      We filed the forms."},
		"E1": {"old notes - no project  E1", "? no report", "", " enter" + openButton},
	} {
		detail := detailLines(detailOn(t, m, tab), detailWide, detailTall)
		for i, line := range want {
			if want := strings.TrimRight("  "+line, " "); detail[i] != want {
				t.Errorf("line %d of the detail of %s is %q, want %q", i, tab, detail[i], want)
			}
		}
		if rest := strings.TrimSpace(strings.Join(detail[len(want):], "")); rest != "" {
			t.Errorf("the detail of %s goes on with %q", tab, rest)
		}
	}

	// A cleared session keeps what it asked, and has the key that takes the clearing back.
	cleared := detailLines(press(m, clearKey), detailWide, detailTall)
	if want := []string{
		"  o idle", "", "  " + " enter" + openButton + "   p Project   c Needs you again   R Fresh", "", "  " + clearedLabel + "     " + clearedMark + " Paint it green?", "",
	}; !slices.Equal(cleared[1:1+len(want)], want) {
		t.Errorf("the detail of a cleared session reads:\n%s", strings.Join(cleared, "\n"))
	}

	// How long the session has been in its state is in words.
	look := detailLook()
	waiting := look.sessions["s1"]
	waiting.Since = time.Now().Add(-9*time.Minute - 5*time.Second)
	look.sessions["s1"] = waiting
	if first := detailLines(update(m, look), detailWide, detailTall)[1]; first != "  ! asks  for 9 minutes" {
		t.Errorf("the state of the session reads %q", first)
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

// The state of a session is in its color, and so is the mark of a worker. What it asks is as the
// terminal's own text: a color shows a state and nothing else. The name alone is in bold, and the labels are muted.
func TestDetailHasOneColor(t *testing.T) {
	m := detailBoard(t)
	look := detailLook()
	for session, did := range look.did {
		did.Model, did.Dir, did.Branch, did.SaidAt = "Opus 5.6", "/code/"+session, "main", time.Now().Add(-time.Hour)
		look.did[session] = did
	}
	failed := look.sessions["s7"]
	failed.Workers = []sessions.Worker{
		{Name: "bind", State: "working", Note: "page 3", Model: "Opus 5.6", Since: time.Now().Add(-time.Hour)},
		{Name: "make watch", State: "working", Shell: true},
	}
	look.sessions["s7"] = failed
	m = update(m, look)
	for tab, tt := range map[string]struct {
		hue  hue
		mark string
	}{
		"B1": {yellow, "! asks"}, "C1": {coral, "x failed"}, "D1": {yellow, "$ commit ready"}, "A10": {green, "+ unread"}, "A2": {cyan, "* working"}, "A1": {slate, "o idle"},
	} {
		for _, ground := range []color.Color{nil, color.Black, color.White} {
			on := detailOn(t, m, tab)
			if ground != nil {
				on = update(on, tea.BackgroundColorMsg{Color: ground})
			}
			state, muted := inkOf(on.strong(tt.hue)), screenCells(on.muted().Render("a"))[0][0].ink
			model := screenCells(on.modelStyle().Render("a"))[0][0].ink
			detail := on.drawDetail(detailWide, detailTall)
			drawn, buttons := detail.lines, detail.buttons
			for y, cells := range screenCells(strings.Join(drawn, "\n")) {
				text := strings.TrimSpace(ansi.Strip(drawn[y]))
				after := detailEdge + strings.Index(text, " - ") // the name, which alone is in bold
				for x, c := range cells {
					if c.text == " " || y == buttons {
						continue
					}
					if strings.HasPrefix(c.attributes, "1 ") != (y == 0 && x < after) && !strings.HasPrefix(text, "The shed") {
						t.Fatalf("%s on %v: %+v at %d of %q is bold, or the name is not", tab, ground, c, x, text)
					}
					if y == 1 && x < detailEdge+len(tt.mark) {
						if !strings.HasPrefix(text, tt.mark) || c.ink != state {
							t.Fatalf("%s on %v: %+v in %q, want %q in %s", tab, ground, c, text, tt.mark, state)
						}
						continue
					}
					if x == detailEdge+labelColumn && strings.HasPrefix(text, "*  ") && c.ink == inkOf(on.strong(cyan)) {
						continue
					}
					if at := strings.LastIndex(text, "opus 5.6"); at >= 0 && x >= detailEdge+at {
						if c.ink != model {
							t.Fatalf("%s on %v: %+v in %q, want the model in %s", tab, ground, c, text, model)
						}
						continue
					}
					if c.ink != "" && c.ink != muted {
						t.Fatalf("%s on %v: %+v at %d of %q has a color of its own", tab, ground, c, x, text)
					}
				}
			}
			cells := screenCells(strings.Join(drawn, "\n"))
			if at := slices.IndexFunc(drawn, func(line string) bool { return strings.HasPrefix(ansi.Strip(line), "  "+goalLabel) }); at >= 0 && cells[at][detailEdge].ink != muted {
				t.Errorf("%s on %v: a label is %+v, want it muted", tab, ground, cells[at][detailEdge])
			}
		}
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
		on := update(m, look)
		detail := detailLines(on, detailWide, detailTall)
		buttons := on.drawDetail(detailWide, detailTall).buttons
		// What it asks is between two empty rows, under the buttons.
		under := detail[buttons+2:]
		end := slices.Index(under, "")
		if detail[buttons+1] != "" || end < 1 {
			t.Fatalf("what is asked is not apart:\n%s", strings.Join(detail, "\n"))
		}
		for _, row := range under[:end] {
			asks = append(asks, strings.TrimPrefix(row, "  "))
		}
		message, _ = saidText(t, detail)
		return asks, message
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
			[]string{"approve Bash:", codeIndent + "ls"}, []string{"I need to look.", "", "Paint the door green?"},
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
	asks, message = show(on, "Paint the door green?", "The shed is up.", "", "Paint the `door` **green**?")
	if !slices.Equal(asks, []string{"Paint the door green?"}) || !slices.Equal(message, []string{"The shed is up."}) {
		t.Errorf("on a known background: it asks %q under a message of %q", asks, message)
	}
	// Nothing of it is bold or slanted, however strongly the session asks.
	look := detailLook()
	session, did := look.sessions["s1"], look.did["s1"]
	session.Message, did.Text, did.Said = "Paint the door green?", "Paint the door green?", []string{"Paint the **door** _green_?"}
	look.sessions["s1"], look.did["s1"] = session, did
	drawn := update(on, look).drawDetail(detailWide, detailTall)
	lines, buttons := drawn.lines, drawn.buttons
	if asked := ansi.Strip(lines[buttons+2]); !strings.Contains(asked, "Paint the door green?") {
		t.Fatalf("under the buttons is %q", asked)
	}
	for _, c := range slices.Concat(screenCells(strings.Join(slices.Concat(lines[1:buttons], lines[buttons+1:buttons+3]), "\n"))...) {
		if c.attributes != "" {
			t.Errorf("%q of what is asked has the attributes %q", c.text, c.attributes)
		}
	}
}

// The detail names what a session started, also for a session that is quiet itself: first
// what waits and for what, then what works, and last what is idle, which no count of a row has.
func TestDetailNamesTheWorkersOfASession(t *testing.T) {
	m := idleRevealed(detailBoard(t))
	look := detailLook()
	show := func(workers ...sessions.Worker) []string {
		t.Helper()
		session := look.sessions["s5"]
		session.Workers = workers
		look.sessions["s5"] = session
		return detailLines(detailOn(t, update(m, look), "A1"), detailWide, detailHigh)
	}
	resting := sessions.Worker{Name: "scan", State: "idle", Note: "between two batches"}
	detail := show(resting, sessions.Worker{Name: "sort the receipts", State: "blocked", Note: "approve Bash: mv"},
		sessions.Worker{Name: "bind", State: "working", Note: "page 3 of 9"}, sessions.Worker{Name: "file them", State: "blocked"})
	// The count is in words beside the label, and the names are under it, where its text starts.
	if got, want := under(detail, workersLabel), []string{
		"1 running, 2 wait, 1 idle   r Hide", "!  sort the receipts: approve Bash: mv", "!  file them", "*  bind: page 3 of 9", "o  scan: between two batches",
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has %q, want %q:\n%s", workersLabel, got, want, strings.Join(detail, "\n"))
	}
	for want, workers := range map[string][]sessions.Worker{
		"1 waits":            {{Name: "a", State: "blocked"}},
		"1 idle":             {resting},
		"2 idle":             {resting, {Name: "b", State: "idle"}},
		"1 waits, 2 idle":    {resting, {Name: "a", State: "blocked"}, {Name: "b", State: "idle"}},
		"1 running":          atWork("a"),
		"2 running":          atWork("a", "b"),
		"1 running, 1 waits": {{Name: "a", State: "working"}, {Name: "b", State: "blocked"}},
		"3 running, 2 wait":  append(atWork("a", "b", "c"), sessions.Worker{Name: "d", State: "blocked"}, sessions.Worker{Name: "e", State: "blocked"}),
		"1 running, 1 idle":  {resting, {Name: "a", State: "working"}},
	} {
		if got := under(show(workers...), workersLabel); len(got) != len(workers)+1 || strings.TrimSuffix(got[0], "   r Hide") != want {
			t.Errorf("the count of %d workers reads %q, want %q", len(workers), got, want)
		}
	}
	if detail := strings.Join(show(), "\n"); strings.Contains(detail, workersLabel) {
		t.Errorf("a session that started nothing has a line for it:\n%s", detail)
	}
	// A name and a note too long for a row go on under the name, on a row more at most.
	long := under(show(sessions.Worker{Name: "paint the shed", State: "blocked", Note: "approve Bash: " + strings.Repeat("paint --coat ", 12)}, resting), workersLabel)
	if len(long) != 2+maxWorkerRows || !strings.HasPrefix(long[1], "!  paint the shed: approve Bash: paint") ||
		!strings.HasPrefix(long[2], "   paint --coat") || !strings.HasSuffix(long[2], "...") || long[3] != "o  scan: between two batches" {
		t.Errorf("a worker with a long note has %q", long)
	}
	// Past the lines there are for them, the last one counts the rest.
	var many []sessions.Worker
	for i := range detailHigh {
		many = append(many, sessions.Worker{Name: "worker " + string(rune('a'+i)), State: "working"})
	}
	if got := under(show(many...), workersLabel); len(got) != 14 || got[1] != "*  worker a" || got[12] != "*  worker l" || got[13] != "   10 more" {
		t.Errorf("under %s the detail of many workers has %q", workersLabel, got)
	}
}

// A session at work shows how long ago the user sent it their latest message, and not how long
// ago it last reported that it works, which it does at every step. One whose transcript has no
// such message counts from its report, as a session in any other state does. Its row, its card
// and its detail have one time in each case.
func TestAWorkingSessionCountsFromTheLatestMessageOfTheUser(t *testing.T) {
	m := detailBoard(t)
	now := time.Now()
	reported := now.Add(-6*time.Minute - 5*time.Second)
	for name, tt := range map[string]struct {
		open       sessions.OpenSession
		sent       time.Duration
		word, want string // the state, and the time on the row and on the card
		long       string // the time in the detail
	}{
		"at work":                         {sessions.OpenSession{State: "working", Since: reported}, 10 * time.Hour, "* working", "10h", "10 hours"},
		"at work, with no message":        {sessions.OpenSession{State: "working", Since: reported}, 0, "* working", "6m", "6 minutes"},
		"at work through what it started": {sessions.OpenSession{State: "working", Kind: onlyWorkers, Since: reported, Workers: atWork("proof")}, 3 * 24 * time.Hour, "* working", "3d", "3 days"},
		"at work without its own report":  {sessions.OpenSession{State: "working"}, 2 * time.Minute, "* working", "2m", "2 minutes"},
		"with neither time":               {sessions.OpenSession{State: "working"}, 0, "* working", "", ""},
		"that waits":                      {sessions.OpenSession{State: "blocked", Kind: "question", Message: "Salt?", Since: reported}, 10 * time.Hour, "! asks", "6m", "6 minutes"},
		"that is idle":                    {sessions.OpenSession{State: "idle", Since: reported}, 10 * time.Hour, "o idle", "6m", "6 minutes"},
		"that is done":                    {sessions.OpenSession{State: "done", Since: reported}, 10 * time.Hour, "+ unread", "6m", "6 minutes"},
	} {
		look := detailLook()
		did := look.did["s2"]
		if did.Sent = (time.Time{}); tt.sent > 0 {
			did.Sent = now.Add(-tt.sent - 5*time.Second)
		}
		tt.open.Label = "A2 - P-002 Bread"
		look.sessions["s2"], look.did["s2"] = tt.open, did
		on := detailOn(t, update(m, look), "A2")

		state := "  " + tt.word
		if tt.long != "" {
			state += "  for " + tt.long
		}
		if got := detailLines(on, detailWide, detailHigh)[1]; got != state {
			t.Errorf("a session %s: its detail has %q, want %q", name, got, state)
		}
		if row := regexp.MustCompile(`(?m) A2 *(\w*)$`).FindStringSubmatch(listText(on)); row == nil || row[1] != tt.want {
			t.Errorf("a session %s: its row has the time %q, want %q:\n%s", name, row, tt.want, listText(on))
		}
		s, _ := on.sessionAt(on.chosen)
		card := ansi.Strip(on.renderCard(s.target, 60, false))
		if want := strings.TrimSpace(tt.word + " " + tt.want); !strings.Contains(card, want+" ") {
			t.Errorf("a session %s: its card lacks %q:\n%s", name, want, card)
		}
	}
}

// After the time of its state, the detail says how long ago the session started, in every state. It
// does not where that is unknown, says the same, or has no room, and the list and the cards never do.
func TestDetailSaysWhenTheSessionStarted(t *testing.T) { atOneMoment(t, sessionStarts) }

func sessionStarts(t *testing.T) {
	const minute, day = time.Minute, 24 * time.Hour
	m := detailBoard(t)
	now := time.Now()
	for _, tt := range []struct {
		state          string
		since, started time.Duration // before now, where 0 is unknown
		width          int
		want           string
	}{
		{"working", 14 * minute, 3 * day, detailWide, "* working  for 14 minutes   started 3d ago"},
		{"blocked", 14 * minute, 3 * day, detailWide, "! asks  for 14 minutes   started 3d ago"},
		{"idle", 2 * day, 9 * day, detailWide, "o idle  for 2 days   started 9d ago"},
		{"done", 5 * time.Second, 5 * minute, detailWide, "+ unread  for 5 seconds   started 5m ago"},
		{"working", 0, 3 * day, detailWide, "* working   started 3d ago"},
		{"working", 14 * minute, 0, detailWide, "* working  for 14 minutes"},
		{"working", 0, -time.Hour, detailWide, "* working"}, // by a clock that is behind
		{"idle", 3 * day, 3*day + 2*time.Hour, detailWide, "o idle  for 3 days"},
		{"working", 14 * minute, 14*minute + time.Second, detailWide, "* working  for 14 minutes"},
		{"working", 14*minute + 59*time.Second, 15 * minute, detailWide, "* working  for 14 minutes"},
		{"idle", 14 * minute, 9 * minute, detailWide, "o idle  for 14 minutes"},
		{"working", 14 * minute, 3 * day, detailEdge + 42, "* working  for 14 minutes   started 3d ago"},
		{"working", 14 * minute, 3 * day, detailEdge + 41, "* working  for 14 minutes"},
	} {
		look := detailLook()
		open, did := sessions.OpenSession{State: tt.state, Label: "A2 - P-002 Bread"}, look.did["s2"]
		did.Sent, did.Started = time.Time{}, time.Time{}
		if tt.since > 0 {
			open.Since = now.Add(-tt.since)
		}
		look.sessions["s2"], look.did["s2"] = open, did
		without := detailOn(t, update(m, look), "A2")
		if tt.started != 0 {
			did.Started = now.Add(-tt.started)
		}
		look.did["s2"] = did
		on := detailOn(t, update(m, look), "A2")
		if got := strings.TrimSpace(detailLines(on, tt.width, detailHigh)[1]); got != tt.want {
			t.Errorf("%s for %v, started %v ago, in %d columns: %q, want %q", tt.state, tt.since, tt.started, tt.width, got, tt.want)
		}
		s, _ := on.sessionAt(on.chosen)
		if listText(on) != listText(without) || on.renderCard(s.target, 60, false) != without.renderCard(s.target, 60, false) {
			t.Errorf("%s, started %v ago: that changes the list or the card", tt.state, tt.started)
		}
	}
}

// Before its name, a worker of the detail has how long ago it began: in a column as wide as
// the longest of the times, and in dim for each of them. A worker whose record has
// no time leaves its place empty, and a list in which none has one gets no column.
func TestDetailTimesTheWorkersOfASession(t *testing.T) { atOneMoment(t, workerTimes) }

func workerTimes(t *testing.T) {
	m := idleRevealed(detailBoard(t))
	look := detailLook()
	show := func(workers ...sessions.Worker) (model, []string) {
		t.Helper()
		session := look.sessions["s5"]
		session.Workers = workers
		look.sessions["s5"] = session
		on := detailOn(t, update(m, look), "A1")
		return on, under(detailLines(on, detailWide, detailHigh), workersLabel)
	}
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	on, got := show(
		sessions.Worker{Name: "scan", State: "idle", Note: "between two batches", Since: ago(40 * time.Second)},
		sessions.Worker{Name: "sort the receipts", State: "blocked", Note: "approve Bash: mv", Since: ago(9 * time.Minute)},
		sessions.Worker{Name: "bind", State: "working", Note: "page 3 of 9", Since: ago(3 * time.Hour)},
		sessions.Worker{Name: "file them", State: "blocked"},
		sessions.Worker{Name: "press", State: "working", Since: ago(50 * time.Hour)},
	)
	if want := []string{
		"2 running, 2 wait, 1 idle   r Hide",
		"!   9m  sort the receipts: approve Bash: mv",
		"!       file them",
		"*   3h  bind: page 3 of 9",
		"*   2d  press",
		"o  40s  scan: between two batches",
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has\n%s\nwant\n%s", workersLabel, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if drawn := detailDrawn(on, detailWide, detailHigh); !strings.Contains(drawn, on.muted().Render(" 9m  ")) || !strings.Contains(drawn, on.muted().Render("     ")+"file them") {
		t.Errorf("the time of a worker is not in dim, or the place of one is not empty:\n%q", drawn)
	}

	// The rows of a long note go on under the name, and are cut within the width that the
	// column leaves.
	note := "approve Bash: " + strings.Repeat("paint --coat ", 12)
	_, long := show(sessions.Worker{Name: "paint the shed", State: "blocked", Note: note, Since: ago(12 * time.Minute)}, sessions.Worker{Name: "scan", State: "idle"})
	_, bare := show(sessions.Worker{Name: "paint the shed", State: "blocked", Note: note}, sessions.Worker{Name: "scan", State: "idle"})
	if len(long) != 2+maxWorkerRows || !strings.HasPrefix(long[1], "!  12m  paint the shed: approve Bash: paint") ||
		!strings.HasPrefix(long[2], "        ") || strings.TrimLeft(long[2], " ") != long[2][8:] || !strings.HasSuffix(long[2], "...") || long[3] != "o       scan" {
		t.Errorf("a worker with a time and a long note has %q", long)
	}
	// Without a time the same rows start at the names, and are as wide at most.
	if len(bare) != len(long) || !strings.HasPrefix(bare[1], "!  paint the shed: approve") || bare[3] != "o  scan" || len(long[1]) > max(len(bare[1]), len(bare[2])) {
		t.Errorf("without a time the worker has %q, and with one %q", bare, long)
	}
	// The column is as wide as the longest time, wherever in the list that one is.
	if _, got := show(sessions.Worker{Name: "glue", State: "working", Since: ago(12 * time.Minute)}, sessions.Worker{Name: "trim", State: "working", Since: ago(5 * time.Minute)}); !slices.Equal(got[1:], []string{"*  12m  glue", "*   5m  trim"}) {
		t.Errorf("two workers with times of two widths have %q", got)
	}
	// The line that counts the workers past those that are named is under the names.
	var many []sessions.Worker
	for i := range detailHigh {
		many = append(many, sessions.Worker{Name: "worker " + string(rune('a'+i)), State: "working", Since: ago(time.Duration(i+1) * time.Second)})
	}
	if _, got := show(many...); len(got) != 14 || got[1] != "*   1s  worker a" || got[12] != "*  12s  worker l" || got[13] != "        10 more" {
		t.Errorf("under %s the detail of many workers has %q", workersLabel, got)
	}
}

// The workers stand right under each other, in a detail of any height, also where one takes a second
// row. That row starts under the name.
func TestNoEmptyRowPartsTheWorkers(t *testing.T) {
	m := idleRevealed(detailBoard(t))
	waits, works := sessions.Worker{Name: "sort", State: "blocked", Note: "approve"}, sessions.Worker{Name: "bind", State: "working"}
	idle, other := sessions.Worker{Name: "scan", State: "idle"}, sessions.Worker{Name: "file", State: "idle"}
	long := func(w sessions.Worker) sessions.Worker {
		w.Note = strings.Repeat("page ", 12) + "9"
		return w
	}
	const first, second = ": page page page page page page page page", "   page page page page 9"
	for name, tt := range map[string]struct {
		workers []sessions.Worker
		want    []string // under the count
	}{
		"one row each":      {[]sessions.Worker{idle, works, other, waits}, []string{"!  sort: approve", "*  bind", "o  scan", "o  file"}},
		"one at work wraps": {[]sessions.Worker{idle, long(works), other, waits}, []string{"!  sort: approve", "*  bind" + first, second, "o  scan", "o  file"}},
		"an idle one wraps": {[]sessions.Worker{long(idle), works, other}, []string{"*  bind", "o  scan" + first, second, "o  file"}},
		"all of them wrap":  {[]sessions.Worker{long(works), long(works)}, []string{"*  bind" + first, second, "*  bind" + first, second}},
	} {
		s := newSession("s1", sessions.OpenSession{State: "idle", Workers: tt.workers}, claude.Activity{})
		for most := range detailTall {
			var rows []string
			for _, row := range m.workerDetail(s, 50, most) {
				var line strings.Builder
				for _, s := range row {
					line.WriteString(s.text)
				}
				rows = append(rows, strings.TrimRight(unmark.Replace(line.String()), " "))
			}
			if len(rows) > most || slices.Contains(rows, "") {
				t.Errorf("%s: %d rows in %d, or an empty one:\n%s", name, len(rows), most, strings.Join(rows, "\n"))
			}
			if most > len(tt.want) && !slices.Equal(rows[1:], tt.want) {
				t.Errorf("%s: in %d rows the workers are\n%s\nwant\n%s", name, most, strings.Join(rows[1:], "\n"), strings.Join(tt.want, "\n"))
			}
		}
	}
}

// The time of a worker that waits or is idle counts from when it came to that state, and from
// when it began where no record has that. That of a worker at work counts from when it began.
func TestDetailTimesAWorkerInItsState(t *testing.T) {
	m := idleRevealed(detailBoard(t))
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	began, came := ago(9*time.Hour), ago(5*time.Minute)
	for name, tt := range map[string]struct {
		worker sessions.Worker
		want   string
	}{
		"at work":                  {sessions.Worker{State: "working", Since: began, Changed: came}, "*  9h  w"},
		"is idle":                  {sessions.Worker{State: "idle", Since: began, Changed: came}, "o  5m  w"},
		"waits":                    {sessions.Worker{State: "blocked", Since: began, Changed: came}, "!  5m  w"},
		"is idle, no change known": {sessions.Worker{State: "idle", Since: began}, "o  9h  w"},
		"waits, no change known":   {sessions.Worker{State: "blocked", Since: began}, "!  9h  w"},
		"is idle, no start known":  {sessions.Worker{State: "idle", Changed: came}, "o  5m  w"},
		"at work, no start known":  {sessions.Worker{State: "working", Changed: came}, "*  w"},
	} {
		tt.worker.Name = "w"
		look := detailLook()
		session := look.sessions["s5"]
		session.Workers = []sessions.Worker{tt.worker}
		look.sessions["s5"] = session
		if got := under(detailLines(detailOn(t, update(m, look), "A1"), detailWide, detailHigh), workersLabel); len(got) != 2 || got[1] != tt.want {
			t.Errorf("a worker that %s has %q, want %q", name, got, tt.want)
		}
	}
}

// A worker has the mark of its state in the color of that, as the row of a session has. Its time and
// its model are muted. The rest is as any text at work and muted when idle, and what one waits for is
// in yellow.
func TestDetailMarksTheWorkers(t *testing.T) {
	m := idleRevealed(detailBoard(t))
	look := detailLook()
	session := look.sessions["s5"]
	began := time.Now().Add(-9*time.Hour - time.Minute)
	session.Workers = []sessions.Worker{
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
		drawn := detailDrawn(on, detailWide, detailHigh)
		muted, calls := on.muted(), normal.Foreground(on.strong(yellow))
		mark := func(text string, h hue) string { return normal.Foreground(on.strong(h)).Render(text) }
		for _, want := range []string{
			mark("*", cyan) + "  " + muted.Render("9h  ") + "bind: page 3 of 9",
			mark("o", slate) + "  " + muted.Render("9h  ") + muted.Render("scan") + muted.Render(": between two batches"),
			mark("!", yellow) + "  " + muted.Render("9h  ") + "sort" + calls.Render(": approve Bash: mv"),
			on.modelStyle().Render("opus 5.6"),
		} {
			if !strings.Contains(drawn, want) {
				t.Errorf("on %v the detail lacks %q:\n%q", ground, want, drawn)
			}
		}
	}
}

// The detail has as many lines as the height that it is given, and none wider than the width
// that it is given. A detail that is too low for all of it keeps the question and the buttons.
func TestDetailTakesTheRoomThereIs(t *testing.T) {
	m := detailBoard(t)
	for _, width := range []int{49, 61, 81, 203} {
		drawn := m.drawDetail(width, detailHigh).lines
		if len(drawn) != detailHigh {
			t.Errorf("in %d columns the detail has %d lines, in a height of %d", width, len(drawn), detailHigh)
		}
		for _, line := range drawn {
			if got := ansi.StringWidth(line); got > width {
				t.Errorf("in %d columns a line of the detail is %d wide: %q", width, got, ansi.Strip(line))
			}
		}
	}

	for height, want := range map[int]struct {
		said, asks bool
	}{22: {true, true}, 14: {true, true}, 13: {false, true}, 9: {false, true}, 7: {false, true}, 5: {false, true}, 4: {false, true}, 3: {false, true}, 2: {false, false}, 1: {false, false}} {
		detail := detailLines(m, detailWide, height)
		text := strings.Join(detail, "\n")
		if got := buttonsOf(m, detailWide, height); len(detail) != height || got != buttonsText {
			t.Errorf("in %d rows the detail has %d lines, and %q for its buttons", height, len(detail), got)
		}
		if strings.Contains(text, saidHeading) != want.said || strings.Contains(text, "Paint it green?") != want.asks {
			t.Errorf("in %d rows the detail reads:\n%s", height, text)
		}
	}

	// A message longer than its room shows its end, and its heading counts what comes before.
	look := detailLook()
	long := look.did["s1"]
	long.Said = nil
	for i := range 40 {
		long.Said = append(long.Said, fmt.Sprintf("Line %d of it.", i+1))
	}
	look.did["s1"] = long
	detail := detailLines(update(m, look), detailWide, detailHigh)
	if lacks := inOrder(detail, saidHeading+strings.Repeat(" ", detailWide-detailEdge-len(saidHeading+"30 earlier lines"))+"30 earlier lines", "Line 31 of it.", "Line 40 of it."); lacks != "" || strings.Contains(strings.Join(detail, "\n"), "Line 30 of it.") {
		t.Errorf("the detail of a long message lacks %q in its place, or has a line too many:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// The count has the lines that the message is not read back to.
	long.Earlier = 200
	look.did["s1"] = long
	if detail := detailLines(update(m, look), detailWide, detailHigh); inOrder(detail, " 230 earlier lines", "Line 31 of it.") != "" {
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
		session.Workers = append(session.Workers, sessions.Worker{Name: fmt.Sprintf("crewmate: lane %d", i+1), State: "working"})
	}
	look.sessions["s1"], look.did["s1"] = session, did
	return look
}

// The rows that the detail has to spare go to its latest message until that has saidRows, or all
// it needs, then to its workers until each is named, and then to the message until that is whole.
// Neither is cut short for more than the empty last row, and the buttons are where they are whatever the two
// take. A detail too low for any of the message has the workers in its rows.
func TestDetailSpareRows(t *testing.T) {
	t.Parallel()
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
					if len(detail) != height || detail[buttonsRow(height)] != buttonsText {
						fail("the buttons are not in their place")
					}
					// What of the workers is there: the count, and each by name or as one of the rest.
					named, more := 0, 0
					rows := under(detail, workersLabel)
					if workers > 0 && (len(rows) == 0 || rows[0] != fmt.Sprintf("%d running", workers)) {
						fail("the count of the workers is not there")
					}
					for _, row := range rows {
						if strings.HasPrefix(row, "*  crewmate: lane ") {
							named++
						}
						if strings.HasSuffix(row, " more") {
							_, _ = fmt.Sscanf(row, "%d more", &more)
						}
					}
					if named+more > 0 && named+more != workers {
						fail(fmt.Sprintf("%d workers are named and %d counted", named, more))
					}
					// What of the message is there.
					quoted, before := saidText(t, detail)
					said := len(quoted)
					if said > 0 && before != lines+earlier-said {
						fail(fmt.Sprintf("the message says that %d lines come earlier", before))
					}
					// A taller detail has no less of either.
					if named < wasNamed && (said == 0 || wasSaid > 0) {
						fail(fmt.Sprintf("%d workers are named, and %d were in a row less", named, wasNamed))
					}
					if said < wasSaid {
						fail(fmt.Sprintf("%d lines of the message are there, and %d were in a row less", said, wasSaid))
					}
					wasNamed, wasSaid = named, said
					if named > 0 && said > 0 && said < min(lines, saidRows) {
						fail("a worker is named before the message has its rows")
					}
					if named < workers && said > saidRows {
						fail("the message has more than its rows before each worker is named")
					}
					if height > 11 && detail[height-1] == "" && detail[height-2] == "" && (named < workers || said > 0 && said < lines) {
						fail("two rows are empty, and something is left out")
					}
					// The last row is empty, but for a message that would else have less than its minimum.
					if atLeast := said > 0 && said == min(lines, minDetailSaid); height > 11 && detail[height-1] != "" && !atLeast {
						fail("the last row is not empty")
					}
				}
				if wasNamed != workers || wasSaid != lines {
					t.Errorf("in 70 rows %d of %d workers are named, and %d of %d lines are there", wasNamed, workers, wasSaid, lines)
				}
			}
		}
	}

	// Seven workers show with room for them, over the rows that a long message has first.
	seven := update(m, spareLook(7, 40, 0))
	detail := detailLines(seven, detailWide, 29)
	if got := under(detail, workersLabel); len(got) != 8 || got[7] != "*  crewmate: lane 7" {
		t.Errorf("under %s the detail has %q", workersLabel, got)
	}
	if got, before := saidText(t, detail); before != 32 || !slices.Equal(got, numbered(40)[32:]) {
		t.Errorf("under seven workers the message is %q after %d lines", got, before)
	}
	// In fewer rows the message keeps its own and the workers lose their names. One that would have
	// less than minDetailSaid leaves its rows to them.
	for height, want := range map[int]struct{ named, quoted int }{
		13: {1, 0}, 15: {3, 0}, 16: {0, 3}, 17: {0, 3}, 18: {0, 4}, 22: {0, 8}, 23: {0, 8}, 24: {1, 8}, 28: {5, 8}, 29: {7, 8}, 30: {7, 9},
	} {
		detail := detailLines(seven, detailWide, height)
		said, _ := saidText(t, detail)
		named, quoted := strings.Count(strings.Join(detail, "\n"), "crewmate: lane "), len(said)
		if named != want.named || quoted != want.quoted {
			t.Errorf("in %d rows %d workers are named over %d rows of the message, want %d over %d:\n%s",
				height, named, quoted, want.named, want.quoted, strings.Join(detail, "\n"))
		}
	}
	// A worker has its name before the message has more than its rows, and before a second row for
	// its note.
	noted7 := spareLook(7, 40, 0)
	for i := range noted7.sessions["s1"].Workers {
		noted7.sessions["s1"].Workers[i].Note = strings.Repeat("mixing the paint ", 5)
	}
	detail = detailLines(update(m, noted7), detailWide, 29)
	if said, _ := saidText(t, detail); strings.Count(strings.Join(detail, "\n"), "crewmate: lane ") != 7 || len(said) != saidRows {
		t.Errorf("seven workers with notes over a message:\n%s", strings.Join(detail, "\n"))
	}
	// Rows past the workers are the message's, down to the last one.
	if got, before := saidText(t, detailLines(seven, detailWide, 33)); len(got) != 11 || before != 29 || got[10] != "Line 40 of it." {
		t.Errorf("with four rows more the message is %q", got)
	}

	// Each worker has a row before one has a second for its note.
	look := spareLook(4, 0, 0)
	session := look.sessions["s1"]
	for i := range session.Workers {
		session.Workers[i].Note = strings.Repeat("mixing the paint ", 5)
	}
	look.sessions["s1"] = session
	noted := update(m, look)
	for height, want := range map[int]int{14: 4, 15: 5, 16: 6, 17: 7, 18: 8, 19: 9, 20: 9} {
		got := under(detailLines(noted, detailWide, height), workersLabel)
		names := 0
		for _, row := range got {
			if strings.HasPrefix(row, "*  crewmate: lane ") {
				names++
			}
		}
		if len(got) != want || height > 14 && names != 4 || height == 14 && got[3] != "   2 more" {
			t.Errorf("in %d rows the workers with notes have %q, want %d rows", height, got, want)
		}
	}

	// Texts too long for the detail are cut for the count of the workers, not the count for them.
	look = spareLook(3, 40, 0)
	did := look.did["s1"]
	did.Goal = strings.Repeat("We're building the shed from the kit. ", 20)
	look.did["s1"] = did
	if detail := detailLines(update(m, look), detailWide, 13); inOrder(detail, answerButton, "  Goal", "  "+workersLabel+"   3 running") != "" {
		t.Errorf("under a long goal the detail has:\n%s", strings.Join(detail, "\n"))
	}
}

// A worker has the model that it runs on at the right end of its first row, in the ink of that of the session.
// The names start at one column, whatever the models are, and none has a row under a model.
func TestDetailNamesTheModelsOfTheWorkers(t *testing.T) {
	m := detailBoard(t)
	show := func(m model, workers ...sessions.Worker) (model, []string) {
		t.Helper()
		look := detailLook()
		session, did := look.sessions["s5"], look.did["s5"]
		session.Workers, did.Model = workers, "Fable 5.2"
		look.sessions["s5"], look.did["s5"] = session, did
		on := detailOn(t, update(m, look), "A1")
		return on, under(detailLines(on, detailWide, detailHigh), workersLabel)
	}
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	reader := sessions.Worker{Name: "reader fixes", State: "working", Model: "Opus 5.6", Since: ago(15 * time.Minute)}
	waits := sessions.Worker{Name: "sort", State: "blocked", Note: "approve Bash: " + strings.Repeat("mv ", 10) + "now", Model: "Sonnet 5.6", Since: ago(6 * time.Minute)}
	bare := sessions.Worker{Name: "npm run dev", State: "working", Since: ago(3 * time.Hour)}
	on, got := show(m, reader, waits, bare)
	if want := []string{
		"2 running, 1 waits",
		atEnd("!   6m  sort: approve Bash: mv mv mv", "sonnet 5.6"),
		"        mv mv mv mv mv mv mv now",
		atEnd("*  15m  reader fixes", "opus 5.6"),
		"*   3h  npm run dev",
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has\n%s\nwant\n%s", workersLabel, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Every model has one ink, that of the session included, which is muted where the background is unknown.
	for name, on := range map[string]model{"unknown": on, "black": update(on, tea.BackgroundColorMsg{Color: color.Black})} {
		drawn := detailDrawn(on, detailWide, detailHigh)
		for _, model := range []string{"fable 5.2", "opus 5.6", "sonnet 5.6"} {
			if !strings.Contains(drawn, on.modelStyle().Render(model)) {
				t.Errorf("on a background that is %s the detail lacks %q in the ink of a model:\n%q", name, model, drawn)
			}
		}
	}
	// Without a model a list is as it is without the column.
	if _, got := show(m, bare); !slices.Equal(got[1:], []string{"*  3h  npm run dev"}) {
		t.Errorf("a worker without a model has %q", got)
	}
	// A model of any length leaves room for the names.
	long := sessions.Worker{Name: "scan", State: "working", Model: strings.Repeat("a long name ", 9)}
	if _, got := show(m, long); len(got) != 2 || got[1] != atEnd("*  scan", "a long name a lon...") {
		t.Errorf("a worker with a long model has %q", got)
	}
}

// A shell command has "shell" where the model of another worker stands, and comes after the agents
// that work, wait or are idle as it does. Alone they are there only where the session is at work for them,
// see TestLoneShellsShowWhereTheyKeepASessionAtWork.
func TestDetailTellsTheShellsOfASession(t *testing.T) {
	m := idleRevealed(detailBoard(t))
	show := func(workers ...sessions.Worker) (model, []string) {
		t.Helper()
		look := detailLook()
		session := look.sessions["s5"]
		session.Workers = workers
		look.sessions["s5"] = session
		on := detailOn(t, update(m, look), "A1")
		return on, under(detailLines(on, detailWide, detailHigh), workersLabel)
	}
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d - 100*time.Millisecond) }
	builder := sessions.Worker{Name: "brew the tea", State: "working", Model: "Opus 5.6", Since: ago(12 * time.Minute)}
	shell := sessions.Worker{Name: "watch the kettle", State: "working", Shell: true, Since: ago(4 * time.Minute)}
	waits := sessions.Worker{Name: "pour", State: "blocked", Note: "approve " + strings.Repeat("cup ", 9) + "now", Shell: true, Since: ago(time.Minute)}
	bare := sessions.Worker{Name: "count the cups", State: "working", Since: ago(2 * time.Hour)}
	on, got := show(builder, shell, bare, waits)
	if want := []string{
		"3 running, 1 waits",
		atEnd("!   1m  pour: approve cup cup cup cup", "shell"),
		"        cup cup cup cup cup now",
		atEnd("*  12m  brew the tea", "opus 5.6"),
		"*   2h  count the cups",
		atEnd("*   4m  watch the kettle", "shell"),
	}; !slices.Equal(got, want) {
		t.Errorf("under %s the detail has\n%s\nwant\n%s", workersLabel, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if drawn := detailDrawn(on, detailWide, detailHigh); !strings.Contains(drawn, on.muted().Render(shellNote)) {
		t.Errorf("the detail lacks a muted %q:\n%q", shellNote, drawn)
	}
	for name, shells := range map[string][]sessions.Worker{"a shell": {shell}, "two, of which one waits": {shell, waits}} {
		if on, got := show(shells...); got != nil || strings.Contains(strings.Join(detailLines(on, detailWide, detailHigh), "\n"), "kettle") {
			t.Errorf("%s alone has %q", name, got)
		}
	}
	// An agent that is idle is one that the session gave work to.
	if _, got := show(shell, sessions.Worker{Name: "taste", State: "idle"}); !slices.Equal(got, []string{"1 running, 1 idle   r Hide", atEnd("*  4m  watch the kettle", "shell"), "o      taste"}) {
		t.Errorf("a shell beside an agent that is idle has %q", got)
	}
	if _, got := show(bare); !slices.Equal(got[1:], []string{"*  2h  count the cups"}) {
		t.Errorf("a worker of no known model alone has %q", got)
	}
}

// What a recap says about a session is under three muted labels, each with its text wrapped
// beside it and none cut off.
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
	got := read((model{}).labelled([]section{
		{goalLabel, (model{}).tell("", "Craft the first issue.", 0)}, {nextLabel, (model{}).tell("", plan, 0)},
		{doingLabel, nil}, {waitLabel, (model{}).tell("", "Your answers.", 0)},
	}, 40))
	want := []string{
		"~Goal      ~Craft the first issue.",
		"--",
		"~Next      ~Quit the editor, then run the",
		"~          ~plan that is saved under the",
		"~          ~notes of the first issue.",
		"--",
		"~Waits on  ~Your answers.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The text starts at the same column beside one label alone.
	short := read((model{}).labelled([]section{{goalLabel, (model{}).tell("", "Craft it.", 0)}, {nextLabel, (model{}).tell("", "", 0)}, {waitLabel, nil}}, 40))
	if !slices.Equal(short, []string{"~Goal      ~Craft it."}) {
		t.Errorf("with a goal alone: %q", short)
	}
	if none := (model{}).labelled([]section{{goalLabel, (model{}).tell("", "", 0)}, {nextLabel, nil}}, 40); none != nil {
		t.Errorf("with no text: %v", none)
	}
	// A text goes after its note, which is muted, and is cut off after the most rows it may take.
	noted := read((model{}).labelled([]section{{clearedLabel, (model{}).tell(clearedMark, plan, 2)}}, 40))
	if want := []string{"~Asked     ~~(cleared) ~Quit the editor,", "~          ~then run the plan that is..."}; !slices.Equal(noted, want) {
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
	text := strings.Join(detail, "\n")
	if lacks := inOrder(detail,
		buttonsText,
		"",
		"  Goal      Craft the first issue; a plan for the notes is",
		"            also ready.",
		"",
		"  Next      Quit the editor, then run the plan.",
		"",
		"  Waits on  Your answers, asked in chat: the claim of the",
		"            issue in one sentence, and what the mayor said",
		"            about the bridge that summer.",
	); lacks != "" || strings.Contains(strings.Join(detail[:18], "\n"), "...") || strings.Contains(text, "Awaiting") || strings.Contains(text, nextLabel+": ") {
		t.Errorf("the detail lacks %q in its place, or cuts a line off:\n%s", lacks, strings.Join(detail, "\n"))
	}
	// One empty row parts two labels, and none comes twice.
	for i := 1; i < 17; i++ {
		if detail[i] == "" && detail[i-1] == "" {
			t.Errorf("two empty rows at %d of the detail:\n%s", i, strings.Join(detail, "\n"))
		}
	}
}

// The text beside the labels starts at one column in every session, whichever labels it has.
func TestDetailTextStartsAtOneColumn(t *testing.T) {
	m := detailBoard(t)
	recap := claude.Activity{Goal: "=We bake.", Next: "=Weigh it. Waiting on =the oven.", Steps: []claude.Step{{Text: "=Read it"}}}
	for name, tt := range map[string]struct {
		open   sessions.OpenSession
		did    claude.Activity
		labels []string
	}{
		"a goal alone":    {sessions.OpenSession{State: "idle"}, claude.Activity{Goal: "=We bake."}, []string{goalLabel}},
		"a step alone":    {sessions.OpenSession{State: "working"}, claude.Activity{Steps: recap.Steps}, []string{doingLabel}},
		"a whole recap":   {sessions.OpenSession{State: "idle"}, recap, []string{goalLabel, nextLabel, waitLabel, doneLabel}},
		"workers as well": {sessions.OpenSession{State: "working", Workers: atWork("bake")}, recap, []string{goalLabel, nextLabel, waitLabel, doingLabel, workersLabel}},
	} {
		look := detailLook()
		tt.open.Label = "A2 - P-002 Bread"
		look.sessions["s2"], look.did["s2"] = tt.open, tt.did
		var labels []string
		for _, line := range detailLines(detailOn(t, update(m, look), "A2"), detailWide, detailHigh) {
			if strings.Contains(line, "* working") {
				continue // the state of the session
			}
			at := strings.IndexAny(line, "=*")
			if at < 0 {
				continue
			}
			if label := strings.TrimSpace(line[:at]); label != "" {
				labels = append(labels, label)
			} else {
				labels = append(labels, workersLabel) // whose marks are under the count
			}
			if want := detailEdge + 10; at != want {
				t.Errorf("%s: the text of %q starts at %d, want %d", name, line, at, want)
			}
		}
		if !slices.Equal(labels, tt.labels) {
			t.Errorf("%s: labels %q, want %q", name, labels, tt.labels)
		}
	}
}

// Shell commands alone show in neither view, however many there are, unless they are why the session
// counts as working: its own turn is over then. Beside an agent they show in any state that shows
// workers.
func TestLoneShellsShowWhereTheyKeepASessionAtWork(t *testing.T) {
	shell := sessions.Worker{Name: "watch the oven", State: "working", Shell: true}
	asks := sessions.Worker{Name: "open the door", State: "blocked", Shell: true}
	for name, tt := range map[string]struct {
		state   string
		cleared bool
		did     claude.Activity
		want    state
		lone    bool // whether they show with no agent beside them
	}{
		"its turn is over":             {"done", false, claude.Activity{Text: "It is up."}, stateWorking, true},
		"it was idle":                  {"idle", false, claude.Activity{Text: "It is up."}, stateWorking, true},
		"in a turn of its own":         {"working", false, claude.Activity{Text: "It is up."}, stateWorking, false},
		"it asks":                      {"blocked", false, claude.Activity{Text: "It is up."}, stateAsks, false},
		"it asks in plain text":        {"done", false, claude.Activity{Text: "Is it up?", Asks: true}, stateAsks, false},
		"it has a commit ready":        {"done", false, claude.Activity{Commit: claude.Commit{Title: "fix: Bake"}}, stateCommit, false},
		"it failed":                    {"error", false, claude.Activity{Text: "It is up."}, stateFailed, false},
		"it asked and was cleared":     {"blocked", true, claude.Activity{Text: "It is up."}, stateIdle, false},
		"it asked in text and cleared": {"done", true, claude.Activity{Text: "Is it up?", Asks: true}, stateIdle, false},
	} {
		for beside, workers := range map[string][]sessions.Worker{"one": {shell}, "two": {shell, asks}, "an agent and one": append(atWork("knead"), shell)} {
			m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
				Sessions: func() (map[string]sessions.OpenSession, error) {
					return map[string]sessions.OpenSession{"s1": {State: tt.state, Message: "ok?", Since: time.Now(), Workers: workers}}, nil
				},
				Activity: func(string) claude.Activity { return tt.did },
			})
			m.all[0].Session = "s1"
			m.place(m.all)
			m = update(update(m, m.loadSessions()()), tea.WindowSizeMsg{Width: 150, Height: 40})
			if tt.cleared {
				m = press(m, clearKey)
			}
			if s := m.looked["s1"]; s.state != tt.want || s.cleared != tt.cleared {
				t.Fatalf("%s: it is %q, cleared %v", name, s.state, s.cleared)
			}
			want := tt.lone || beside == "an agent and one"
			rows, detail := listText(m), strings.Join(detailText(m), "\n")
			for where, got := range map[string]bool{
				"its card":   strings.Contains(ansi.Strip(onProjects(m).render()), workerMark),
				"its row":    strings.Contains(rows, " worker"),
				"its detail": strings.Contains(detail, workersLabel) && strings.Contains(detail, "watch the oven"),
				"a search":   strings.Contains(m.sessions[0].says(), "watch the oven"),
			} {
				if got != want {
					t.Errorf("%s, with %s: %s tells of it: %v, want %v\n%s", name, beside, where, got, want, m.render())
				}
			}
		}
	}
}

// A step that the session may have taken since its recap is in the detail all the same,
// after a note in dim that says so, and so are its goal and what it waited on then.
func TestDetailNextMayBeDone(t *testing.T) {
	m := detailBoard(t)
	look := detailLook()
	did := look.did["s1"]
	did.Goal, did.Next = "Crafting the first issue.", ""
	did.StaleNext, did.Stale = "Quit the editor, then run the plan. Awaiting your answers, asked in chat.", true
	look.did["s1"] = did
	stale := update(m, look)
	detail := detailLines(stale, detailWide, detailHigh)
	if lacks := inOrder(detail,
		"  Goal      (may be out of date) Crafting the first issue.",
		"",
		"  Next      (may be done) Quit the editor, then run the plan.",
		"",
		"  Waits on  (may be over) Your answers, asked in chat.",
	); lacks != "" {
		t.Errorf("the detail lacks %q in its place:\n%s", lacks, strings.Join(detail, "\n"))
	}
	for _, want := range []string{"\x1b[2m" + staleGoal + " \x1b[mCrafting the first", "\x1b[2m" + staleNext + " \x1b[mQuit the editor, then run the", "\x1b[2m" + staleWait + " \x1b[mYour answers, asked in chat."} {
		if drawn := detailDrawn(stale, detailWide, detailHigh); !strings.Contains(drawn, want) {
			t.Errorf("the detail lacks %q:\n%q", want, drawn)
		}
	}
	// The goal has its note also where the recap names no step.
	next := did.StaleNext
	did.StaleNext = ""
	look.did["s1"] = did
	if text := strings.Join(detailLines(update(m, look), detailWide, detailHigh), "\n"); !strings.Contains(text, "  Goal      "+staleGoal+" Crafting") || strings.Contains(text, " "+nextLabel+" ") {
		t.Errorf("the detail of a session that went on after a recap with no step:\n%s", text)
	}
	// What a recap says has no note for all the board knows that it is up to date.
	did.Next, did.Stale = next, false
	look.did["s1"] = did
	if text := strings.Join(detailLines(update(m, look), detailWide, detailHigh), "\n"); strings.Contains(text, staleGoal) || strings.Contains(text, staleNext) || strings.Contains(text, staleWait) ||
		!strings.Contains(text, "  Next      Quit the editor, then run the plan.") {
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
// not. It wraps under itself, is cut off after maxDoingRows rows, and is as any text, in a turn
// of the session's own or outside of one, where its label is Done.
func TestDetailDoing(t *testing.T) {
	m := detailBoard(t)
	show := func(session sessions.OpenSession, steps ...claude.Step) model {
		t.Helper()
		look := detailLook()
		did := look.did["s2"]
		did.Steps = steps
		look.sessions["s2"], look.did["s2"] = session, did
		return detailOn(t, update(m, look), "A2")
	}
	doing := func(session sessions.OpenSession, steps ...claude.Step) []string {
		t.Helper()
		return under(detailLines(show(session, steps...), detailWide, detailHigh), doingLabel)
	}
	done := func(session sessions.OpenSession, steps ...claude.Step) []string {
		t.Helper()
		return under(detailLines(show(session, steps...), detailWide, detailHigh), doneLabel)
	}
	// inks reports whether the detail has a text as it is, and whether it has it in dim.
	inks := func(session sessions.OpenSession, text string, steps ...claude.Step) (plain, faint bool) {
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
	// A command that Claude said nothing of takes one row, cut at its end.
	if got := doing(working, claude.Step{Command: true, Text: strings.Repeat("knead --twice ", 20)}); len(got) != 1 || !strings.HasPrefix(got[0], "knead --twice") || !strings.HasSuffix(got[0], "...") {
		t.Errorf("a long command is %q", got)
	}
	said := claude.Step{Said: true, Text: "Kneading now."}
	if plain, faint := inks(working, "Weigh the flour", read, weigh, said); !plain || faint {
		t.Errorf("in a turn the step is plain: %v, dim: %v", plain, faint)
	}
	for name, session := range map[string]sessions.OpenSession{
		"an idle session":              {Label: working.Label, State: "idle"},
		"an unread session":            {Label: working.Label, State: "done"},
		"a session that failed":        {Label: working.Label, State: "error", Message: "API Error: 529"},
		"a session without a report":   {Label: working.Label},
		"a session whose workers work": {Label: working.Label, State: "working", Kind: onlyWorkers, Workers: atWork("proof the dough")},
	} {
		if got := done(session, read, weigh, said); !slices.Equal(got, []string{"Weigh the flour"}) {
			t.Errorf("%s has %q under %s", name, got, doneLabel)
		}
		if plain, faint := inks(session, "Weigh the flour", read, weigh, said); !plain || faint {
			t.Errorf("%s has its step plain: %v, dim: %v", name, plain, faint)
		}
		if got := done(session, claude.Step{Text: strings.Repeat(fold+" ", 12)}); len(got) != maxDoingRows || !strings.HasSuffix(got[maxDoingRows-1], "...") {
			t.Errorf("%s has a step of too many rows as %q", name, got)
		}
		// Without a step there is no label either.
		for _, steps := range [][]claude.Step{nil, {said}} {
			if detail := detailLines(show(session, steps...), detailWide, detailHigh); inOrder(detail, doneLabel) == "" {
				t.Errorf("%s with no step to show has the label %s:\n%s", name, doneLabel, strings.Join(detail, "\n"))
			}
		}
	}
}

// The label of the latest step is Doing while the session is in its turn, also while that step waits
// for the user, and Done once the turn is over. The detail never has both.
func TestDetailDoingOrDone(t *testing.T) {
	steps := []claude.Step{{Text: "Read recipe.md"}}
	said, asks := claude.Activity{Text: "It is up.", Steps: steps}, claude.Activity{Text: "Is it up?", Asks: true, Steps: steps}
	commit := said
	commit.Commit = claude.Commit{Title: "fix: Bake"}
	for name, tt := range map[string]struct {
		session sessions.OpenSession
		did     claude.Activity
		clear   bool
		want    string
	}{
		"at work":                        {sessions.OpenSession{State: "working"}, said, false, doingLabel},
		"at work, with workers":          {sessions.OpenSession{State: "working", Workers: atWork("knead")}, said, false, doingLabel},
		"asks for an approval":           {sessions.OpenSession{State: "blocked", Kind: "permission", Message: "approve Bash: ls"}, said, false, doingLabel},
		"asks for an approval, cleared":  {sessions.OpenSession{State: "blocked", Kind: "permission", Message: "approve Bash: ls"}, said, true, doingLabel},
		"asks in the middle of its turn": {sessions.OpenSession{State: "blocked", Kind: "question", Message: "answer: Which one?"}, said, false, doingLabel},
		"asks in its last message":       {sessions.OpenSession{State: "done"}, asks, false, doneLabel},
		"asked there, cleared":           {sessions.OpenSession{State: "done"}, asks, true, doneLabel},
		"unread":                         {sessions.OpenSession{State: "done"}, said, false, doneLabel},
		"idle":                           {sessions.OpenSession{State: "idle"}, said, false, doneLabel},
		"a commit ready":                 {sessions.OpenSession{State: "done"}, commit, false, doneLabel},
		"failed":                         {sessions.OpenSession{State: "error"}, said, false, doneLabel},
		"only its workers go on":         {sessions.OpenSession{State: "done", Workers: atWork("knead")}, said, false, doneLabel},
	} {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
			Sessions: func() (map[string]sessions.OpenSession, error) {
				return map[string]sessions.OpenSession{"s1": tt.session}, nil
			},
			Activity: func(string) claude.Activity { return tt.did },
		})
		m = update(update(m, m.loadSessions()()), tea.WindowSizeMsg{Width: 150, Height: 40})
		if tt.clear {
			if m = press(m, clearKey); !m.looked["s1"].cleared {
				t.Fatalf("%s: it is not cleared: %q", name, m.message)
			}
		}
		var got []string
		for _, line := range detailText(m) {
			if label, _, _ := strings.Cut(strings.TrimSpace(line), " "); label == doingLabel || label == doneLabel {
				got = append(got, label)
			}
		}
		if !slices.Equal(got, []string{tt.want}) {
			t.Errorf("%s: the step is under %q, want %q", name, got, tt.want)
		}
	}
}

// The buttons are right under the name and the state, with an empty row on both sides where there is
// room for those, and what the session asks is under them. An empty row is over the name too. In a low
// detail that one goes first, then the state and what it asks, and the name last.
func TestDetailButtonsAreApart(t *testing.T) {
	m := detailBoard(t)
	for _, workers := range []int{0, 1, 7} {
		for _, lines := range []int{0, 1, 40} {
			on := update(m, spareLook(workers, lines, 0))
			for height := 1; height <= 70; height++ {
				detail := detailLines(on, detailWide, height)
				at := on.drawDetail(detailWide, height).buttons
				want, isLow := map[int]int{1: 0, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 1, 8: 2}[height]
				if !isLow {
					want = 3
				}
				over := []string{"  Garden shed - P-001  B1", "  ! asks", ""}[:want]
				if height >= roomyDetail {
					over, want = slices.Insert(over, 0, ""), 4
				}
				asks := []string{"", "  Paint it green?", ""}
				if height == 3 {
					asks = asks[1:2]
				}
				if len(detail) != height || at != want || detail[at] != buttonsText || !slices.Equal(detail[:at], over) ||
					height > 2 && !slices.Equal(detail[at+1:min(height, at+1+len(asks))], asks[:min(len(asks), height-at-1)]) {
					t.Errorf("%d workers and %d lines, in %d rows, with the buttons at %d:\n%s", workers, lines, height, at, strings.Join(detail, "\n"))
				}
			}
		}
	}
}

// The state of a session has its model at its right, where those of its workers end too, with two spaces
// before it at least. Where they have no room the start goes first, and then the model.
func TestTheModelIsAtTheRightOfTheState(t *testing.T) { atOneMoment(t, modelsAtTheRight) }

func modelsAtTheRight(t *testing.T) {
	now := time.Now()
	const state, start = "* working  for 14 minutes", "   started 3d ago" // 25 and 17 columns
	of := func(name string) model {
		look := detailLook()
		look.sessions["s2"] = sessions.OpenSession{State: "working", Label: "A2 - P-002 Bread", Since: now.Add(-14 * time.Minute),
			Workers: []sessions.Worker{{Name: "bind", State: "working", Model: "Sonnet 5.6"}, {Name: "make watch", State: "working", Shell: true}}}
		look.did["s2"] = claude.Activity{Dir: "/code/bread", Branch: "main", Model: name, Started: now.Add(-3 * 24 * time.Hour)}
		return detailOn(t, update(detailBoard(t), look), "A2")
	}
	for _, tt := range []struct {
		model string
		width int
		want  string
	}{
		{"Opus 5.6", 60, state + start + strings.Repeat(" ", 10) + "opus 5.6"},
		{"Opus 5.6", 52, state + start + "  opus 5.6"},
		{"Opus 5.6", 51, state + strings.Repeat(" ", 18) + "opus 5.6"},
		{"Opus 5.6", 35, state + "  opus 5.6"},
		{"Opus 5.6", 34, state},
		{"", 60, state + start},
		{"", 42, state + start},
		{"", 41, state},
	} {
		lines := detailLines(of(tt.model), detailEdge+tt.width, detailHigh)
		if got := strings.TrimPrefix(lines[1], strings.Repeat(" ", detailEdge)); got != tt.want || ansi.StringWidth(got) > tt.width {
			t.Errorf("%q in %d columns: the line of the state is %q, want %q", tt.model, tt.width, got, tt.want)
		}
		if text := strings.Join(lines, "\n"); strings.Contains(text, "bread/") || strings.Contains(text, "@ main") {
			t.Errorf("the detail has the folder or the branch:\n%s", text)
		}
	}

	// One column ends all models, and a shell command is muted.
	m := update(of("Opus 5.6"), tea.BackgroundColorMsg{Color: color.Black})
	ends := map[int]bool{}
	for _, line := range detailLines(m, detailWide, detailHigh) {
		if strings.HasSuffix(line, "opus 5.6") || strings.HasSuffix(line, "sonnet 5.6") || strings.HasSuffix(line, shellNote) {
			ends[ansi.StringWidth(line)] = true
		}
	}
	if drawn := detailDrawn(m, detailWide, detailHigh); len(ends) != 1 || !strings.Contains(drawn, m.muted().Render(shellNote)) {
		t.Errorf("the models end in the columns %v, or %q is not muted:\n%q", ends, shellNote, drawn)
	}
}

// The empty row over the name takes nothing away: the lowest detail that has it shows all else that one
// a row lower does, for any session. Each of a board has it, or none does, also while the footer asks.
func TestTheEmptyRowOverTheName(t *testing.T) {
	m := update(detailBoard(t), placeLook())
	for _, on := range m.rows {
		m.chosen = key(on.target)
		with, without := detailLines(m, detailWide, roomyDetail), detailLines(m, detailWide, roomyDetail-1)
		if with[0] != "" || !slices.Equal(with[1:], without) {
			t.Errorf("%s: the detail reads:\n%s\nand a row lower:\n%s", on.id, strings.Join(with, "\n"), strings.Join(without, "\n"))
		}
	}

	// A click finds the buttons with the row and without it.
	for height, want := range map[int]int{39: 3, 40: 4} { // of the terminal, but for a row of its margin
		on := detailOn(t, update(detailBoard(t), tea.WindowSizeMsg{Width: 163, Height: height - 1}), "A10")
		at := slices.IndexFunc(panel(on), func(line string) bool { return strings.Contains(line, openButton) })
		x := on.listWidth() + ruleWidth + detailEdge + 1
		if got := on.detailKey(x, on.headerHeight()+want); at != want || got != openKey || on.detailKey(x, on.headerHeight()+want-1) != "" {
			t.Errorf("in %d rows the buttons are in row %d, want %d, and a click there is on %q", height, at, want, got)
		}
		asking := press(on, clearKey, closeKey)
		if asking.footerHeight() == on.footerHeight() {
			t.Fatalf("in %d rows the footer asks nothing: %q", height, asking.message)
		}
		if got := panel(asking); !strings.Contains(got[want], openButton) {
			t.Errorf("in %d rows the buttons move while the footer asks:\n%s", height, strings.Join(got, "\n"))
		}
	}
}

// A past step takes its rows before the workers and the message share the rest: at every
// height the buttons are in their place, and no message is there before each worker is named.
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
		rows, _ := saidText(t, detail)
		named, said = strings.Count(strings.Join(detail, "\n"), "crewmate: lane "), len(rows)
		if len(detail) != height || detail[buttonsRow(height)] != buttonsText || len(under(detail, doingLabel)) > maxDoingRows ||
			named < wasNamed && (said == 0 || wasSaid > 0) || said < wasSaid || named > 0 && said > 0 && said < saidRows || named < 7 && said > saidRows {
			t.Errorf("in %d rows %d workers are named over %d rows of the message:\n%s", height, named, said, strings.Join(detail, "\n"))
		}
	}
	if named != 7 || said != 40 {
		t.Errorf("in 70 rows %d of 7 workers are named, and %d of 40 lines are there", named, said)
	}
}

// The heading of the message is muted, and has at its right end how many lines come earlier, how
// many are below, and how long ago the message came. In a line too short for all, the age goes.
func TestDetailMessageHeading(t *testing.T) {
	ago := time.Now().Add(-5*time.Minute - time.Second)
	for name, tt := range map[string]struct {
		earlier int
		below   int
		at      time.Time
		width   int
		want    string
	}{
		"both":               {6, 0, ago, 40, saidHeading + "    6 earlier lines   5m ago"},
		"one line earlier":   {1, 0, ago, 40, saidHeading + "     1 earlier line   5m ago"},
		"none earlier":       {0, 0, ago, 40, saidHeading + strings.Repeat(" ", 22) + "5m ago"},
		"no age":             {6, 0, time.Time{}, 40, saidHeading + strings.Repeat(" ", 13) + "6 earlier lines"},
		"neither":            {0, 0, time.Time{}, 40, saidHeading + strings.Repeat(" ", 28)},
		"as much as fits":    {6, 0, ago, 38, saidHeading + "  6 earlier lines   5m ago"},
		"no room for an age": {6, 0, ago, 37, saidHeading + strings.Repeat(" ", 10) + "6 earlier lines"},
		"some below":         {6, 12, ago, 50, saidHeading + "    6 earlier lines, 12 below   5m ago"},
		"one of each":        {1, 1, ago, 50, saidHeading + "      1 earlier line, 1 below   5m ago"},
		"all of it below":    {0, 12, ago, 50, saidHeading + strings.Repeat(" ", 15) + "12 lines below   5m ago"},
		"one line below":     {0, 1, ago, 50, saidHeading + strings.Repeat(" ", 17) + "1 line below   5m ago"},
		"the counts alone":   {6, 12, ago, 47, saidHeading + strings.Repeat(" ", 10) + "6 earlier lines, 12 below"},
	} {
		drawn := row(tt.width, nil, (model{}).saidHead(tt.earlier, tt.below, tt.at, tt.width), nil)
		if got := ansi.Strip(drawn); got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
		for _, c := range screenCells(drawn)[0] {
			if c.text != " " && c.attributes != "2 " {
				t.Errorf("%s: %+v is not muted alone", name, c)
			}
		}
	}

	m := detailBoard(t)
	look := detailLook()
	session, did := look.sessions["s1"], look.did["s1"]
	session.Since, did.SaidAt = time.Now().Add(-3*time.Hour-time.Minute), time.Now().Add(-26*time.Hour)
	look.sessions["s1"], look.did["s1"] = session, did
	detail := detailLines(update(m, look), detailWide, detailHigh)
	if want := "  " + saidHeading + strings.Repeat(" ", detailWide-detailEdge-len(saidHeading+"1d ago")) + "1d ago"; !slices.Contains(detail, want) {
		t.Errorf("the detail lacks the line %q:\n%s", want, strings.Join(detail, "\n"))
	}
	// How long the session has waited is beside its state, and what it asks has no age of its own.
	if text := strings.Join(detail, "\n"); detail[1] != "  ! asks  for 3 hours" || strings.Count(text, "3 hours") != 1 {
		t.Errorf("how long the session has waited:\n%s", text)
	}
}
