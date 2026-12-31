package board

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

var boardSizes = []string{
	"| | Before | After |",
	"| --- | :-: | ---: |",
	"| Size there by the start | 28 of 60 | 60 of 60 |",
	"| **Late** by `a|b` \\| more \u7a91 | 32 of 60 | 0 |",
	"| x |",
	"| y | 1 | 2 | extra |",
}

// The columns of a table line up. Where they do not fit, the widest gives way, and in less room than
// a readable column takes the cells of a row are one under another.
func TestSaidTable(t *testing.T) {
	line := func(n int) string { return "~" + strings.Repeat("\u2500", n) + "~" }
	for name, tt := range map[string]struct {
		m     model
		said  []string
		width int
		want  []string
	}{
		"wide": {model{}, boardSizes, 60, []string{
			"                          *Before*      *After*",
			line(50),
			"Size there by the start  28 of 60  60 of 60",
			"*Late* by `a|b` | more \u7a91  32 of 60         0",
			"x",
			"y                           1             2  extra",
		}},
		"on a band": {model{background: color.Black}, boardSizes[:4], 60, []string{
			"                          *Before*      *After*",
			line(43),
			"Size there by the start  28 of 60  60 of 60",
			"*Late* by [a|b] | more \u7a91    32 of 60         0",
		}},
		"narrow": {model{}, boardSizes[:4], 34, []string{
			"                 *Before*      *After*",
			line(34),
			"Size there by   28 of 60  60 of 60",
			"the start",
			"",
			"*Late* by `a|b`   32 of 60         0",
			"| more \u7a91",
		}},
		"too narrow": {model{}, boardSizes[:4], 28, []string{
			"Size there by the start",
			"*Before**: *28 of 60",
			"*After**: *60 of 60",
			"",
			"*Late* by `a|b` | more \u7a91",
			"*Before**: *32 of 60",
			"*After**: *0",
		}},
		"a long cell too narrow": {model{}, []string{"| What | Why: |", "|-|-|", "| a kiln that is hot | the glaze has to be dry |"}, 20, []string{
			"*What**: *a kiln that",
			"  is hot",
			"*Why:** *the glaze has",
			"  to be dry",
		}},
		"a heading alone too narrow": {model{}, []string{"| one long heading | another long one |", "|-|-|"}, 20, []string{"*one long heading*", "*another long one*"}},
		"in a list":                  {model{}, []string{"- so:", "  | a | b |", "  |---|---|", "  | 1 | 2 |", "- and"}, 40, []string{"- so:", "  *a*  *b*", "  " + line(4), "  1  2", "- and"}},
		"no table":                   {model{}, []string{"| a | b |", "| 1 | and more than fits |"}, 20, []string{"| a | b |", "| 1 | and more th..."}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, line := range tt.m.saidLines(tt.said, tt.width).lines {
				got = append(got, marked(line))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// At every width no row goes past it, and every cell is there whole.
func TestATableLosesNothing(t *testing.T) {
	said := slices.Concat([]string{"Before it."}, boardSizes, []string{"", "After it."})
	table := claude.TableAt(said, claude.Fences(said), 1)
	for width := 14; width <= 80; width++ {
		laid := (model{}).saidLines(said, width)
		if len(laid.rows) != len(laid.lines) || laid.rows[len(laid.rows)-1].line != len(said)-1 {
			t.Fatalf("in %d: %d rows for %d lines, the last of line %d", width, len(laid.rows), len(laid.lines), laid.rows[len(laid.rows)-1].line)
		}
		cells := map[[2]int]string{}
		for i, line := range laid.lines {
			if w := spanWidth(line); w > width {
				t.Errorf("in %d a row is %d wide: %q", width, w, marked(line))
			}
			row := laid.rows[i]
			for _, c := range row.cells {
				at := [2]int{row.row, c.col}
				cells[at] += c.after + c.text
				if shown := ansi.Cut(marked(plainSpans(line)), c.at, c.at+ansi.StringWidth(c.text)); shown != c.text {
					t.Errorf("in %d the row shows %q where it is to have %q", width, shown, c.text)
				}
				if want := said[row.line]; !strings.Contains(want, strings.Fields(c.text + " |")[0]) && c.own == 0 && c.after == "" {
					t.Errorf("in %d %q is not of the line %q", width, c.text, want)
				}
			}
		}
		for r, row := range table.Rows {
			for c, cell := range row {
				var want string
				for _, s := range dressed(cell, normal, nil, nil) {
					want += s.text
				}
				if got := cells[[2]int{r, c}]; !strings.HasSuffix(got, want) && (r > 0 || got != "") {
					t.Errorf("in %d the cell %d of row %d reads %q, want %q", width, c, r, got, want)
				}
			}
		}
	}
}

// plainSpans is a line without its styles.
func plainSpans(line []span) []span {
	var text strings.Builder
	for _, s := range line {
		text.WriteString(unmarked(s.text))
	}
	return []span{{text.String(), normal}}
}

// A drag over a table copies its rows with a tab between the cells. Within a cell it copies the text
// that it went over, and past one the cells or the rows whole.
func TestADragCopiesATable(t *testing.T) {
	said := []string{
		"Measured, all of it:",
		"",
		"| | Before | After |",
		"| --- | --- | ---: |",
		"| Size there by the start | 28 of 60 | 60 of 60 |",
		"| Late by a long while, since the app has the size for it only once the command has ended or has given it up, and that comes late | 32 of 60 | 0 |",
		"| Vases | | hot |",
		"",
		"That is all.",
	}
	late := strings.TrimSpace(strings.Split(said[5], "|")[1])
	const heading, size, vases = "\tBefore\tAfter", "Size there by the start\t28 of 60\t60 of 60", "Vases\t\thot"
	m, clipboard := copyBoard(t, said...)
	narrow, clipboardOf := copyBoard(t,
		"Of the kiln:", "",
		"| Step | Before it | After it | Who does it |", "|-|-|-|-|",
		"| Glaze the pots | They are dry and dusted | They dry again | Whoever has made them |",
		"| Fire the kiln | The door is shut, the shelves are in and nobody has left a pot of paint on any one of them | | Ada |",
		"", "That is all.")
	for width := 160; narrow.detailWidth() > minDetailWidth; width-- {
		narrow = update(narrow, tea.WindowSizeMsg{Width: width, Height: 60})
	}
	const steps, glaze = "Step\tBefore it\tAfter it\tWho does it", "Glaze the pots\tThey are dry and dusted\tThey dry again\tWhoever has made them"
	const shut = "The door is shut, the shelves are in and nobody has left a pot of paint on any one of them"
	for name, tt := range map[string]struct {
		m        model
		from, to string
		copies   string
	}{
		"the table":                    {m, "Before", "hot", strings.Join([]string{heading, size, late + "\t32 of 60\t0", vases}, "\n")},
		"a word of a cell":             {m, "there", "there", "there"},
		"one row":                      {m, "Size", "60 of 60", size},
		"two cells":                    {m, "28 of", "60 of 60", "28 of 60\t60 of 60"},
		"a wrapped cell":               {m, "Late by", "late", late},
		"part of a wrapped cell":       {m, "since the app", "late", late[strings.Index(late, "since"):]},
		"a row by its first line":      {m, "Late by", "32 of 60", late + "\t32 of 60"},
		"from the text over it":        {m, "all of it", "28 of", "all of it:\n\n" + heading + "\n" + size},
		"to the text under it":         {m, "Vases", "That is", vases + "\n\nThat is"},
		"one under another":            {narrow, "Glaze", "Ada", steps + "\n" + glaze + "\nFire the kiln\t" + shut + "\t\tAda"},
		"a cell under its heading":     {narrow, "They are", "dusted", "They are dry and dusted"},
		"a cell with its heading":      {narrow, "Before it: They", "dusted", "Before it: They are dry and dusted"},
		"a wrapped cell under its own": {narrow, "The door", "of them", shut},
		"cells of a row":               {narrow, "dry and", "again", "They are dry and dusted\tThey dry again"},
	} {
		x, _, y := cellOf(t, tt.m, tt.from)
		_, last, end := cellOf(t, tt.m, tt.to)
		for _, up := range []bool{false, true} {
			*clipboard, *clipboardOf = "", ""
			ax, ay, bx, by := x, y, last, end
			if up {
				ax, ay, bx, by = bx, by, ax, ay
			}
			held := dragTo(dragTo(pressAt(tt.m, ax, ay), ax+1, ay), bx, by)
			if plain, was := ansi.Strip(held.render()), ansi.Strip(tt.m.render()); plain != was {
				t.Errorf("%s: the selection changes the text of the board", name)
			}
			shown := strings.Join(selected(held), "\n")
			if strings.Contains(shown, "\u2500") || shown == "" || strings.Contains(shown, "After it:") != strings.HasPrefix(tt.copies, steps) {
				t.Errorf("%s: what shows as selected is %q", name, shown)
			}
			if letGoAt(held, bx, by); *clipboard+*clipboardOf != tt.copies {
				t.Errorf("%s, up %v: copied %q\nwant %q", name, up, *clipboard+*clipboardOf, tt.copies)
			}
		}
	}

	// The line under the heading and the space beside a cell are no text.
	x, _, y := cellOf(t, m, "Before")
	*clipboard = "as it was"
	letGoAt(dragTo(pressAt(m, x, y+1), x+3, y+1), x+3, y+1)
	if *clipboard != "as it was" {
		t.Errorf("the line under the heading is copied as %q", *clipboard)
	}
}

// Some emoji take more columns in two styles than in one, so a cell can end past its column.
func TestATableWithEmojiInTwoStyles(t *testing.T) {
	cell := strings.Repeat("`\U0001f44d`\U0001f3fd", 8)
	said := []string{"| a | b |", "| - | - |", "| " + cell + " | " + cell + " |"}
	for width := 14; width <= 80; width++ {
		if len((model{background: color.Black}).saidLines(said, width).lines) == 0 {
			t.Errorf("in %d there are no lines", width)
		}
	}
}
