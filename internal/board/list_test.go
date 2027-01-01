package board

import (
	"errors"
	"fmt"
	"image/color"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// The list has every open session, of a project or of none, group by group, and those of
// one time in the order of the tabs. The header counts each group once.
func TestListHasEveryOpenSessionInGroups(t *testing.T) {
	m, _ := listBoard(t)
	if got, want := tabs(m), "B1 C1 D1 A2 AA1 A10 A1 E1"; got != want {
		t.Errorf("rows %s, want %s", got, want)
	}
	out := listText(m)
	if got, want := viewsText(m), "SESSIONS 8  ! 3  * 2  + 1  o 1  \u2502  PROJECTS 4  ! 1  * 1  + 1  o 0"; got != want {
		t.Errorf("the header has %q, want %q", got, want)
	}
	at := 0
	for _, want := range []string{
		"NEEDS YOU 3", "Garden shed", "fence quote", "recipe book", "WORKING 2", "Bread", "seed list",
		"UNREAD 1", "Kiln", "IDLE 1", "tax forms", "UNKNOWN 1", "old notes",
	} {
		i := strings.Index(out[at:], want)
		if i < 0 {
			t.Fatalf("the list lacks %q after the rest:\n%s", want, out)
		}
		at += i + len(want)
	}
	if strings.Contains(out, "Bike") {
		t.Errorf("a project without an open session is in the list:\n%s", out)
	}

	// The projects count the same sessions, and their filter the cards that wait.
	if got, want := viewsText(press(m, viewKey)), "SESSIONS 8  ! 3  * 2  + 1  o 1  \u2502  PROJECTS 4  ! 1  * 1  + 1  o 0"; got != want {
		t.Errorf("the projects have %q, want %q", got, want)
	}
}

// A row is as high as its state calls for: two lines for one that needs the user, with an empty
// line on both sides, and one for any other.
func TestListRows(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	look.sessions["s10"] = sessions.OpenSession{Label: "F1 - choir notes", State: "done"}
	m = update(update(m, tea.WindowSizeMsg{Width: 130, Height: 40}), look)
	body := strings.Split(listText(m), "\n")[m.headerHeight():]
	want := []string{
		"NEEDS YOU 3",
		"\u2502 Garden shed B1", "\u2502 ! asks  Paint it green?", "",
		"\u2502 fence quote C1", "\u2502 x failed  API Error: 529", "",
		"\u2502 recipe book D1", "\u2502 $ commit ready  feat: Add the index", "",
		"WORKING 2",
		spinner[0] + " Bread A2",
		spinner[0] + " seed list  4 workers, 1 waits seeds/ @ main AA1", "",
		"UNREAD 2",
		"+ Kiln A10",
		"+ choir notes F1", "",
		"IDLE 1",
		"o tax forms A1", "",
		"UNKNOWN 1",
		"? old notes  no report E1",
	}
	columns := regexp.MustCompile(` {3,}`)
	for i, line := range want {
		if got := columns.ReplaceAllString(body[i], " "); got != line {
			t.Fatalf("line %d of the list is %q, want %q:\n%s", i, got, line, strings.Join(body, "\n"))
		}
	}

	// No row says the goal of its session, its step, its model or the number of its project: the
	// detail of the session does. Nor does one that needs nobody say its last message.
	for session, did := range look.did {
		did.Model = "Opus 5.6"
		look.did[session] = did
	}
	for _, said := range []string{"We're building the shed", "We filed the forms.", "Kneading now.", "The kiln is booked", "Read recipe.md", "opus 5.6", "P-001", "watch the tray", "count the seeds", "sort the packets"} {
		if out := listText(update(m, look)); strings.Contains(out, said) {
			t.Errorf("the list says %q:\n%s", said, out)
		}
	}
}

// An unread session has one line and its mark, whether its turn ended or the user marked it, selected
// or not, in every size and on either ground. The next one is on the line under it, and a click on a
// line selects the session that is there.
func TestAnUnreadRowIsOneLine(t *testing.T) {
	t.Parallel()
	m, _ := listBoard(t)
	look := listLook()
	look.sessions["s10"] = sessions.OpenSession{Label: "F1 - choir notes", State: "done"}
	m = press(update(m, look), "G", "k")
	if m = press(m, clearKey); chosenTab(m) != "A1" || tabs(m) != "B1 C1 D1 A2 AA1 A1 A10 F1 E1" {
		t.Fatalf("after marking the tax forms: %s selected of %s", chosenTab(m), tabs(m))
	}
	for _, ground := range []color.Color{color.Black, color.White} {
		m := update(m, tea.BackgroundColorMsg{Color: ground})
		r, g, b, _ := m.deepGround().RGBA()
		filled := groundOf(color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff})
		for _, width := range []int{36, 100, 200} {
			for _, height := range []int{12, 24, 40} {
				m := update(m, tea.WindowSizeMsg{Width: width, Height: height})
				for picked := range m.rows {
					m.choose(picked)
					text, cells := strings.Split(listText(m), "\n"), screenCells(m.render())
					seen, last := 0, 0 // how many unread rows show, and the line of the latest
					for y := range text {
						i, _ := m.rowAt(1, y)
						if i < 0 || m.rows[i].state != stateUnread {
							continue
						}
						if seen++; seen > 1 && y != last+1 {
							t.Errorf("%dx%d: line %d has an unread row, and the one before is on line %d:\n%s", width, height, y, last, strings.Join(text, "\n"))
						}
						last = y
						if want := "+ " + m.rows[i].called() + " "; !strings.HasPrefix(text[y]+" ", want) || cells[y][0].ink != inkOf(m.strong(green)) {
							t.Errorf("%dx%d on %v: line %d is %q in %q, want %q in green", width, height, ground, y, text[y], cells[y][0].ink, want)
						}
						if isFilled := cells[y][0].ground == filled; isFilled != (i == picked) {
							t.Errorf("%dx%d on %v: line %d has row %d, filled: %v, with row %d selected", width, height, ground, y, i, isFilled, picked)
						}
						clicked := update(m, tea.MouseClickMsg{X: 1, Y: y, Button: tea.MouseLeft})
						if clicked.row() != i {
							t.Errorf("%dx%d: a click on line %d selects row %d, want %d", width, height, y, clicked.row(), i)
						}
					}
					if m.rows[picked].state == stateUnread && seen == 0 || height == 40 && seen != 3 {
						t.Errorf("%dx%d: with row %d selected %d unread rows show:\n%s", width, height, picked, seen, strings.Join(text, "\n"))
					}
				}
			}
		}
	}
}

// A row counts the workers of its session, idle ones too, and shows in yellow how many wait.
// Shell commands are counted beside an agent. Alone they are
// where the session is at work for them, see TestLoneShellsShowWhereTheyKeepASessionAtWork.
func TestListRowCountsWorkers(t *testing.T) {
	m, _ := listBoard(t)
	waits, idle := sessions.Worker{Name: "w", State: "blocked"}, sessions.Worker{Name: "r", State: "idle"}
	shell, asks := sessions.Worker{Name: "s", State: "working", Shell: true}, sessions.Worker{Name: "q", State: "blocked", Shell: true}
	for name, tt := range map[string]struct {
		workers     []sessions.Worker
		want, short string
	}{
		"none":                      {nil, "", ""},
		"one":                       {atWork("a"), "~  1 worker~", "~  1 worker~"},
		"five":                      {atWork("a", "b", "c", "d", "e"), "~  5 workers~", "~  5 workers~"},
		"one that waits":            {[]sessions.Worker{waits}, "~  1 worker, ~1 waits", "  1 waits"},
		"two that wait":             {[]sessions.Worker{waits, waits}, "~  2 workers, ~2 wait", "  2 wait"},
		"some of each":              {append(atWork("a", "b"), waits, idle), "~  4 workers, ~1 waits", "  1 waits"},
		"one that is idle":          {[]sessions.Worker{idle}, "~  1 worker~", "~  1 worker~"},
		"two that are idle":         {[]sessions.Worker{idle, idle}, "~  2 workers~", "~  2 workers~"},
		"a shell alone":             {[]sessions.Worker{shell}, "", ""},
		"a shell that waits, alone": {[]sessions.Worker{asks}, "", ""},
		"a shell beside an agent":   {append(atWork("a"), shell), "~  2 workers~", "~  2 workers~"},
		"a shell and an idle agent": {[]sessions.Worker{shell, idle}, "~  2 workers~", "~  2 workers~"},
	} {
		for _, state := range []string{"idle", "working", "blocked", "done", ""} {
			read := func(short bool) string {
				var text string
				for _, s := range m.beside(newSession("s1", sessions.OpenSession{State: state, Workers: tt.workers}, claude.Activity{}), short) {
					if text += marked([]span{s}); strings.Contains(s.text, "wait") != (s.style.GetForeground() == m.strong(yellow)) {
						t.Errorf("%s: %q is in %v", name, s.text, s.style.GetForeground())
					}
				}
				return text
			}
			if got, short := read(false), read(true); got != tt.want || short != tt.short {
				t.Errorf("%s of a session that is %q: got %q and in short %q, want %q and %q", name, state, got, short, tt.want, tt.short)
			}
		}
	}
	// In a list too narrow for the count beside the name it is that of the waiting ones alone.
	for _, s := range m.rows {
		if s.id == "s6" {
			if got := ansi.Strip(m.rowLines(s, 36, m.widths(36), false)[0]); !strings.HasPrefix(got, spinner[0]+" seed list  1 waits   ") {
				t.Errorf("the row of the seed list in 36 columns: %q", got)
			}
		}
	}
}

// What a session asks is without the marks of Markdown, on the list as on a card, and so is what it
// said last on a card. The marks of a command or a name are its own, and they stay.
func TestPreviewsHaveNoMarkdown(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	for session, tt := range map[string]struct{ message, text string }{
		"s1": {"answer: ## Paint **both** `doors` of [the shed](https://shed.example/plan)?", "Paint both doors"},
		"s4": {"", "- **The kiln** is `hot`, see [the log](kiln_log.md) for bake_all_day."},
	} {
		open, did := look.sessions[session], look.did[session]
		open.Message, did.Text = tt.message, claude.Plain(tt.text)
		look.sessions[session], look.did[session] = open, did
	}
	command := look.sessions["s8"]
	command.State, command.Kind, command.Message = "blocked", "permission", "approve Bash: grep -v '^# ' **/*.md `which_file`"
	look.sessions["s8"] = command
	m = update(m, look)
	cards := ansi.Strip(onProjects(update(m, tea.WindowSizeMsg{Width: 300, Height: 40})).render())
	for _, want := range []string{"Paint both doors of the shed?", "The kiln is hot, see the log for bake_all_day."} {
		if !strings.Contains(cards, want) {
			t.Errorf("the cards have no line %q:\n%s", want, cards)
		}
	}
	if want, list := "! asks  Paint both doors of the shed?", listText(update(m, tea.WindowSizeMsg{Width: 169, Height: 40})); !strings.Contains(list, want) || strings.Contains(list, "The kiln is hot") {
		t.Errorf("the list has no line %q, or has what an unread session said:\n%s", want, list)
	}
	if want := "! asks  " + command.Message; !strings.Contains(listText(m), want) {
		t.Errorf("the list has no line %q:\n%s", want, listText(m))
	}
}

// The name of a project's session is bold and every other name is in the usual weight, whatever its
// session does, and so is all other text of the list.
// A color shows a state, and only the selected row has a ground, which is behind its stripe too. A
// stripe is a thin line in the first column, on both lines of a row that needs the user.
func TestListHasOneColorAndOneGround(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	for session, did := range look.did {
		did.Model, did.Dir, did.Branch = "Opus 5.6", "/code/"+session, "main"
		look.did[session] = did
	}
	m = update(update(m, look), tea.WindowSizeMsg{Width: 130, Height: 40})
	// One that was cleared is unread too.
	cleared := withCleared(m, "s4").rows[slices.IndexFunc(m.rows, func(s session) bool { return s.id == "s4" })]
	if cleared.state != stateUnread || !cleared.cleared {
		t.Fatalf("s4 is %q, cleared %v", cleared.state, cleared.cleared)
	}
	m.rows = append(m.rows, cleared)
	inks := map[string]string{} // of the names, to see that each was there
	for _, ground := range []color.Color{color.Black, color.White} {
		m := update(m, tea.BackgroundColorMsg{Color: ground})
		muted := inkOf(m.strong(slate))
		for i, s := range m.rows {
			for _, picked := range []bool{false, true} {
				lines := m.rowLines(s, 75, m.widths(75), picked)
				hue := inkOf(m.strong(s.state.wordHue()))
				for y, cells := range screenCells(strings.Join(lines, "\n")) {
					for x, c := range cells {
						isName := y == 0 && x >= cardEdge && x < cardEdge+len(s.called())
						stripe := x == 0 && s.state.needsYou()
						want := ""
						if r, g, b, _ := m.deepGround().RGBA(); picked {
							want = groundOf(color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff})
						}
						if c.ground != want {
							t.Fatalf("on %v, row %d, selected %v: %+v at %d of line %d, want the ground %q", ground, i, picked, c, x, y, want)
						}
						if stripe != (c.text == "\u2502") || stripe && c.ink != inkOf(m.strong(s.state.traits().hue)) {
							t.Fatalf("on %v, row %d, selected %v: %+v at %d of line %d, want a stripe there: %v", ground, i, picked, c, x, y, stripe)
						}
						if c.text == " " || stripe {
							continue
						}
						if isBold := strings.HasPrefix(c.attributes, "1 "); isBold != (isName && !isNoProject(s.project)) {
							t.Fatalf("on %v, row %d: %+v at %d of line %d is bold: %v", ground, i, c, x, y, isBold)
						}
						isState := x == 0 || y == 1 && s.state.needsYou() && x < cardEdge+len(s.state.traits().mark+" "+s.state.traits().word)
						waits := s.waiting > 0 && y == 0 && c.ink == inkOf(m.strong(yellow))
						if c.ink != "" && c.ink != muted && !waits && (!isState || c.ink != hue) {
							t.Fatalf("on %v, row %d: %+v at %d of line %d has a color of its own", ground, i, c, x, y)
						}
						if isName {
							inks[s.id] = c.ink
						}
					}
				}
			}
		}
	}
	for id, ink := range inks {
		if ink != "" {
			t.Errorf("the name of %s is in %q", id, ink)
		}
	}
}

// The name, the folder and the tab each start at one column on every row, and the times end at one.
// The folders are at the middle of a row or before it. In a narrow list they move to the left, then
// they are cut, then they go, and then the tabs do. The names are cut to minNameWidth at most, and
// the times stay.
func TestListRowColumns(t *testing.T) { atOneMoment(t, listRowColumns) }

func listRowColumns(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	now := time.Now()
	for session, since := range map[string]time.Duration{"s5": 5 * time.Minute, "s2": 14 * time.Hour, "s6": 40 * time.Second} {
		open := look.sessions[session]
		open.Since = now.Add(-since)
		look.sessions[session] = open
	}
	look.sessions["s3"] = sessions.OpenSession{Label: "F1 - a long name of a session that runs on", State: "idle", Since: now.Add(-3 * 24 * time.Hour)}
	look.did["s5"] = claude.Activity{Goal: "We filed the forms.", Dir: "/home/taxes", Branch: "2026"}
	look.did["s3"] = claude.Activity{Dir: "/home/taxes", Branch: "2026"}
	m = update(m, look)
	rowOf := func(session string, width int) string {
		t.Helper()
		for _, s := range m.rows {
			if s.id == session {
				lines := m.rowLines(s, width, m.widths(width), false)
				if got := lipgloss.Width(lines[0]); got != width {
					t.Errorf("the row of %s is %d columns wide, want %d", session, got, width)
				}
				return ansi.Strip(lines[0])
			}
		}
		t.Fatalf("no row of %s", session)
		return ""
	}
	for width, want := range map[int]map[string]string{
		100: {
			"s3": "o a long name of a session that runs on           taxes/ @ 2026                          F1      3d ",
			"s5": "o tax forms                                       taxes/ @ 2026                          A1      5m ",
			"s6": spinner[0] + " seed list  4 workers, 1 waits                   seeds/ @ main                          AA1    40s ",
			"s9": "? old notes  no report                                                                   E1         ",
		},
		// The widest folder just fits, and the longest name is cut.
		60: {
			"s3": "o a long name of a session th...  taxes/ @ 2026  F1      3d ",
			"s2": spinner[0] + " Bread                                          A2     14h ",
		},
		54: {"s3": "o a long name of a session...  taxes/ ...  F1      3d "},
		53: {"s3": "o a long name of a session that runs on   F1      3d "},
		40: {"s3": "o a long name of a sessi...  F1      3d ", "s9": "? old notes  no report       E1         "},
		31: {"s3": "o a long name o...  F1      3d "},
		30: {"s3": "o a long name of a ...     3d "},
	} {
		for session, want := range want {
			if got := rowOf(session, width); got != want {
				t.Errorf("the row of %s in %d columns:\n%q\nwant:\n%q", session, width, got, want)
			}
		}
	}
	// At every width each column has one place on all the rows, and nothing touches what is beside it.
	for width := 26; width <= 160; width++ {
		cols := m.widths(width)
		for _, s := range m.rows {
			cells := []rune(ansi.Strip(m.rowLines(s, width, cols, false)[0]))
			for what, at := range map[string]int{"folder": cols.place, "tab": cols.tab} {
				text := map[string]string{"folder": s.location(s.title), "tab": s.tab}[what]
				if at > 0 && text != "" && (string(cells[at-2:at]) != "  " || cells[at] != []rune(text)[0]) {
					t.Errorf("in %d columns the %s of %s is not at %d: %q", width, what, s.id, at, string(cells))
				}
			}
			if name := []rune(s.called()); !strings.HasPrefix(string(cells[cardEdge:]), string(name[:min(len(name), minNameWidth-3)])) {
				t.Errorf("in %d columns the name of %s is cut too much: %q", width, s.id, string(cells))
			}
			if since := "3d "; s.id == "s3" && !strings.HasSuffix(string(cells), "  "+since) {
				t.Errorf("in %d columns the row lacks its time: %q", width, string(cells))
			}
		}
		if wider := m.widths(width + 1); cols.place > 0 && wider.place == 0 || cols.tab > 0 && wider.tab == 0 || cols.place > 0 && cols.tab == 0 {
			t.Errorf("in %d columns the list has %+v, and in one more %+v", width, cols, wider)
		}
	}
}

// A worker that waits on a prompt of its own is on the row of its session whatever the session
// does itself, and leaves the session in its group: it is not the session that asks.
func TestListTellsOfAWorkerThatWaits(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	for session, workers := range map[string][]sessions.Worker{
		"s4": {{Name: "glaze", State: "blocked", Note: "approve Bash: kiln on"}},                               // unread
		"s5": {{Name: "sort the receipts", State: "blocked"}, {Name: "scan", State: "blocked"}},                // idle
		"s9": {{Name: "ocr", State: "idle"}},                                                                   // no report
		"s1": {{Name: "measure", State: "blocked", Note: "approve Bash: tape"}, {Name: "x", State: "working"}}, // needs you
	} {
		open := look.sessions[session]
		open.Workers = workers
		look.sessions[session] = open
	}
	m = update(m, look)
	if got, want := tabs(m), "B1 C1 D1 A2 AA1 A10 A1 E1"; got != want {
		t.Errorf("rows %s, want %s: a worker that waits moved its session", got, want)
	}
	if counts := "SESSIONS 8  ! 3  * 2  + 1  o 1  "; !strings.HasPrefix(viewsText(m), counts) {
		t.Errorf("the header lacks %q:\n%s", counts, ansi.Strip(m.render()))
	}
	out := listText(m)
	lines := strings.Split(out, "\n")
	for name, want := range map[string]string{
		"Kiln":        "  1 worker, 1 waits  ",
		"tax forms":   "  2 workers, 2 wait  ",
		"Garden shed": "  2 workers, 1 waits  ",
		"old notes":   "  1 worker  no report  ",
	} {
		at := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, name) })
		if at < 0 {
			t.Fatalf("no row of %s:\n%s", name, out)
		}
		if _, row, _ := strings.Cut(lines[at], " "); !strings.HasPrefix(row, name+want) {
			t.Errorf("the row of %s is %q, want %q after the name", name, lines[at], want)
		}
	}
	for _, name := range []string{"glaze", "kiln on", "sort the receipts", "ocr", "measure"} {
		if strings.Contains(out, name) {
			t.Errorf("the list names %q:\n%s", name, out)
		}
	}
}

func TestListKeys(t *testing.T) {
	m, opened := listBoard(t)
	filter := m.filter
	for _, tt := range []struct{ keys, want string }{
		{"g", "B1"}, {"j", "C1"}, {"down", "D1"}, {"k", "C1"}, {"G", "E1"}, {"j", "E1"}, {"up", "A1"}, {"g k", "B1"},
		// tab goes to the next group, and on from the last one to the first.
		{"tab", "A2"}, {"j tab", "A10"}, {"tab", "A1"}, {"tab", "E1"}, {"tab", "B1"}, {"shift+tab", "E1"}, {"shift+tab", "A1"},
		// n goes to the next session that needs the user, and on from the last one to the first.
		{"n", "B1"}, {"n", "C1"}, {"n", "D1"}, {"n", "B1"},
		// The keys of the columns do nothing here.
		{"l", "B1"}, {"h", "B1"}, {"right", "B1"},
	} {
		m = press(m, strings.Fields(tt.keys)...)
		if got := chosenTab(m); got != tt.want {
			t.Errorf("after %s the selected row is %s, want %s", tt.keys, got, tt.want)
		}
	}
	if m.filter != filter || m.view != sessionsView {
		t.Errorf("the keys of the list left filter %d and view %d", m.filter, m.view)
	}
	for _, key := range []string{"H", "L", "shift+left"} {
		before := tabs(m)
		if m = press(m, key); !strings.Contains(m.message, "only projects move") || tabs(m) != before || chosenTab(m) != "B1" {
			t.Errorf("%s: the board says %q, with rows %s", key, m.message, tabs(m))
		}
	}

	for _, want := range []string{"P-001 Garden shed", "C1 - fence quote"} {
		next, cmd := m.press("enter")
		if cmd == nil {
			t.Fatalf("enter does nothing on %s", want)
		}
		m = press(update(next, cmd()), "j")
		if got := (*opened)[len(*opened)-1]; got != want {
			t.Errorf("enter opened %s, want %s", got, want)
		}
	}
	// R starts the project of a session fresh, from its row as from its card.
	fresh, cmd := press(withCheckpoints(m), "g").press("R")
	if cmd == nil {
		t.Fatal("R does nothing on the session of a project")
	}
	if m = update(fresh, cmd()); (*opened)[len(*opened)-1] != "P-001 Garden shed, fresh" {
		t.Errorf("R opened %s, want P-001 Garden shed, fresh", (*opened)[len(*opened)-1])
	}
	m = press(m, "G", "R")
	if !strings.Contains(m.message, "only a project can start fresh") {
		t.Errorf("R on a session of no project: the board says %q", m.message)
	}
	if line := helpLine(m); !strings.HasSuffix(line, "   tab group   p projects   q quit   ? keys") || !strings.Contains(line, "n needs you") {
		t.Errorf("the help line of the list: %q", line)
	}
}

// A session that changes state goes to its group, and stays the selected one there. So does
// one that the user clears. A session that closes leaves the selection where it was.
func TestListSelectionFollowsItsSession(t *testing.T) {
	m, _ := listBoard(t)
	m = press(m, "j") // the fence quote
	look := listLook()
	failed := look.sessions["s7"]
	failed.State, failed.Message = "working", ""
	look.sessions["s7"] = failed
	if m = update(m, look); chosenTab(m) != "C1" || tabs(m) != "B1 D1 A2 C1 AA1 A10 A1 E1" {
		t.Errorf("after its session went back to work: selected %s of %s", chosenTab(m), tabs(m))
	}

	m = press(m, "g", clearKey)
	if chosenTab(m) != "B1" || tabs(m) != "D1 A2 C1 AA1 A10 A1 B1 E1" {
		t.Errorf("after clearing: selected %s of %s, and the board says %q", chosenTab(m), tabs(m), m.message)
	}
	out := ansi.Strip(m.render())
	for _, want := range []string{"SESSIONS 8  ! 1  * 3  + 1  o 2  ", "o Garden shed  " + clearedNote + "  ", clearKey + " needs you again"} {
		if !strings.Contains(viewsText(m)+out, want) {
			t.Errorf("the list lacks %q after clearing:\n%s", want, out)
		}
	}
	// A cleared row is one line: its name, and after it the one word that says so, in dim.
	// What it asks is in the detail, under its label, and no longer on the row.
	rows := strings.Split(listText(m), "\n")
	at := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, "Garden shed") })
	if at < 0 || !strings.HasPrefix(rows[at], "o Garden shed  "+clearedNote) || strings.TrimSpace(rows[at+1]) != "" {
		t.Errorf("the cleared row and the one under it are:\n%s", strings.Join(rows[max(at, 0):], "\n"))
	}
	if list := strings.Join(rows[m.headerHeight():m.headerHeight()+m.bodyHeight()], "\n"); strings.Contains(list, "Paint it green?") || strings.Count(list, clearedNote) != 1 {
		t.Errorf("the list has what the cleared session asks, or says %q more than once:\n%s", clearedNote, list)
	}
	if detail := detailText(m); !slices.Contains(detail, "  "+clearedLabel+"     "+clearedMark+" Paint it green?") {
		t.Errorf("the detail of the cleared session lacks what it asked:\n%s", strings.Join(detail, "\n"))
	}
	if drawn := press(m, "j").render(); !strings.Contains(drawn, dim.Render("  "+clearedNote)) {
		t.Errorf("the word of a cleared row is not in dim:\n%q", drawn)
	}
	// The word is there whole wherever the row has room for a name beside it, and is cut at the end
	// of a row that has not.
	shed, _ := m.chosenRow()
	for width := 34; width <= 120; width++ {
		lines := m.rowLines(shed, width, m.widths(width), false)
		if text := ansi.Strip(lines[0]); len(lines) != 1 || lipgloss.Width(lines[0]) != width || !strings.HasPrefix(text, "o Garden shed  "+clearedNote+"  ") {
			t.Fatalf("in %d columns the cleared row has %d lines, the first %d wide:\n%s", width, len(lines), lipgloss.Width(lines[0]), text)
		}
	}
	// A name that the columns cut keeps the word: it is cut further, and the row keeps its columns.
	forms := look.sessions["s5"]
	forms.Label += " for the year and all of the receipts"
	look.sessions["s5"] = forms
	look.did["s5"] = claude.Activity{Dir: "/code/taxes", Branch: "main"}
	long := withCleared(update(m, look), "s5")
	for _, s := range long.rows {
		if s.id != "s5" {
			continue
		}
		for width := 50; width <= 90; width++ {
			if text := ansi.Strip(long.rowLines(s, width, long.widths(width), false)[0]); !strings.Contains(text, "  "+clearedNote+"  ") || strings.Contains(text, "...") != (width < 82) {
				t.Errorf("in %d columns the cleared row of a long name is\n%q", width, text)
			}
		}
		// A session that waits again has no word, and its row keeps no room for one.
		again := s
		again.state = stateAsks
		bare := again
		bare.cleared = false
		cols := long.widths(57)
		if with, without := long.rowLines(again, 57, cols, false), long.rowLines(bare, 57, cols, false); !slices.Equal(with, without) || !strings.Contains(with[0], "taxes/ @ main") {
			t.Errorf("a row that waits again, cleared before and not:\n%q\n%q", with, without)
		}
	}
	// A cleared session that was seen since is among the idle ones, with the word as well.
	seen := withCleared(m, "s5")
	for _, s := range seen.rows {
		if strings.Contains(s.label, "tax forms") {
			lines := seen.rowLines(s, 87, seen.widths(87), false)
			if text := ansi.Strip(lines[0]); len(lines) != 1 || !strings.HasPrefix(text, "o tax forms  "+clearedNote+"  ") {
				t.Errorf("the row of an idle session that was cleared has %d lines:\n%q", len(lines), text)
			}
		}
	}
	if m = press(m, clearKey); chosenTab(m) != "B1" || tabs(m) != "B1 D1 A2 C1 AA1 A10 A1 E1" {
		t.Errorf("after taking that back: selected %s of %s", chosenTab(m), tabs(m))
	}
	if m = press(m, "G", clearKey); !strings.Contains(m.message, "E1 - old notes gives no report") {
		t.Errorf("c on a session that has no report: the board says %q", m.message)
	}

	m = press(m, "g", "j") // the recipe book
	delete(look.sessions, "s8")
	if m = update(m, look); chosenTab(m) != "A2" || tabs(m) != "B1 A2 C1 AA1 A10 A1 E1" {
		t.Errorf("after its session closed: selected %s of %s", chosenTab(m), tabs(m))
	}
	m = press(m, "G")
	delete(look.sessions, "s9")
	if m = update(m, look); chosenTab(m) != "A1" {
		t.Errorf("after the last session closed: selected %s", chosenTab(m))
	}
	if m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{}}); m.selected() != nil ||
		!strings.Contains(ansi.Strip(m.render()), "no session is open; "+viewKey+" shows the projects") {
		t.Errorf("with no session open the list reads:\n%s", ansi.Strip(m.render()))
	}
	if next, cmd := m.press("enter"); cmd != nil || next.message != "" {
		t.Errorf("enter on an empty list does something, and the board says %q", next.message)
	}
}

// Within a group the rows go by the time that their ages count from, the latest first, so
// the ages grow down a group. Tabs order the rows of one time, and a session that has no
// time comes after those that have one. The groups keep their order, and the selected
// session stays selected wherever it goes.
func TestListOrdersAGroupByTime(t *testing.T) {
	m, _ := listBoard(t)
	m = update(m, tea.WindowSizeMsg{Width: 130, Height: 60})
	now := time.Now()
	look := listLook()
	for tab, name := range map[string]string{"J1": "plant list", "K1": "bike parts", "L1": "choir notes", "M1": "spare keys", "O1": "soup stock"} {
		look.sessions["of "+tab] = sessions.OpenSession{Label: tab + " - " + name, State: "idle"}
	}
	// set has each session in its state for so long, and ten seconds more: an age that is
	// read later says the same.
	set := func(times map[string]time.Duration) {
		for session, d := range times {
			open := look.sessions[session]
			open.Since = now.Add(-d - 10*time.Second)
			look.sessions[session] = open
		}
	}
	const day = 24 * time.Hour
	set(map[string]time.Duration{
		"s1": 2 * time.Hour, "s7": 5 * time.Minute, "s8": 3 * day, // B1, C1 and D1 need the user
		"s4": 9 * time.Minute,                    // A10 is unread
		"s2": 6 * time.Minute, "s6": time.Minute, // A2 and AA1 work
		"s5": 2 * day, "of J1": 4 * time.Hour, "of K1": 2 * day, "of L1": 22 * time.Hour, "of O1": 2 * time.Minute, // at rest
	})
	m = update(m, look)
	if got, want := tabs(m), "C1 B1 D1 AA1 A2 A10 O1 J1 L1 A1 K1 M1 E1"; got != want || chosenTab(m) != "B1" {
		t.Errorf("rows %s with %s selected, want %s with B1", got, chosenTab(m), want)
	}
	// Each row ends with its age, so the ages of a group read from the least to the most.
	lines := strings.Split(listText(m), "\n")
	for tab, age := range map[string]string{
		"C1": "5m", "B1": "2h", "D1": "3d", "A10": "9m", "AA1": "1m", "A2": "6m", "O1": "2m", "J1": "4h", "L1": "22h", "A1": "2d", "K1": "2d",
	} {
		if !slices.ContainsFunc(lines, func(line string) bool {
			return regexp.MustCompile(" " + tab + " +" + age + "$").MatchString(line)
		}) {
			t.Errorf("no row of %s that ends with %s:\n%s", tab, age, listText(m))
		}
	}

	// Sessions at work go by the time that their rows show, which is that of the latest message
	// of the user, whichever took a step last.
	look.did["s6"] = claude.Activity{Sent: now.Add(-3*time.Hour - 10*time.Second)}
	if m = update(m, look); tabs(m) != "C1 B1 D1 A2 AA1 A10 O1 J1 L1 A1 K1 M1 E1" || !regexp.MustCompile(`(?m) AA1 +3h$`).MatchString(listText(m)) {
		t.Errorf("with a message of three hours ago to AA1, rows %s:\n%s", tabs(m), listText(m))
	}
	delete(look.did, "s6")

	// A session that reports goes to the top of its group, and stays selected there.
	for range m.rows {
		if chosenTab(m) != "L1" {
			m = press(m, "j")
		}
	}
	set(map[string]time.Duration{"of L1": 0})
	if m = update(m, look); chosenTab(m) != "L1" || tabs(m) != "C1 B1 D1 AA1 A2 A10 L1 O1 J1 A1 K1 M1 E1" {
		t.Errorf("after its session reported: selected %s of %s", chosenTab(m), tabs(m))
	}
	// So does one that others go past.
	set(map[string]time.Duration{"of M1": 0, "of K1": 0})
	if m = update(m, look); chosenTab(m) != "L1" || tabs(m) != "C1 B1 D1 AA1 A2 A10 K1 L1 M1 O1 J1 A1 E1" {
		t.Errorf("after two more reported at that time: selected %s of %s", chosenTab(m), tabs(m))
	}
}

// A list too long for the screen scrolls with the selection. A line above the rows and one
// below count those that do not show, and how many of them need the user.
func TestListScrolls(t *testing.T) {
	m, _ := listBoard(t)
	m = update(m, tea.WindowSizeMsg{Width: 100, Height: 16})
	// fold returns those lines, and the first of the list.
	fold := func(m model) (above, below, first string) {
		lines := strings.Split(unbarred(ansi.Strip(m.render())), "\n")
		body := lines[m.headerHeight() : m.headerHeight()+m.bodyHeight()]
		for i := len(body) - 1; i > 0; i-- {
			if strings.Contains(body[i], " more below") {
				below = strings.TrimSpace(body[i])
			}
		}
		if first = strings.TrimSpace(body[0]); strings.Contains(first, " more above") {
			above = first
		}
		return above, below, first
	}
	_, from, to := m.onScreen()
	if from != 0 || to >= len(m.rows) || to < 3 {
		t.Fatalf("rows %d to %d of %d show", from, to, len(m.rows))
	}
	// With no row above, the list starts with the heading of its first group.
	if above, below, first := fold(m); above != "" || below != fmt.Sprintf("%d more below", len(m.rows)-to) || first != "NEEDS YOU 3" {
		t.Errorf("at the top the list has %q above and %q below, and starts with %q", above, below, first)
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if got, want := closer(lines[0]), "SESSIONS 8  ! 3  * 2  + 1  o 1  \u2502  PROJECTS 4  ! 1  * 1  + 1  o 0"; got != want {
		t.Errorf("the one line of a short header is %q, want %q", got, want)
	}

	m = press(m, "G")
	_, from, to = m.onScreen()
	if to != len(m.rows) || from < 3 || chosenTab(m) != "E1" {
		t.Fatalf("at the end rows %d to %d of %d show, selected %s", from, to, len(m.rows), chosenTab(m))
	}
	if above, below, first := fold(m); above != fmt.Sprintf("%d more above, 3 need you", from) || below != "" || first != above {
		t.Errorf("at the end the list has %q above and %q below, and starts with %q", above, below, first)
	}
	// One of the three is above still.
	m.top = 1
	_, from, _ = m.listing(m.listWidth(), m.bodyHeight(), -1)
	if got := ansi.Strip(m.foldLine(0, from, "above")); from != 1 || got != "1 more above, 1 needs you" {
		t.Errorf("with %d rows above, the line reads %q", from, got)
	}

	// The wheel moves the rows, and the selection only when its row leaves the screen.
	m = press(m, "g")
	wheel := tea.MouseWheelMsg{X: 5, Y: m.headerHeight() + 2, Button: tea.MouseWheelDown}
	if m = update(m, wheel); m.top != 1 || chosenTab(m) != "C1" {
		t.Errorf("the wheel left the top row at %d and %s selected", m.top, chosenTab(m))
	}
	wheel.Button = tea.MouseWheelUp
	if m = update(m, wheel); m.top != 0 || chosenTab(m) != "C1" {
		t.Errorf("the wheel back left the top row at %d and %s selected", m.top, chosenTab(m))
	}
	// A click on the line that counts the rows below shows them.
	y := slices.IndexFunc(strings.Split(ansi.Strip(m.render()), "\n"), func(line string) bool { return strings.Contains(line, " more below") })
	if y < 0 {
		t.Fatal("no line counts the rows below")
	}
	if m = update(m, tea.MouseClickMsg{X: 5, Y: y, Button: tea.MouseLeft}); m.top == 0 {
		t.Errorf("a click on %q does not scroll", strings.Split(ansi.Strip(m.render()), "\n")[y])
	}
}

// A click selects a row, wherever on its lines it lands, and a second one opens it.
func TestListClicks(t *testing.T) {
	m, opened := listBoard(t)
	at := func(m model, text string) (x, y int) {
		t.Helper()
		for y, line := range strings.Split(listText(m), "\n") {
			if x := strings.Index(line, text); x >= 0 {
				return x, y
			}
		}
		t.Fatalf("no %q on the board", text)
		return 0, 0
	}
	click := func(m model, x, y int) (model, tea.Cmd) {
		press := tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
		next, cmd := update(m, press).Update(tea.MouseReleaseMsg(press))
		return next.(model), cmd
	}
	x, y := at(m, "API Error: 529")
	m, cmd := click(m, x, y)
	if chosenTab(m) != "C1" || cmd != nil {
		t.Fatalf("a click on what the fence quote says selected %s", chosenTab(m))
	}
	if m, cmd = click(m, x, y-1); cmd == nil {
		t.Fatal("a second click on the fence quote does not open it")
	}
	if m = update(m, cmd()); !slices.Equal(*opened, []string{"C1 - fence quote"}) {
		t.Errorf("the click opened %v", *opened)
	}
	// A heading is no row, and a drag moves nothing.
	x, y = at(m, "WORKING 2")
	if m, cmd = click(m, x, y); chosenTab(m) != "C1" || cmd != nil {
		t.Errorf("a click on a heading selected %s", chosenTab(m))
	}
	x, y = at(m, "tax forms")
	m = update(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m = update(m, tea.MouseMotionMsg{X: x + 40, Y: y - 6, Button: tea.MouseLeft})
	if m = update(m, tea.MouseReleaseMsg{X: x + 40, Y: y - 6, Button: tea.MouseLeft}); chosenTab(m) != "A1" || tabs(m) != "B1 C1 D1 A2 AA1 A10 A1 E1" {
		t.Errorf("a drag left %s selected of %s", chosenTab(m), tabs(m))
	}

	// The names of the views in the header take a click, and so does the key on the help line.
	// A click on a group in the header selects the first session of it.
	for _, tt := range []struct{ chip, tab string }{{"* 2", "A2"}, {"! 3", "B1"}, {"+ 1", "A10"}, {"o 1", "A1"}} {
		x, y = at(m, tt.chip)
		if m, cmd = click(m, x+3, y); chosenTab(m) != tt.tab || cmd != nil || len(m.rows) != 8 || m.filter != everything {
			t.Errorf("a click on %q selected %s of %d rows, under filter %d", tt.chip, chosenTab(m), len(m.rows), m.filter)
		}
	}
	x, y = at(m, "PROJECTS 4")
	if m, _ = click(m, x+2, y); m.view != projectsView {
		t.Fatal("a click on PROJECTS does not show the projects")
	}
	// The session is of no project, so the projects have the card that they had selected.
	if m.selected() == nil || m.selected().Name != "P-002 Bread" || m.filter != everything {
		t.Fatalf("the projects come up on %+v under filter %d", m.selected(), m.filter)
	}
	x, y = at(m, "SESSIONS 8")
	if m, _ = click(m, x, y); m.view != sessionsView || chosenTab(m) != "A1" {
		t.Fatalf("a click on SESSIONS left view %d and %s selected", m.view, chosenTab(m))
	}
	x, y = at(m, viewKey+" projects")
	if m, _ = click(m, x, y); m.view != projectsView {
		t.Error("a click on the key of the help line does not show the projects")
	}
	x, y = at(m, viewKey+" sessions")
	if m, _ = click(m, x, y); m.view != sessionsView {
		t.Error("a click on the key of the help line does not show the sessions")
	}
}

// A search in the list goes through the sessions: their tabs, names, folders and words.
func TestFindInList(t *testing.T) {
	m, opened := listBoard(t)
	m = press(m, "j")
	m = update(m, tea.KeyPressMsg{Code: '/', Text: "/"})
	if out := ansi.Strip(m.render()); !m.finding || !strings.Contains(out, "search: _   "+findPrompts[sessionsView]) {
		t.Fatalf("/ in the list:\n%s", out)
	}
	for query, want := range map[string]string{
		"quote": "C1", "green": "B1", "seeds main": "AA1", "tray": "AA1", "approve": "AA1", "e1": "E1", "p-004": "A10", "4": "A10",
		"the": "B1 D1 AA1 A10 A1", "kiln bread": "", "bike": "",
	} {
		found := typed(m, query)
		if got := tabs(found); got != want {
			t.Errorf("%q finds %s, want %s", query, got, want)
		}
		if want == "" && !strings.Contains(ansi.Strip(found.render()), "no match") {
			t.Errorf("%q: the board does not say that nothing matches", query)
		}
	}
	m = typed(m, "re")
	if got := tabs(m); got != "B1 D1 A2" || chosenTab(m) != "B1" {
		t.Fatalf("re finds %s, with %s selected", got, chosenTab(m))
	}
	m = update(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if chosenTab(m) != "D1" {
		t.Errorf("the arrow selects %s", chosenTab(m))
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter does not open what was found")
	}
	if m = update(next.(model), cmd()); m.finding || !slices.Equal(*opened, []string{"D1 - recipe book"}) || len(m.rows) != 8 || chosenTab(m) != "D1" {
		t.Errorf("after enter: opened %v, %d rows, %s selected", *opened, len(m.rows), chosenTab(m))
	}

	// esc ends a search, and the row that it found stays selected.
	m = typed(update(m, tea.KeyPressMsg{Code: '/', Text: "/"}), "tax")
	if m = update(m, tea.KeyPressMsg{Code: tea.KeyEscape}); m.finding || len(m.rows) != 8 || chosenTab(m) != "A1" || m.view != sessionsView {
		t.Errorf("after esc: %d rows, %s selected, view %d", len(m.rows), chosenTab(m), m.view)
	}
}

// Pasted text goes into a search as typed text does, and nowhere else.
func TestPasteInASearch(t *testing.T) {
	m, _ := listBoard(t)
	if out := update(m, tea.PasteMsg{Content: "q"}); out.finding || chosenTab(out) != chosenTab(m) {
		t.Errorf("outside a search: finding %v, %s selected", out.finding, chosenTab(out))
	}
	m = press(m, findKey)
	for pasted, want := range map[string]string{
		"recipe book": "recipe book", "recipe\r\nbook\n": "recipe book", "\x1brecipe\tbook": "recipe book", "P-004\n": "P-004", "": "",
	} {
		if got := update(m, tea.PasteMsg{Content: pasted}); got.query != want {
			t.Errorf("%q pastes %q, want %q", pasted, got.query, want)
		}
	}
	if m = update(typed(m, "recipe"), tea.PasteMsg{Content: " book"}); tabs(m) != "D1" || chosenTab(m) != "D1" {
		t.Errorf("%q finds %s, with %s selected", m.query, tabs(m), chosenTab(m))
	}
}

// A search that found nothing leaves the selection where it was, in both views, whether esc ends
// it or its letters are taken off again.
func TestASearchThatFindsNothingKeepsTheSelection(t *testing.T) {
	list, _ := listBoard(t)
	list = press(list, lastKey)
	projects := onProjects(list)
	projects = press(projects, leftKey, rightKey, downKey)
	for name, m := range map[string]model{"list": list, "projects": projects} {
		was := m.current()
		if at := press(m, firstKey).current(); name == "list" && at == was {
			t.Fatal("the first row is selected")
		}
		lost := typed(press(m, findKey), "qqq")
		if lost.selected() != nil {
			t.Fatalf("%s: qqq finds %s", name, lost.selected().Name)
		}
		if got := update(lost, tea.KeyPressMsg{Code: tea.KeyEscape}); got.current() != was {
			t.Errorf("%s: after esc %q is selected, want %q", name, got.current(), was)
		}
		for range "qqq" {
			lost = update(lost, tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		if got := update(lost, tea.KeyPressMsg{Code: tea.KeyEscape}); got.current() != was {
			t.Errorf("%s: with its letters taken off %q is selected, want %q", name, got.current(), was)
		}
	}
}

// A folder that a transcript names, and an error that names one, reach the terminal without
// what it would act on.
func TestFolderHasNothingForATerminal(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	for _, session := range []string{"s4", "s5"} {
		look.did[session] = claude.Activity{Dir: "/w/ki\u009b31mln\x1b]0;t\a\u202eyard"}
	}
	m = update(m, look)
	for _, on := range []model{m, onProjects(m)} {
		if out := on.render(); strings.ContainsAny(out, "\u009b\a\u202e") || strings.Contains(out, "\x1b]") || !strings.Contains(out, "ki31mln]0;tyard/") {
			t.Errorf("the board draws %q", out)
		}
	}
	m.report("", errors.New("no folder\n/w/ki\u009b31mln"))
	if m.message != "no folder /w/ki31mln" {
		t.Errorf("the error reads %q", m.message)
	}
}

// A capital R starts a project fresh in both views, also in a terminal that reports it as
// shift with the small letter. The small letter opens nothing, nor does an f. It is idleKey, and
// the capital one leaves the idle workers hidden.
func TestFreshKeyIsACapital(t *testing.T) {
	for _, onto := range []func(model) model{func(m model) model { return m }, onProjects} {
		m, opened := listBoard(t)
		m = onto(withCheckpoints(m))
		for _, key := range []tea.KeyPressMsg{
			{Code: 'r', Text: "R", ShiftedCode: 'R', Mod: tea.ModShift},
			{Code: 'r', Mod: tea.ModShift},
		} {
			next, cmd := m.Update(key)
			if next.(model).opening == "" || cmd == nil {
				t.Fatalf("%s on view %d opens nothing", key, m.view)
			}
			if cmd(); (*opened)[len(*opened)-1] != m.selected().Name+", fresh" {
				t.Errorf("%s on view %d opens %q", key, m.view, *opened)
			}
			if next.(model).revealsIdle {
				t.Errorf("%s on view %d reveals the idle workers", key, m.view)
			}
		}
		small, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
		if after := small.(model); cmd != nil || after.opening != "" || after.aimed.key != "" || after.current() != m.current() || len(*opened) != 2 {
			t.Errorf("r on view %d opens %q and asks about %q", m.view, after.opening, after.aimed.key)
		}
		for _, key := range []tea.KeyPressMsg{
			{Code: 'f', Text: "f"},
			{Code: 'f', Text: "F", ShiftedCode: 'F', Mod: tea.ModShift},
			{Code: 'f', Mod: tea.ModShift},
		} {
			next, cmd := m.Update(key)
			if after := next.(model); cmd != nil || after.opening != "" || after.message != "" || after.finding || after.current() != m.current() {
				t.Errorf("%s on view %d opens %q and says %q", key, m.view, after.opening, after.message)
			}
		}
		if out := ansi.Strip(m.render()); !strings.Contains(out, "R fresh") {
			t.Errorf("the keys of view %d:\n%s", m.view, out)
		}
	}
}

// A session goes by one name wherever the board has it: that of its project, or else the label that
// somebody gave its tab, or else the title that Claude Code has, or else the name of its folder.
func TestASessionWithoutALabel(t *testing.T) {
	titled := claude.Activity{Title: "A1 - Water the garden", Dir: "/work/garden", Branch: "main", Text: "Done."}
	for what, tt := range map[string]struct {
		open       sessions.OpenSession
		did        claude.Activity
		own        bool // whether a project has it on record
		name, call string
	}{
		"a label":                {sessions.OpenSession{Label: "C1 - tax forms"}, titled, false, "C1 - tax forms", "tax forms"},
		"a title":                {sessions.OpenSession{Dir: "/work/shed"}, titled, false, "A1 - Water the garden", "A1 - Water the garden"},
		"a folder":               {sessions.OpenSession{}, claude.Activity{Dir: "/work/garden", Branch: "main"}, false, "garden", "garden"},
		"no message yet":         {sessions.OpenSession{Dir: "/work/shed\u202e"}, claude.Activity{}, false, "shed", "shed"},
		"nothing":                {sessions.OpenSession{}, claude.Activity{}, false, "Claude session", "Claude session"},
		"a project":              {sessions.OpenSession{}, titled, true, "P-001 Tides", "Tides"},
		"a project with a label": {sessions.OpenSession{Label: "C1 - x"}, titled, true, "P-001 Tides", "Tides"},
	} {
		t.Run(what, func(t *testing.T) {
			var notices []Notice
			m, _ := newBoard(t, map[string]string{"P-001 Tides": "active"}, Options{
				Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
				Notify:   func(n Notice) error { notices = append(notices, n); return nil },
			})
			if tt.own {
				m.all[0].Session, m.all[0].Dir = "s1", "/projects/tides"
			}
			m.show(sessionsView)
			for _, state := range []string{"working", "blocked"} {
				tt.open.State = state
				m.meet(map[string]sessions.OpenSession{"s1": tt.open}, map[string]claude.Activity{"s1": tt.did})
				m.place(m.all)
				cmd := m.notify()
				if cmd == nil {
					continue
				}
				if several, ok := cmd().(tea.BatchMsg); ok {
					for _, cmd := range several {
						cmd()
					}
				}
			}
			m = update(m, tea.WindowSizeMsg{Width: 168, Height: 30})
			if len(m.rows) != 1 || m.rows[0].called() != tt.call || m.rows[0].target.Name != tt.name {
				t.Fatalf("the rows are %+v, want one called %q", m.rows, tt.call)
			}
			narrow := update(m, tea.WindowSizeMsg{Width: 100, Height: 30})
			lines := strings.Split(ansi.Strip(narrow.render()), "\n")
			if row := lines[narrow.headerHeight()+1]; !strings.HasPrefix(row, "\u2502 "+tt.call+"  ") {
				t.Errorf("the row is %q, want %q", row, tt.call)
			}
			if footer := lines[narrow.headerHeight()+narrow.bodyHeight()+1]; !strings.HasPrefix(footer, tt.name) {
				t.Errorf("the footer is %q, want %q", footer, tt.name)
			}
			if top := strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight()]; !strings.Contains(top, "  "+tt.call+" ") {
				t.Errorf("the detail starts with %q, want %q", top, tt.call)
			}
			for query, want := range map[string]int{tt.call: 1, "nowhere": 0} {
				if got := len(typed(m, "/"+query).rows); got != want {
					t.Errorf("a search for %q finds %d rows, want %d", query, got, want)
				}
			}
			if len(notices) != 1 || notices[0].Name != tt.name {
				t.Errorf("the notices are %+v, want one of %q", notices, tt.name)
			}
		})
	}
}

// The selection stays on its pane when the session there goes by another key: once Claude Code gives
// it an ID, or once it has a project.
func TestTheSelectionStaysOnItsPane(t *testing.T) {
	look := listLook()
	for id, s := range look.sessions {
		s.Pane = "pane " + id
		look.sessions[id] = s
	}
	m, _ := listBoard(t)
	m = onTab(t, update(m, look), "A1")

	named := listLook()
	named.sessions = maps.Clone(look.sessions)
	s := named.sessions["s5"]
	s.State = "working" // which moves its row
	named.sessions["new"] = s
	delete(named.sessions, "s5")
	if got := update(m, named); chosenTab(got) != "A1" || got.chosen != "new" {
		t.Errorf("with an ID %s is selected, as %q", chosenTab(got), got.chosen)
	}
	linked := slices.Clone(m.all)
	for i := range linked {
		if linked[i].Name == "P-003 Bike" {
			linked[i].Session = "s5"
		}
	}
	if got := update(m, projectsMsg{projects: linked, edits: m.edits}); chosenTab(got) != "A1" || got.selected().Name != "P-003 Bike" {
		t.Errorf("with a project %s is selected", chosenTab(got))
	}
	m = onTab(t, m, "A2") // P-002 Bread, which the session in A1 takes
	taken := slices.Clone(m.all)
	for i := range taken {
		if taken[i].Name == "P-002 Bread" {
			taken[i].Session = "s5"
		}
	}
	if got := update(m, projectsMsg{projects: taken, edits: m.edits}); chosenTab(got) != "A2" {
		t.Errorf("once another session took the project %s is selected", chosenTab(got))
	}
}

// What a session says changes while the user looks at what a search found. The selected row or card
// stays then, right before openKey opens it, and leaves with the next letter.
func TestASearchKeepsTheSelectionWhileSessionsChange(t *testing.T) {
	list, _ := listBoard(t)
	for name, m := range map[string]model{"list": list, "projects": onProjects(list)} {
		m = typed(press(m, findKey), "green")
		if m.selected() == nil || m.selected().Name != "P-001 Garden shed" {
			t.Fatalf("%s: green finds %+v", name, m.selected())
		}
		look := listLook()
		s := look.sessions["s1"]
		s.State, s.Message = "working", ""
		look.sessions["s1"] = s
		s = look.sessions["s2"]
		s.State, s.Message = "blocked", "Is green rye fine?"
		look.sessions["s2"] = s
		look.did = map[string]claude.Activity{}
		m = update(m, look)
		if m.selected() == nil || m.selected().Name != "P-001 Garden shed" {
			t.Errorf("%s: after a look %+v is selected", name, m.selected())
		}
		if m = typed(m, " "); m.selected() == nil || m.selected().Name != "P-002 Bread" {
			t.Errorf("%s: after a letter %+v is selected", name, m.selected())
		}
	}
}
