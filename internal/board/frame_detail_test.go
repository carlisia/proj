package board

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// tall returns a board with rows enough for the detail to have the message of its first
// session whole.
func tall(m model) model {
	return update(m, tea.WindowSizeMsg{Width: m.width, Height: m.height + 8})
}

// A click on a button of the detail does what its key does, on every cell of it and on none beside
// it: the first opens the session, and the others start its project over and clear its question.
func TestDetailButtonsTakeClicks(t *testing.T) {
	m, opened := listBoard(t)
	click := func(m model, x, y int) (model, bool) {
		pressed, _ := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		next, cmd := pressed.(model).Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		if cmd != nil {
			next = update(next.(model), cmd())
		}
		return next.(model), cmd != nil
	}
	// find returns where a button is on the screen: under the name, and not on the last lines.
	find := func(m model, text string) (x, y int) {
		t.Helper()
		lines := strings.Split(ansi.Strip(m.render()), "\n")
		for y, line := range lines[:m.headerHeight()+8] {
			if before, _, has := strings.Cut(line, text); has {
				return len([]rune(before)), y
			}
		}
		t.Fatalf("the detail has no %q near its top:\n%s", text, strings.Join(lines, "\n"))
		return 0, 0
	}
	const answer = " enter" + answerButton
	x, y := find(m, answer)
	for _, miss := range [][2]int{{x - 1, y}, {x + len(answer), y}, {x, y - 1}, {x, y + 1}} {
		if next, did := click(m, miss[0], miss[1]); did || chosenTab(next) != "B1" || next.looked["s1"].cleared {
			t.Errorf("a click at %v beside the button does something", miss)
		}
	}
	for at := range len(answer) {
		if *opened = nil; true {
			click(m, x+at, y)
		}
		if !slices.Equal(*opened, []string{"P-001 Garden shed"}) {
			t.Errorf("a click at %d of the button opened %v", at, *opened)
		}
	}
	m = withCheckpoints(m)
	x, y = find(m, freshKey+" Fresh")
	for at := range len("R Fresh") {
		if *opened = nil; true {
			click(m, x+at, y)
		}
		if !slices.Equal(*opened, []string{"P-001 Garden shed, fresh"}) {
			t.Errorf("a click at %d of Fresh opened %v", at, *opened)
		}
	}
	x, y = find(m, clearKey+" Clear")
	cleared, _ := click(m, x, y)
	if !cleared.looked["s1"].cleared || chosenTab(cleared) != "B1" {
		t.Fatal("a click on Clear does not clear the question")
	}
	x, y = find(cleared, clearKey+" Needs you again")
	if back, _ := click(cleared, x, y); back.looked["s1"].cleared {
		t.Error("a click on Needs you again does not take the clearing back")
	}

	// A session that waits for nothing opens from its detail too. One of no project has no Fresh.
	*opened = nil
	last := press(m, "G")
	x, y = find(last, " enter"+openButton)
	if click(last, x, y); !slices.Equal(*opened, []string{"E1 - old notes"}) {
		t.Errorf("a click on the button of a session with no report opened %v", *opened)
	}
	if text := ansi.Strip(last.render()); strings.Contains(text, "Fresh") || strings.Contains(text, "Clear") {
		t.Errorf("a session of no project that asks nothing has a button for that:\n%s", text)
	}
}

// The detail of the selected session is beside the list: as high as the body of the board,
// in the columns that the list leaves, past a rule, with one empty column before the rule.
func TestFrameDetailOfTheSelectedSession(t *testing.T) {
	m, _ := listBoard(t)
	m = tall(m)
	detail := detailText(m)
	if len(detail) != m.bodyHeight() || m.listWidth()+m.detailWidth() != m.width {
		t.Fatalf("the detail has %d lines beside a body of %d, in %d and %d of %d columns",
			len(detail), m.bodyHeight(), m.detailWidth(), m.listWidth(), m.width)
	}
	// What is past the rule is the detail, in the size that the board has for it.
	if want := detailLines(m, m.detailWidth()-ruleWidth, m.bodyHeight()); !slices.Equal(detail, want) {
		t.Errorf("past the rule the board has:\n%s\nwant the detail in its size:\n%s", strings.Join(detail, "\n"), strings.Join(want, "\n"))
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if under := lines[m.headerHeight()+m.bodyHeight()]; under != ansi.Strip(m.floorLine()) || ansi.StringWidth(under) != m.width {
		t.Errorf("the line under the body is %q", under)
	}
	for _, line := range lines[m.headerHeight() : m.headerHeight()+m.bodyHeight()] {
		if cells := []rune(line); string(cells[m.listWidth()-1:m.listWidth()+1]) != " "+strings.TrimSpace(rule) {
			t.Errorf("the rule is not in its column, or has something against it: %q", line)
		}
	}
}

// The detail is there when it has 50 columns beside the list, and the list has the board to
// itself when it does not. On a low board the detail is as high as the body, down to a
// board with no room for a body, which has none.
func TestFrameDetailTakesTheRoomThereIs(t *testing.T) {
	m, _ := listBoard(t)
	for width, want := range map[int]int{80: 0, 117: 0, 118: 50, 130: 62, 169: 93, 300: 204} {
		sized := update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		if got := sized.detailWidth(); got != want || sized.listWidth() != width-want {
			t.Errorf("at %d columns the detail has %d and the list %d, want %d", width, got, sized.listWidth(), want)
		}
		for _, line := range strings.Split(ansi.Strip(sized.render()), "\n") {
			if got := len([]rune(line)); got > width {
				t.Errorf("at %d columns a line is %d wide: %q", width, got, line)
			}
		}
		if text := ansi.Strip(sized.render()); strings.Contains(text, saidHeading) != (want > 0) {
			t.Errorf("at %d columns the board has a detail, or lacks one:\n%s", width, text)
		}
		// Past the rule is the detail in the columns that the rule leaves of its width.
		if detail := detailText(sized); want > 0 && !slices.Equal(detail, detailLines(sized, want-ruleWidth, sized.bodyHeight())) {
			t.Errorf("at %d columns the board has past the rule:\n%s", width, strings.Join(detail, "\n"))
		}
	}
	if narrow := update(m, tea.WindowSizeMsg{Width: 105, Height: 30}); detailText(narrow) != nil ||
		strings.Contains(listText(narrow), "We're building the shed from the kit.") {
		t.Errorf("a board too narrow for the detail:\n%s", ansi.Strip(narrow.render()))
	}

	for _, height := range []int{30, 18, 14, 12, 10, 8, 7, 6} {
		low := update(m, tea.WindowSizeMsg{Width: 130, Height: height})
		detail := detailText(low)
		if len(detail) != low.bodyHeight() || !slices.Contains(detail, buttonsText) {
			t.Errorf("at %d rows the detail has %d lines for a body of %d, or lacks its buttons:\n%s", height, len(detail), low.bodyHeight(), strings.Join(detail, "\n"))
		}
		if want := detailLines(low, low.detailWidth()-ruleWidth, low.bodyHeight()); !slices.Equal(detail, want) {
			t.Errorf("at %d rows the board has past the rule:\n%s\nwant the detail in its size:\n%s", height, strings.Join(detail, "\n"), strings.Join(want, "\n"))
		}
	}
	if gone := update(m, tea.WindowSizeMsg{Width: 130, Height: 2}); strings.Contains(ansi.Strip(gone.render()), answerButton) {
		t.Errorf("a board with no room for its body has a detail:\n%s", ansi.Strip(gone.render()))
	}
	// With no session in the list there is nothing to show.
	if empty := update(m, sessionsMsg{}); empty.detailWidth() != 0 {
		t.Errorf("an empty list has a detail:\n%s", ansi.Strip(empty.render()))
	}
}

// The row of a session has the count of its workers while one of them works or waits, whatever
// the detail beside it names.
func TestFrameDetailNamesTheWorkersOfASession(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	resting := sessions.Worker{Name: "scan", State: "idle", Note: "between two batches"}
	for name, workers := range map[string][]sessions.Worker{
		"no worker":                   nil,
		"one that is idle":            {resting},
		"one that waits":              {{Name: "a", State: "blocked"}},
		"one that works":              atWork("a"),
		"one that works and one idle": {resting, {Name: "a", State: "working"}},
		"of each": {resting, {Name: "sort the receipts", State: "blocked", Note: "approve Bash: mv"},
			{Name: "bind", State: "working", Note: "page 3 of 9"}, {Name: "file them", State: "blocked"}},
	} {
		session := look.sessions["s5"]
		session.Workers = workers
		look.sessions["s5"] = session
		on := update(m, look)
		for range on.rows {
			if chosenTab(on) != "A1" {
				on = press(on, "j")
			}
		}
		if row := strings.Split(listText(on), "\n")[on.headerHeight():]; chosenTab(on) != "A1" || !slices.ContainsFunc(row, func(line string) bool {
			return strings.Contains(line, "tax forms") && strings.Contains(line, " worker") == (len(workers) > 0)
		}) {
			t.Errorf("the row of a session with %s:\n%s", name, listText(on))
		}
	}
}

// A card has the recap's next step as the recap has it, with what it waits on, where the
// detail has the two apart.
func TestFrameDetailLabels(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	did := look.did["s1"]
	did.Goal = "Goal: craft the first issue; a plan for the notes is also ready."
	did.Next = "Quit the editor, then run the plan. Awaiting your answers, asked in chat: the claim of the issue in one sentence, " +
		"and what the mayor said about the bridge that summer."
	look.did["s1"] = did
	look.did["s4"] = claude.Activity{Goal: did.Goal, Next: "Run the plan. Awaiting your answer."}
	if cards := ansi.Strip(press(update(update(m, look), tea.WindowSizeMsg{Width: 150, Height: 40}), viewKey).render()); !strings.Contains(cards, nextLabel+": Run the plan. Awaiting your") {
		t.Errorf("the card of a session with a recap:\n%s", cards)
	}
}

// A card has the next step of a recap also when the session went on after that, with a note that
// it may be done, and a query finds the card by it.
func TestFrameDetailNextMayBeDone(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	did := look.did["s1"]
	did.Goal, did.Next = "Crafting the first issue.", ""
	look.did["s1"] = did
	look.did["s4"] = claude.Activity{Text: "The plan has run.", Goal: did.Goal, StaleNext: "Run the plan.", Stale: true}
	cards := press(update(m, look), viewKey)
	if text := ansi.Strip(cards.render()); !strings.Contains(text, "Next: (may be done) Run the") || strings.Contains(text, "The plan has run.") {
		t.Errorf("the card of a session that went on after its recap:\n%s", text)
	}
	found := 0
	for _, p := range cards.all {
		if s, _ := cards.session(p); strings.Contains(s.says(), "Run the plan.") {
			found++
		}
	}
	if found != 1 {
		t.Errorf("%d cards have the step in what they say, want 1", found)
	}
}

// The line over the keys has the name of the selected session only on a board without its detail,
// which starts with that name. The name is plain there: only the state beside it may have a color.
func TestFooterNamesTheSelectionWithoutTheDetail(t *testing.T) {
	m, _ := listBoard(t)
	m = press(update(m, tea.BackgroundColorMsg{Color: color.Black}), "g")
	wide := update(m, tea.WindowSizeMsg{Width: 140, Height: 40})
	lines := strings.Split(ansi.Strip(wide.render()), "\n")
	if wide.detailWidth() == 0 || wide.footerHeight() != 2 || !strings.HasPrefix(lines[len(lines)-2], floor) {
		t.Errorf("beside the detail the footer has %d lines:\n%s", wide.footerHeight(), strings.Join(lines[len(lines)-4:], "\n"))
	}
	narrow := update(m, tea.WindowSizeMsg{Width: 100, Height: 40})
	drawn := strings.Split(narrow.render(), "\n")
	name := drawn[len(drawn)-3]
	if narrow.detailWidth() != 0 || !strings.Contains(ansi.Strip(name), "Garden shed") {
		t.Fatalf("without the detail the footer has %q", ansi.Strip(name))
	}
	at := strings.Index(ansi.Strip(name), "Garden shed")
	for i, c := range screenCells(name)[0] {
		if c.ground != "" || i >= at && i < at+len("Garden shed") && c.ink != "" {
			t.Errorf("%q at %d of the footer has the ink %q on %q", c.text, i, c.ink, c.ground)
		}
	}
	for _, k := range []string{"jk gG select", "enter open", "R fresh", "/ search", "n needs you", "c clear", "tab group", "p projects", "q quit", "? keys"} {
		if !strings.Contains(lines[len(lines)-1], k) {
			t.Errorf("the footer lacks %q: %q", k, lines[len(lines)-1])
		}
	}
}
