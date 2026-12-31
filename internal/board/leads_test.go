package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

const toDetail, toCard = viewKey + " Details", viewKey + " Project"

// cardRow returns the line of the actions of the selected card, without its sides, or "" for none.
func cardRow(m model) string {
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	for i, line := range lines {
		before, rest, found := strings.Cut(line, "\u2516") // the lower left corner of the selected card
		if !found || i < 2 {
			continue
		}
		width, _, _ := strings.Cut(rest, "\u2518")
		x := ansi.StringWidth(before) + cardEdge
		text := func(line string) string {
			return strings.TrimRight(ansi.Cut(line, x, x+ansi.StringWidth(width)-1), " ")
		}
		if text(lines[i-2]) == "" {
			return text(lines[i-1])
		}
	}
	return ""
}

// The selected card of an open session says in its last line that viewKey leads to the details, after
// its button where it has one. No other card says so, and neither does the line of a closed session.
func TestTheSelectedCardLeadsToTheDetail(t *testing.T) {
	m, _ := everyState(t)
	for name, button := range map[string]string{
		"ask": answerButton, "commit": commitButton, "fail": openButton, "sign": signInButton,
		"read": "", "work": "", "rest": "", "mute": "", "shut": "-", "past": "-",
	} {
		on := pick(t, m, name)
		screen, want := ansi.Strip(on.render()), toDetail
		switch button {
		case "":
		case "-":
			want = ""
		default:
			want = " " + openKey + button + keyGap + toDetail
		}
		if got := cardRow(on); got != want {
			t.Errorf("%s: the card has %q, want %q:\n%s", name, got, want, screen)
		}
		if n := strings.Count(screen, toDetail); n != min(1, len(want)) {
			t.Errorf("%s: %d cards say %q", name, n, toDetail)
		}
		if want == "" {
			continue
		}
		to := press(on, viewKey)
		if s, _ := to.chosenRow(); to.view != sessionsView || s.project.Name != on.selected().Name || to.detailWidth() == 0 {
			t.Errorf("%s: %s leads to %s", name, viewKey, s.project.Name)
		}
	}
	// Without room for the details beside the list, and in a search, the key does not lead there.
	narrow := pick(t, update(m, tea.WindowSizeMsg{Width: minListWidth + minDetailWidth - 1, Height: 60}), "read")
	if got := cardRow(narrow); got != "" {
		t.Errorf("without the details the card has %q", got)
	}
	wide := update(narrow, tea.WindowSizeMsg{Width: minListWidth + minDetailWidth, Height: 60})
	if got := cardRow(wide); got != toDetail {
		t.Errorf("with room for the details the card has %q", got)
	}
	if found := typed(m, "/5"); cardRow(found) != "" || found.selected().Name != "P-005 read" {
		t.Errorf("in a search the card of %s has %q", found.selected().Name, cardRow(found))
	}
}

// Where the line is too narrow for all of it, the key of the view goes, whole, and the button stays.
func TestTheWayToTheOtherViewGoesFirst(t *testing.T) {
	m, _ := everyState(t)
	ask, read := *pick(t, m, "ask").selected(), *pick(t, m, "read").selected()
	for width := 19; width < 45; width++ {
		for _, tt := range []struct {
			p         project.Project
			all, less string
		}{{ask, " enter" + answerButton + "   " + toDetail, " enter" + strings.TrimRight(answerButton, " ")}, {read, toDetail, ""}} {
			want := tt.all
			if ansi.StringWidth(tt.all) > width-2*cardEdge {
				want = tt.less
			}
			lines := strings.Split(ansi.Strip(m.renderCard(tt.p, width, true)), "\n")
			row := []rune(lines[len(lines)-2])
			if got := strings.TrimRight(string(row[cardEdge:len(row)-1]), " "); got != want {
				t.Errorf("%s in %d columns: %q, want %q", tt.p.Name, width, got, want)
			}
		}
	}
	d := detailBoard(t)
	for width := 30; width < 70; width++ {
		want := buttonsText
		if len(buttonsText)-detailEdge > width-detailEdge {
			want = strings.TrimSuffix(buttonsText, keyGap+toCard)
		}
		if width-detailEdge < len(want)-detailEdge {
			continue
		}
		if got := buttonsOf(d, width, 23); got != want {
			t.Errorf("the detail in %d columns: %q, want %q", width, got, want)
		}
	}
}

// The detail of a project's session leads to its card, in each state, and that of a session of no
// project does not.
func TestTheDetailLeadsToTheCard(t *testing.T) {
	m, _ := everyState(t)
	m = press(m, viewKey)
	for i, s := range m.rows {
		on := m
		on.choose(i)
		if m.came == key(s.target) {
			on.came = ""
		}
		row := buttonsOf(on, detailWide, detailHigh)
		if !strings.Contains(row, keyGap+toCard) {
			t.Errorf("%s: the detail has %q", s.state, row)
		}
		if to := press(on, viewKey); to.view != projectsView || to.selected().Name != s.project.Name {
			t.Errorf("%s leads to %s", s.project.Name, to.selected().Name)
		}
	}
	of := detailBoard(t)
	for _, tab := range []string{"A1", "AA1", "C1", "D1", "E1"} {
		if row := buttonsOf(detailOn(t, of, tab), detailWide, detailHigh); strings.Contains(row, toCard) {
			t.Errorf("a session of no project has %q", row)
		}
	}
}

// Neither view says that the key leads to what is selected where it leads somewhere else: from a
// selection that the user has not changed, back to what the other view had.
func TestTheHintIsThereOnlyWhereTheKeyLeads(t *testing.T) {
	m, _ := everyState(t)
	hinted, bare := 0, 0
	for _, first := range []string{"ask", "read", "shut"} {
		for _, then := range []string{"", upKey, downKey, leftKey} {
			on := press(pick(t, m, first), viewKey)
			if then != "" {
				on = press(on, then)
			}
			for range 4 {
				screen := ansi.Strip(on.render())
				says, mine := strings.Contains(screen, toDetail) || strings.Contains(screen, toCard), key(*on.selected())
				to := press(on, viewKey)
				leads := key(*to.selected()) == mine
				if _, isOpen := on.sessionAt(mine); says != (leads && isOpen) {
					t.Errorf("from %s with %q: the hint is there %v, and the key leads to the same project %v", first, then, says, leads)
				}
				if says {
					hinted++
				} else {
					bare++
				}
				on = to
			}
		}
	}
	if hinted == 0 || bare == 0 {
		t.Errorf("%d with the hint and %d without", hinted, bare)
	}
}

// A click on each cell of the hint does what the key does and opens nothing. One beside it is a click
// on the card or the detail, and a drag from the hint selects text.
func TestAClickOnTheHint(t *testing.T) {
	cards, opened := everyState(t)
	clipboard := ""
	cards.opts.Copy = func(text string) error { clipboard = text; return nil }
	for _, name := range []string{"ask", "read"} {
		on := pick(t, cards, name)
		x, last, y := cardCell(t, on, toDetail)
		for at := x; at <= last; at++ {
			done := letGoAt(pressAt(on, at, y), at, y)
			if s, _ := done.chosenRow(); done.view != sessionsView || s.project.Name != on.selected().Name || done.opens > 0 || done.copying != nil {
				t.Errorf("%s: a click at %d leads to view %d", name, at-x, done.view)
			}
		}
		for _, at := range []int{x - 1, last + 1} {
			if done := letGoAt(pressAt(on, at, y), at, y); done.view != projectsView {
				t.Errorf("%s: a click at %d, beside the hint, leads to the sessions", name, at-x)
			}
		}
		*opened, clipboard = nil, ""
		tx, _, ty := cardCell(t, on, "5m")
		held := dragTo(pressAt(on, x, y), tx, ty)
		if done := letGoAt(held, tx, ty); done.view != projectsView || clipboard == "" || len(selected(held)) == 0 || strings.Contains(clipboard, "Details") || done.opens > 0 {
			t.Errorf("%s: a drag from the hint copies %q on view %d", name, clipboard, done.view)
		}
	}
	// The press that selects a card is on none of its actions, and opens nothing.
	list := press(pick(t, cards, "ask"), viewKey)
	list.came = ""
	x, last, y := cellOf(t, list, toCard)
	for at := x; at <= last; at++ {
		if done := letGoAt(pressAt(list, at, y), at, y); done.view != projectsView || done.selected().Name != "P-001 ask" || done.opens > 0 {
			t.Errorf("a click at %d of %q leads to view %d", at-x, toCard, done.view)
		}
	}
	clipboard = ""
	if done := letGoAt(dragTo(pressAt(list, x, y), x+6, y), x+6, y+1); done.view != sessionsView || !strings.HasPrefix(clipboard, toCard) {
		t.Errorf("a drag over %q copies %q on view %d", toCard, clipboard, done.view)
	}
	if len(*opened) > 0 {
		t.Errorf("%v were opened", *opened)
	}
}

// tallColumn returns the projects with one column of so many open sessions, every third of which
// needs the user.
func tallColumn(t *testing.T, n int) model {
	t.Helper()
	statuses, look := map[string]string{}, map[string]sessions.OpenSession{}
	for i := range n {
		statuses[fmt.Sprintf("P-%03d card", i+1)] = "active"
		open := sessions.OpenSession{Label: fmt.Sprintf("A%d - card", i+1), State: "idle"}
		if i%3 == 0 {
			open.State, open.Message = "blocked", "Now what?"
		}
		look[fmt.Sprintf("s%03d", i+1)] = open
	}
	m, _ := newBoard(t, statuses, Options{Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }})
	for i, p := range m.all {
		m.all[i].Session = "s" + p.Name[2:5]
	}
	return onProjects(update(m, sessionsMsg{sessions: look}))
}

// Down and up a long column the selected card is on the screen whole, with its last line, and each
// step scrolls by no more than it has to.
func TestTheSelectedCardStaysWhole(t *testing.T) {
	t.Parallel()
	for _, height := range []int{16, 19, 24, 31, 40} {
		m := update(tallColumn(t, 25), tea.WindowSizeMsg{Width: 150, Height: height})
		m = press(m, firstKey)
		steps := slices.Concat(slices.Repeat([]string{downKey}, 26), slices.Repeat([]string{upKey}, 26))
		for i, step := range steps {
			was := m.first[active]
			if m = press(m, step); cardRow(m) == "" || strings.Count(ansi.Strip(m.render()), toDetail) != 1 {
				t.Fatalf("%d rows, step %d: the selected card is not whole:\n%s", height, i, ansi.Strip(m.render()))
			}
			moved := m.first[active] - was
			if step == downKey && moved < 0 && m.index() < 24 || step == upKey && moved > 0 {
				t.Errorf("%d rows, step %d: %s scrolls by %d", height, i, step, moved)
			}
		}
		if m.first[active] != 0 || m.index() != 0 {
			t.Errorf("%d rows: the way back ends at card %d of the column, with %d on top", height, m.index(), m.first[active])
		}
	}
}

// Every turn of the wheel scrolls the column that way, until its end.
func TestTheWheelMovesAColumnOfOpenSessions(t *testing.T) {
	t.Parallel()
	for _, height := range []int{19, 24, 31, 40} {
		m := press(update(tallColumn(t, 25), tea.WindowSizeMsg{Width: 150, Height: height}), firstKey)
		x := laneOf(t, m, active).x + 5
		for _, turn := range []struct {
			button tea.MouseButton
			by     int
		}{{tea.MouseWheelDown, 1}, {tea.MouseWheelUp, -1}} {
			for range 40 {
				was, ends := m.first[active], strings.Contains(ansi.Strip(m.render()), "more below")
				m = update(m, tea.MouseWheelMsg{X: x, Y: m.headerHeight() + 5, Button: turn.button})
				if turn.by > 0 && !ends || turn.by < 0 && was == 0 {
					break
				}
				if m.first[active] != was+turn.by {
					t.Errorf("%d rows: a turn by %d takes the column from %d to %d", height, turn.by, was, m.first[active])
				}
			}
		}
	}
}
