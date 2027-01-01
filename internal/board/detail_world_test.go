package board

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// The detail's tests draw it in a width of detailWide, and in a height of detailHigh, or of
// detailTall where the message of the first session is to be whole. A test of another size
// names it.
const detailWide, detailHigh, detailTall = 61, 22, 30

// detailLook is what Rex and Claude Code say about the sessions of the detail's world: three
// of projects, and five of none. Three need the user, one is unread, two work, one is idle,
// and one has reported nothing.
func detailLook() sessionsMsg {
	return sessionsMsg{
		sessions: map[string]sessions.OpenSession{
			"s1": {Label: "B1 - P-001 Garden shed", State: "blocked", Kind: "question", Message: "Paint it green?"},
			"s2": {Label: "A2 - P-002 Bread", State: "working"},
			"s4": {Label: "A10 - P-004 Kiln", State: "done"},
			"s5": {Label: "A1 - tax forms", State: "idle"},
			"s6": {
				Label: "AA1 - seed list", State: "working",
				Workers: append(atWork("watch the tray", "npm run dev"),
					sessions.Worker{Name: "count the seeds", State: "blocked", Note: "approve Bash: ls"},
					sessions.Worker{Name: "sort the packets", State: "idle"}),
			},
			"s7": {Label: "C1 - fence quote", State: "error", Message: "API Error: 529"},
			"s8": {Label: "D1 - recipe book", State: string(stateCommit), Message: "feat: Add the index"},
			"s9": {Label: "E1 - old notes"},
		},
		did: map[string]claude.Activity{
			"s1": {Text: "Paint it green?", Goal: "We're building the shed from the kit.", Said: []string{
				"## The shed", "", "The kit has two paints:", "", "| paint | coats |", "| green | 2 |", "",
				"```", "paint --color green --coats 2 --surface the-whole-shed-inside-and-out-and-then-the-door", "```", "",
				"Paint it green?",
			}},
			"s2": {Text: "Kneading now.", Said: []string{"Kneading now."}, Steps: []claude.Step{{Text: "Read recipe.md"}}},
			"s4": {Text: "The kiln is booked for Friday.", Said: []string{"The kiln is booked for Friday."}},
			"s5": {Goal: "We filed the forms."},
			"s6": {Dir: "/code/seeds", Branch: "main"},
		},
	}
}

// idleRevealed returns the board with the idle workers revealed, as idleKey leaves them.
func idleRevealed(m model) model {
	m.revealsIdle = true
	return m
}

// detailBoard returns the detail's world: a board of four projects with the sessions of
// detailLook open, and the one in tab B1 selected, which asks a question.
func detailBoard(t *testing.T) model {
	t.Helper()
	m, _ := newBoard(t, map[string]string{
		"P-001 Garden shed": "active", "P-002 Bread": "active", "P-003 Bike": "backlog", "P-004 Kiln": "waiting",
	}, Options{
		SeenFile: filepath.Join(t.TempDir(), "seen.json"),
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
	})
	for i, p := range m.all {
		if p.Name != "P-003 Bike" {
			m.all[i].Session = "s" + p.Name[4:5]
		}
	}
	if m = update(m, detailLook()); m.view != sessionsView {
		t.Fatalf("the detail's world comes up on view %d", m.view)
	}
	return detailOn(t, m, "B1")
}

// detailOn returns a board with the session of a tab selected: the one that the detail is
// of. It fails the test for a tab that no session of the board is in.
func detailOn(t *testing.T, m model, tab string) model {
	t.Helper()
	for _, s := range m.rows {
		if s.tab == tab {
			m.chosen = key(s.target)
			return m
		}
	}
	t.Fatalf("the detail's world has no session in tab %s", tab)
	return m
}

// detailLines draws the detail of the selected session in a width and a height, and returns
// its lines as text: each without its styles, and without the spaces that end it.
func detailLines(m model, width, height int) []string {
	var lines []string
	drawn := m.drawDetail(width, height).lines
	for _, line := range drawn {
		lines = append(lines, strings.TrimRight(ansi.Strip(line), " "))
	}
	return lines
}

// detailDrawn draws the detail of the selected session in a width and a height, and returns
// it as the terminal gets it, with its styles.
func detailDrawn(m model, width, height int) string {
	drawn := m.drawDetail(width, height).lines
	return strings.Join(drawn, "\n")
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
	at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, "  "+label+"  ") })
	if at < 0 {
		return nil
	}
	// The text starts where that of the first row does.
	column := len(detail[at]) - len(strings.TrimLeft(detail[at][detailEdge+len(label):], " "))
	var rows []string
	indent := strings.Repeat(" ", column)
	for i, line := range detail[at:] {
		if line == "" && at+i+1 < len(detail) && strings.HasPrefix(detail[at+i+1], indent) {
			rows = append(rows, "")
			continue
		}
		if len(line) < column {
			break
		}
		rows = append(rows, line[column:])
	}
	return rows
}

// buttonsText is the line of the detail with the buttons of a session that waits for an answer.
const buttonsText = "  " + " enter" + answerButton + "   p Project   c Clear   R Fresh"

// buttonsRow is where the buttons are in a detail of 7 rows or more.
func buttonsRow(height int) int {
	if height >= roomyDetail {
		return 4
	}
	return min(3, height-6)
}

// buttonsOf returns the line of the detail that has its buttons.
func buttonsOf(m model, width, height int) string {
	at := m.drawDetail(width, height).buttons
	return detailLines(m, width, height)[at]
}

// atEnd is a row of what a session runs, in the detail of the detail's world, that has the model of
// a worker at its right end.
func atEnd(text, model string) string {
	return text + strings.Repeat(" ", detailWide-detailEdge-labelColumn-len(text)-len(model)) + model
}

// saidText returns the rows that the detail has under the heading of the latest message, past the
// empty one there, and how many lines the heading says come earlier. It fails the test for a
// heading without an empty row on each side.
func saidText(t *testing.T, detail []string) (rows []string, earlier int) {
	t.Helper()
	at := slices.IndexFunc(detail, func(line string) bool { return strings.HasPrefix(line, "  "+saidHeading) })
	if at < 0 {
		return nil, 0
	}
	if detail[at-1] != "" || at+1 < len(detail) && detail[at+1] != "" {
		t.Fatalf("the heading of the message is not apart:\n%s", strings.Join(detail, "\n"))
	}
	_, _ = fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(detail[at], "  "+saidHeading)), "%d earlier line", &earlier)
	for _, line := range detail[min(at+2, len(detail)):] {
		rows = append(rows, strings.TrimPrefix(line, "  "))
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows, earlier
}

// marked writes spans as text, with marks for the styles that dress it: slanted between
// slashes, bold between stars, dim between tildes, underlined between underscores, and struck
// through between equals signs.
func marked(spans []span) string {
	var text strings.Builder
	for _, s := range spans {
		open, shut := "", ""
		for _, dress := range []struct {
			on   bool
			mark string
		}{{s.style.GetItalic(), "/"}, {s.style.GetBold(), "*"}, {s.style.GetFaint(), "~"}, {s.style.GetUnderline(), "_"}, {s.style.GetStrikethrough(), "="}} {
			if dress.on {
				open, shut = open+dress.mark, dress.mark+shut
			}
		}
		// What is on a ground of its own is between brackets.
		if hasBackground(s.style) {
			open, shut = "["+open, shut+"]"
		}
		text.WriteString(open + unmarked(s.text) + shut)
	}
	return text.String()
}
