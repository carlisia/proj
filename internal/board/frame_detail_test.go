package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/rex"
)

// tall returns a board with rows enough for the detail to have the message of its first
// session whole.
func tall(m model) model {
	return update(m, tea.WindowSizeMsg{Width: m.width, Height: m.height + 8})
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

// The detail of the selected session is beside the list: as high as the body of the board,
// in the columns that the list leaves, past a rule that ends in a joint on the line under
// the body.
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
	if floor := []rune(lines[m.headerHeight()+m.bodyHeight()]); string(floor[m.listWidth()]) != floorJoint {
		t.Errorf("the line under the body has %q where the rule ends", string(floor[m.listWidth()]))
	}
}

// The detail is there when it has 50 columns beside the list, and the list has the board to
// itself when it does not. On a low board the detail is as high as the body, down to a
// board with no room for a body, which has none.
func TestFrameDetailTakesTheRoomThereIs(t *testing.T) {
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
		// Past the rule is the detail in the columns that the rule leaves of its width.
		if detail := detailText(sized); want > 0 && !slices.Equal(detail, detailLines(sized, want-ruleWidth, sized.bodyHeight())) {
			t.Errorf("at %d columns the board has past the rule:\n%s", width, strings.Join(detail, "\n"))
		}
	}
	if narrow := update(m, tea.WindowSizeMsg{Width: 105, Height: 30}); detailText(narrow) != nil ||
		!strings.Contains(listText(narrow), "We're building the shed from the kit.") {
		t.Errorf("a board too narrow for the detail:\n%s", ansi.Strip(narrow.render()))
	}

	keys := " " + answerButton + "  enter   " + freshKey + " fresh   " + clearKey + " clear"
	for _, height := range []int{30, 18, 14, 12, 10, 8, 7, 6} {
		low := update(m, tea.WindowSizeMsg{Width: 130, Height: height})
		detail := detailText(low)
		if len(detail) != low.bodyHeight() || detail[len(detail)-1] != keys {
			t.Errorf("at %d rows the detail has %d lines for a body of %d, and ends with %q", height, len(detail), low.bodyHeight(), detail[len(detail)-1])
		}
		if want := detailLines(low, low.detailWidth()-ruleWidth, low.bodyHeight()); !slices.Equal(detail, want) {
			t.Errorf("at %d rows the board has past the rule:\n%s\nwant the detail in its size:\n%s", height, strings.Join(detail, "\n"), strings.Join(want, "\n"))
		}
	}
	if gone := update(m, tea.WindowSizeMsg{Width: 130, Height: 4}); strings.Contains(ansi.Strip(gone.render()), answerButton) {
		t.Errorf("a board with no room for its body has a detail:\n%s", ansi.Strip(gone.render()))
	}
	// With no session in the list there is nothing to tell.
	if empty := update(m, sessionsMsg{}); empty.detailWidth() != 0 || strings.Contains(ansi.Strip(empty.render()), rule) {
		t.Errorf("an empty list has a detail:\n%s", ansi.Strip(empty.render()))
	}
}

// The row of a session has the mark of its workers while one of them works or waits, whatever
// the detail beside it names.
func TestFrameDetailNamesTheWorkersOfASession(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	resting := rex.Worker{Name: "scan", State: "idle", Note: "between two batches"}
	for name, workers := range map[string][]rex.Worker{
		"no worker":                         nil,
		"one that rests":                    {resting},
		"one that waits":                    {{Name: "a", State: "blocked"}},
		"one that works":                    atWork("a"),
		"one that works and one that rests": {resting, {Name: "a", State: "working"}},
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
			return strings.Contains(line, "tax forms") && strings.Contains(line, workerMark) == (session.Count("working")+session.Count("blocked") > 0)
		}) {
			t.Errorf("the row of a session with %s:\n%s", name, listText(on))
		}
	}
}

// The board asks the terminal for the color of its text, which the ink of a quoted message
// is mixed from.
func TestFrameSaidIsQuoted(t *testing.T) {
	m, _ := listBoard(t)
	asks := false
	for _, cmd := range m.Init()().(tea.BatchMsg) {
		asks = asks || fmt.Sprintf("%T", cmd()) == fmt.Sprintf("%T", tea.RequestForegroundColor())
	}
	if !asks {
		t.Error("the board does not ask the terminal for the color of its text")
	}
}

// A card has the recap's next step as the recap tells it, with what it waits on, where the
// detail has the two apart.
func TestFrameDetailLabels(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	did := look.did["s1"]
	did.About = "Goal: craft the first issue; a plan for the notes is also ready."
	did.Next = "Quit the editor, then run the plan. Awaiting your answers, asked in chat: the claim of the issue in one sentence, " +
		"and what the mayor said about the bridge that summer."
	look.did["s1"] = did
	look.did["s4"] = claude.Activity{About: did.About, Next: "Run the plan. Awaiting your answer."}
	if cards := ansi.Strip(press(update(m, look), viewKey).render()); !strings.Contains(cards, nextLabel+"Run the plan. Awaiting your") {
		t.Errorf("the card of a session with a recap:\n%s", cards)
	}
}

// A card and a search have the next step of a recap only while it is next: one that may be
// done is not on the card, where what the session said since stands, and no query finds it.
func TestFrameDetailNextMayBeDone(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	did := look.did["s1"]
	did.About, did.Next = "Crafting the first issue.", ""
	look.did["s1"] = did
	look.did["s4"] = claude.Activity{Text: "The plan has run.", About: did.About, StaleNext: "Run the plan."}
	cards := press(update(m, look), viewKey)
	if text := ansi.Strip(cards.render()); strings.Contains(text, "Run the plan.") || !strings.Contains(text, "The plan has run.") {
		t.Errorf("the card of a session that went on after its recap:\n%s", text)
	}
	for _, p := range cards.all {
		if s, _ := cards.session(p); strings.Contains(s.says(), "Run the plan.") {
			t.Errorf("%s says %q of its session", p.Name, s.says())
		}
	}
}
