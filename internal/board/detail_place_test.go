package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

const longName = "The shed at the far end of the garden, with its door, its two windows and the bench that the neighbours lent us for the summer"

// placeLook is a look with a session for each thing that a detail can have over or under its buttons, by
// what is special about it. Those of s1, s2 and s4 are of projects.
func placeLook() sessionsMsg {
	look := detailLook()
	add := func(id string, open sessions.OpenSession, did claude.Activity) {
		look.sessions[id], look.did[id] = open, did
	}
	long := strings.Repeat("Shall I paint the door of the shed green ", 20) + "now?"
	add("s1", sessions.OpenSession{Label: "B1 - shed", State: "blocked", Kind: "question", Message: long, Since: time.Now().Add(-time.Hour)},
		claude.Activity{Text: long, Goal: "We build it.", Said: numbered(40), Dir: "/code/" + strings.Repeat("shed-", 30), Branch: "main", Model: "Opus 5.6"})
	add("two lines", sessions.OpenSession{Label: "F1 - two", State: "blocked", Kind: "question", Message: long[:80]}, claude.Activity{Said: numbered(3)})
	add("sign-in", sessions.OpenSession{Label: "F2 - sign", State: "blocked", Kind: "auth", Message: "Sign in again"}, claude.Activity{})
	add("approval", sessions.OpenSession{Label: "F3 - approve", State: "blocked", Kind: "permission", Message: "approve Bash: " + strings.Repeat("ls -la ", 60)}, claude.Activity{Model: "Opus 5.6"})
	add("no tab", sessions.OpenSession{State: "idle", Label: "bare"}, claude.Activity{})
	add("no name", sessions.OpenSession{State: "done"}, claude.Activity{Title: longName, Text: "It is up."})
	add("long", sessions.OpenSession{Label: "F4 - " + longName, State: "working", Workers: atWork("a", "b")}, claude.Activity{Dir: "/code/shed", Branch: strings.Repeat("branch-", 30)})
	add("wide", sessions.OpenSession{Label: "F5 - " + strings.Repeat("\u7a91\u5143", 80), State: "error", Message: "API Error: 529"}, claude.Activity{})
	return look
}

// The buttons are on one line of the terminal for every session, whatever its state, its name, its place
// and what it asks, cleared or not, also while the footer says so. That is so with and without categories
// in each size that leaves the detail two lines under such a footer.
func TestTheButtonsStayOnOneLine(t *testing.T) {
	t.Parallel()
	for _, categories := range [][]string{nil, {"garden", strings.Repeat("kitchen-", 12)}} {
		m := detailBoard(t)
		m.categories = categories
		for i := range m.all {
			if len(categories) > 0 {
				m.all[i].Category = categories[i%2]
			}
		}
		m = update(m, placeLook())
		var each []model
		for i := range m.rows {
			on := m
			on.choose(i)
			each = append(each, on)
			if on.rows[i].state.clearable() {
				each = append(each, press(on, clearKey))
			}
		}
		if cleared := len(each) - len(m.rows); len(m.rows) != 15 || cleared < 5 {
			t.Fatalf("there are %d sessions, and %d cleared", len(m.rows), cleared)
		}
		for _, width := range []int{120, 150, 240} {
			for _, height := range []int{6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 18, 20, 23, 24, 25, 30, 40, 60} {
				at := map[int][]string{}
				for _, on := range each {
					on = update(on, tea.WindowSizeMsg{Width: width, Height: height})
					s, _ := on.chosenRow()
					if on.detailWidth() == 0 {
						t.Fatalf("%d columns have no detail", width)
					}
					y, wide := on.headerHeight(), on.detailWidth()-ruleWidth
					line := on.detailButtons(s, detailRoom(wide)).line()
					row := slices.Index(detailLines(on, wide, on.bodyHeight()), strings.TrimRight("  "+textOf(line), " "))
					if row < 0 {
						t.Fatalf("%s: in %d by %d there are no buttons", s.id, width, height)
					}
					y += row
					at[y] = append(at[y], fmt.Sprintf("%s (cleared %v)", s.id, s.cleared))
					if width == 150 && (height == 10 || height == 40) {
						if screen := strings.Split(ansi.Strip(on.render()), "\n"); !strings.Contains(screen[y], textOf(line)) {
							t.Errorf("%s: line %d of the terminal is %q", s.id, y, screen[y])
						}
					}
				}
				if len(at) != 1 {
					t.Errorf("in %d by %d the buttons are on several lines: %v", width, height, at)
				}
			}
		}
	}
}

// The name and the place of a session have a line each, which ends in dots where it is cut. Of the place
// the model goes first and the folder next, then the category, and the number and the tab stay. A
// session that has none of these has an empty line.
func TestTheNameAndThePlaceHaveALineEach(t *testing.T) {
	m := detailBoard(t)
	m.categories = []string{"garden"}
	for i := range m.all {
		m.all[i].Category = "the-vegetable-garden"
	}
	look := detailLook()
	look.did["s1"] = claude.Activity{Dir: "/code/refunds", Branch: "retries", Model: "Opus 5.6"}
	placed := update(m, look)
	whole := "P-001 in the-vegetable-garden   B1   refunds/ @ retries   opus 5.6"
	for width, want := range map[int]string{
		80: whole, len(whole): whole, len(whole) - 1: whole[:len(whole)-4] + "...",
		50: whole[:47] + "...", 40: whole[:37] + "...",
		37: "P-001 in the-vegetable-garden   B1...", 36: "P-001 in the-vegetable-ga...   B1...",
		33: "P-001 in the-vegetable...   B1...", 20: "P-001 in ...   B1...",
	} {
		if got := strings.TrimSpace(detailLines(placed, detailEdge+width, detailHigh)[2]); got != want {
			t.Errorf("in %d columns the place is %q, want %q", width, got, want)
		}
	}
	m = update(m, placeLook())
	for _, on := range m.rows {
		m.chosen = key(on.target)
		detail := detailLines(m, detailWide, detailHigh)
		if name := on.called(); ansi.StringWidth(name) > detailWide-detailEdge != strings.HasSuffix(detail[0], "...") ||
			!strings.HasPrefix("  "+name, strings.TrimSuffix(detail[0], "...")) || detail[3] != "" || !strings.Contains(detail[4], " enter ") {
			t.Errorf("%s: the detail starts with:\n%s", on.id, strings.Join(detail[:6], "\n"))
		}
		if on.id == "no tab" && detail[2] != "  no project" {
			t.Errorf("a session of no place has %q", detail[2])
		}
	}
}

// What a session asks is under the buttons. A detail too low for maxAskLines of it gives up the empty
// line over the buttons, the place and the state for it, one by one. Then it leaves the question out,
// and the buttons stay.
func TestAQuestionInALowDetail(t *testing.T) {
	m := update(detailBoard(t), placeLook()) // on the session in B1
	for height := 1; height <= 14; height++ {
		detail := detailLines(m, detailWide, height)
		at := m.drawDetail(detailWide, height).buttons
		rows := 0
		for _, line := range detail[at+1:] {
			if strings.Contains(line, "paint") || strings.Contains(line, "Shall") {
				rows++
			}
		}
		if want := map[bool]int{true: maxAskLines}[height >= 7]; rows != want || !strings.Contains(detail[at], answerButton) {
			t.Errorf("in %d rows the question has %d, want %d:\n%s", height, rows, want, strings.Join(detail, "\n"))
		}
	}
}

// A drag that goes past the buttons copies none of them and does not show them as selected, from either
// end. One within them copies their text. A name that is cut off is copied whole once the drag has its end.
func TestADragLeavesTheButtonsOut(t *testing.T) {
	m := update(detailBoard(t), tea.WindowSizeMsg{Width: 130, Height: 40})
	look := detailLook()
	asks := look.sessions["s7"]
	asks.Label, asks.State, asks.Kind, asks.Message = "C1 - "+longName, "blocked", "question", "Paint the fence?"
	look.sessions["s7"] = asks
	clipboard := ""
	m.opts.Copy = func(text string) error { clipboard = text; return nil }
	m = detailOn(t, update(m, look), "C1")
	left := m.listWidth() + ruleWidth + detailEdge
	_, last, end := cellOf(t, m, "Paint the fence?")
	_, _, buttons := cellOf(t, m, answerButton)
	top := m.headerHeight()
	for name, tt := range map[string]struct {
		x, y, tx, ty int
		copies       string
		shows        int
	}{
		"up to the name":           {last, end, left, top, longName + "\n\n! asks\nno project C1\n\nPaint the fence?", 4},
		"down from the name":       {left, top, last, end, longName + "\n\n! asks\nno project C1\n\nPaint the fence?", 4},
		"up to the buttons":        {last, end, left, buttons, "Paint the fence?", 1},
		"down from the buttons":    {left, buttons, last, end, "enter Answer c Clear\n\nPaint the fence?", 2},
		"the name to its end":      {left, top, m.width - 1, top, longName, 1},
		"the first word of a name": {left, top, left + 2, top, "The", 1},
	} {
		clipboard = ""
		held := dragTo(pressAt(m, tt.x, tt.y), tt.tx, tt.ty)
		if shown := selected(held); len(shown) != tt.shows {
			t.Errorf("%s: selected shows %q", name, shown)
		}
		if letGoAt(held, tt.tx, tt.ty); clipboard != tt.copies {
			t.Errorf("%s: copied %q, want %q", name, clipboard, tt.copies)
		}
	}
	if letGoAt(dragTo(pressAt(m, left, buttons), left+16, buttons), left+16, buttons); !strings.Contains(clipboard, answerButton[1:]) && !strings.Contains(clipboard, strings.TrimSpace(answerButton)) {
		t.Errorf("within the buttons: copied %q", clipboard)
	}
}
