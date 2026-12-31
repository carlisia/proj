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
	"github.com/carlisia/rex-proj/internal/project"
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
		claude.Activity{Text: long, Goal: "We build it.", Said: numbered(40), Model: "Opus 5.6"})
	add("two lines", sessions.OpenSession{Label: "F1 - two", State: "blocked", Kind: "question", Message: long[:80]}, claude.Activity{Said: numbered(3)})
	add("sign-in", sessions.OpenSession{Label: "F2 - sign", State: "blocked", Kind: "auth", Message: "Sign in again"}, claude.Activity{})
	add("approval", sessions.OpenSession{Label: "F3 - approve", State: "blocked", Kind: "permission", Message: "approve Bash: " + strings.Repeat("ls -la ", 60)}, claude.Activity{Model: "Opus 5.6"})
	add("no tab", sessions.OpenSession{State: "idle", Label: "bare"}, claude.Activity{})
	add("no name", sessions.OpenSession{State: "done"}, claude.Activity{Title: longName, Text: "It is up."})
	add("long", sessions.OpenSession{Label: "F4 - " + longName, State: "working", Workers: atWork("a", "b")}, claude.Activity{Model: strings.Repeat("a long model ", 9)})
	add("wide", sessions.OpenSession{Label: "F5 - " + strings.Repeat("\u7a91\u5143", 80), State: "error", Message: "API Error: 529"}, claude.Activity{})
	return look
}

// The buttons are on one line of the terminal for every session, whatever its state, its name, its model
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

// After the name of a session are the number of its project with the category, and its tab. Where they
// have no room the category goes first, and then the name is cut, but never to less than minNameWidth.
// What there is none of leaves no trace.
func TestWhatIsAfterTheNameInTheDetail(t *testing.T) {
	m := detailBoard(t)
	const kept = "Keep the garden shed dry all winter" // 35 columns
	of := func(name, number, category, tab string) session {
		s := session{title: name, tab: tab}
		if number != "" {
			s.project = project.Project{Dir: "/p", Name: number, Category: category}
		}
		return s
	}
	for _, tt := range []struct {
		s          session
		categories []string
		width      int
		want       string
	}{
		{of("Kiln", "P-018 Kiln", "side projects", "A10"), []string{"side projects"}, 49, "Kiln - P-018 in side projects  A10"},
		{of("Kiln", "P-018 Kiln", "side projects", "A10"), []string{"side projects"}, 34, "Kiln - P-018 in side projects  A10"},
		{of("Kiln", "P-018 Kiln", "side projects", "A10"), []string{"side projects"}, 33, "Kiln - P-018  A10"},
		{of(kept, "P-018 Kiln", "side projects", "A10"), []string{"side projects"}, 49, kept + " - P-018  A10"},
		{of(kept, "P-018 Kiln", "side projects", "A10"), []string{"side projects"}, 47, kept[:31] + "... - P-018  A10"},
		{of(kept, "P-018 Kiln", "side projects", "A10"), []string{"side projects"}, 29, kept[:13] + "... - P-018  A10"},
		{of(kept, "P-018 Kiln", "side projects", "A10"), []string{"side projects"}, 28, kept},
		{of("Kiln", "P-018 Kiln", "", "A10"), nil, 49, "Kiln - P-018  A10"},
		{of("Kiln", "P-018 Kiln", "", ""), nil, 49, "Kiln - P-018"},
		{of("Kiln", "Kiln", "side projects", "A10"), []string{"side projects"}, 49, "Kiln - in side projects  A10"},
		{of("Kiln", "Kiln", "", "A10"), nil, 49, "Kiln  A10"},
		{of("Kiln", "Kiln", "", ""), nil, 49, "Kiln"},
		{of("Kiln", "", "", "M49"), []string{"side projects"}, 49, "Kiln - no project  M49"},
		{of("Kiln", "", "", ""), nil, 49, "Kiln - no project"},
	} {
		m.categories = tt.categories
		if name, after := m.nameLine(tt.s, tt.width); name+after != tt.want {
			t.Errorf("in %d columns the line is %q, want %q", tt.width, name+after, tt.want)
		}
	}
	m = update(m, placeLook())
	for _, on := range m.rows {
		m.chosen = key(on.target)
		if detail := detailLines(m, detailWide, detailHigh); ansi.StringWidth(detail[0]) > detailWide || detail[1] == "" || detail[2] != "" || !strings.Contains(detail[3], " enter ") {
			t.Errorf("%s: the detail starts with:\n%s", on.id, strings.Join(detail[:5], "\n"))
		}
	}
}

// What a session asks is under the buttons. A detail too low for maxAskLines of it gives up the empty
// line over the buttons and the state for it, one by one. Then it leaves the question out,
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
	look.sessions["s7"], look.did["s7"] = asks, claude.Activity{Model: "Opus 5.6"}
	clipboard := ""
	m.opts.Copy = func(text string) error { clipboard = text; return nil }
	m = detailOn(t, update(m, look), "C1")
	left := m.listWidth() + ruleWidth + detailEdge
	_, last, end := cellOf(t, m, "Paint the fence?")
	_, _, buttons := cellOf(t, m, answerButton)
	_, _, top := cellOf(t, m, " - no project")
	for name, tt := range map[string]struct {
		x, y, tx, ty int
		copies       string
		shows        int
	}{
		"up to the name":           {last, end, left, top, longName + " - no project C1\n! asks opus 5.6\n\nPaint the fence?", 3},
		"down from the name":       {left, top, last, end, longName + " - no project C1\n! asks opus 5.6\n\nPaint the fence?", 3},
		"up to the buttons":        {last, end, left, buttons, "Paint the fence?", 1},
		"down from the buttons":    {left, buttons, last, end, "enter Answer c Clear\n\nPaint the fence?", 2},
		"the name to its end":      {left, top, m.width - 1, top, longName + " - no project C1", 1},
		"what is after the name":   {left + detailRoom(m.detailWidth()-ruleWidth) - len("project  C1"), top, m.width - 1, top, "project C1", 1},
		"the state but no model":   {left, top + 1, left + len("! asks"), top + 1, "! asks", 1},
		"a name but for its dots":  {left, top, left + 7, top, "The shed", 1},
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
