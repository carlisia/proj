package board

import (
	"image/color"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// Links, quotes, task lists, rules, struck text, entities and breaks are drawn as what they say.
func TestSaidMarkdown(t *testing.T) {
	const bar, fence = "~\u2502~ ", "```"
	rule := func(n int) string { return "~" + strings.Repeat("\u2500", n) + "~" }
	for name, tt := range map[string]struct {
		said  []string
		width int
		want  []string
	}{
		"links":                 {[]string{"See [the log](https://a.io/x), ![a chart](c.png)."}, 60, []string{"See _the log_, _a chart_."}},
		"an address":            {[]string{"At https://a.io/one/two/three/four now."}, 20, []string{"At", "_https://a.io/one/two_", "_/three/four_ now."}},
		"a named address":       {[]string{"See [the log][1].", "", "[1]: https://a.io"}, 60, []string{"See _the log_.", "", "[1]: _https://a.io_"}},
		"in a heading":          {[]string{"## ~~Old~~ [new](x) &amp; #1"}, 60, []string{"*=Old=** **_new_** & #1*"}},
		"a number":              {[]string{"#12 is in."}, 60, []string{"#12 is in."}},
		"a quote":               {[]string{"> It is *so*", ">", "> - an item that is long", "after"}, 20, []string{bar + "It is /so/", bar, bar + "- an item that is", bar + "  long", "after"}},
		"a quote in a quote":    {[]string{"> one", ">> two", "> > - [x] three"}, 40, []string{bar + "one", bar + bar + "two", bar + bar + "~[x]~ three"}},
		"code in a quote":       {[]string{"> " + fence, "> > a", "> " + fence, "> `b`"}, 40, []string{bar + "  > a", bar + "`b`"}},
		"a quote in a list":     {[]string{"- > one", "  > two"}, 40, []string{"- " + bar + "one", "  " + bar + "two"}},
		"a table in a quote":    {[]string{"> | a | b |", "> |---|---|", "> | [c](x) | d<br>e |"}, 40, []string{bar + "*a*  *b*", bar + rule(4), bar + "_c_  d", bar + "   e"}},
		"a rule in a quote":     {[]string{"> a", "> ***"}, 20, []string{bar + "a", bar + rule(18)}},
		"a quote without room":  {[]string{"> > one and two"}, 17, []string{"one and two"}},
		"no quote":              {[]string{"a > b, if x > 1"}, 40, []string{"a > b, if x > 1"}},
		"tasks":                 {[]string{"- [ ] one that is so long", "  * [x] done", "1. [X] two", "[x] none"}, 20, []string{"[ ] one that is so", "    long", "  ~[x]~ done", "1. ~[X]~ two", "[x] none"}},
		"rules":                 {[]string{"a", "", "---", "b", "***", "___"}, 20, []string{"a", "", rule(20), "b", rule(20), rule(20)}},
		"a line under a line":   {[]string{"One", "two", "---", "Three", "===", "==="}, 20, []string{"*One*", "*two*", "*Three*", "==="}},
		"a line under an item":  {[]string{"- one", "---"}, 20, []string{"- one", rule(20)}},
		"struck text":           {[]string{"~~a b~~ in ~/code, ~5 lines"}, 40, []string{"=a b= in ~/code, ~5 lines"}},
		"entities":              {[]string{"a &lt;b&gt; &amp;&nbsp;c <name>"}, 40, []string{"a <b> &\u00a0c <name>"}},
		"a break":               {[]string{"- one<br>two", "a<br/><br>b"}, 40, []string{"- one", "  two", "a", "", "b"}},
		"nothing of it in code": {[]string{fence, "> [a](b) ~~c~~ &amp; <br>", "---", "- [ ] d", fence, "`[a](b) &amp; ~~c~~`"}, 40, []string{"  > [a](b) ~~c~~ &amp; <br>", "  ---", "  - [ ] d", "`[a](b) &amp; ~~c~~`"}},
		"after a backslash":     {[]string{`\> a`, `\- [ ] b`, `\~~c~~ \[d](e) \---`}, 40, []string{"> a", "- [ ] b", "~~c~~ [d](e) \\---"}},
		"in no table":           {[]string{"| [a](x)<br>b ~~c~~ |"}, 40, []string{"| _a_ b =c= |"}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, line := range (model{}).saidLines(tt.said, tt.width).lines {
				got = append(got, marked(line))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// Whatever a message has, no row is wider than the text, and each is of a line of the message.
func TestSaidMarkdownKeepsTheWidth(t *testing.T) {
	parts := []string{
		"> ", ">", "- ", "1. ", "[ ] ", "[x] ", "---", "***", "===", "```", "| a | b |", "|---|---|", "| ", "# ", "~~", "**", "*", "_", "`",
		"<br>", "&amp;", "&nbsp;", "[", "]", "(", ")", "[a](b)", "![c](d)", "[e][1]", "[1]: x", "https://a.io/b_c", "<", "\\", " ", "  ", "word", "a longer one", "\u7a91", "\u2502",
	}
	random := rand.New(rand.NewSource(1))
	for range 4000 {
		said := make([]string, 1+random.Intn(8))
		for i := range said {
			for range random.Intn(9) {
				said[i] += parts[random.Intn(len(parts))]
			}
			said[i] = strings.TrimRight(said[i], " ")
		}
		width := 14 + random.Intn(40)
		m := model{}
		if random.Intn(2) == 0 {
			m.background = color.Black
		}
		laid := m.saidLines(said, width)
		if len(laid.rows) != len(laid.lines) {
			t.Fatalf("%q in %d: %d rows for %d lines", said, width, len(laid.rows), len(laid.lines))
		}
		was := 0
		for i, line := range laid.lines {
			if w := spanWidth(line); w > width || strings.Contains(textOf(line), "\n") {
				t.Fatalf("%q in %d: the row %q is %d wide", said, width, marked(line), w)
			}
			if at := laid.rows[i].line; at < was || at >= len(said) {
				t.Fatalf("%q in %d: the row %q is of line %d, after one of %d", said, width, marked(line), at, was)
			}
			was = laid.rows[i].line
		}
	}
}

// What is copied is the text as it shows, without what the board draws beside it.
func TestADragCopiesMarkdown(t *testing.T) {
	said := []string{
		"Top [the log](https://a.io/x) at https://a.io/one/that-is-so-long/that-no-row/has-the-room/for-the-whole/of-it-at-once/and-so-it-wraps/before-its/last-part.",
		"",
		"> A quote that is so long that the detail needs more than one row for it, since nobody would read a row as wide as that one is.",
		">",
		"> ```",
		"> a  &amp;\tb",
		"> ```",
		"> > inner",
		"",
		"---",
		"- [x] done, ~~not~~ &lt;yes&gt;",
		"- [ ] open",
		"",
		"| One | Two |",
		"|---|---|",
		"| [a](x)<br>b | c &amp; d |",
		"",
		"End",
	}
	quote := strings.TrimPrefix(said[2], "> ")
	m, clipboard := copyBoard(t, said...)
	for name, tt := range map[string]struct{ from, to, copies string }{
		"a link":                {"the log", "the log", "the log"},
		"an address":            {"https://a.io/one", "last-part", strings.TrimSuffix(said[0][strings.Index(said[0], "https://a.io/one"):], ".")},
		"a quote":               {"\u2502 A quote", "as that one is.", quote},
		"a quote to its end":    {"A quote", "inner", quote + "\n\na  &amp;\tb\ninner"},
		"tasks after a rule":    {"inner", "open", "inner\n\n[x] done, not <yes>\n[ ] open"},
		"the rule on its own":   {"\u2500\u2500\u2500", "\u2500\u2500\u2500", ""},
		"the line of the quote": {"\u2502 A", "\u2502 A", "A"},
	} {
		x, _, y := cellOf(t, m, tt.from)
		_, last, end := cellOf(t, m, tt.to)
		for _, up := range []bool{false, true} {
			*clipboard = ""
			ax, ay, bx, by := x, y, last, end
			if up {
				ax, ay, bx, by = bx, by, ax, ay
			}
			held := dragTo(dragTo(pressAt(m, ax, ay), ax+1, ay), bx, by)
			if shown := strings.Join(selected(held), ""); strings.ContainsAny(shown, "\u2502\u2500") {
				t.Errorf("%s: what the board draws shows as selected: %q", name, shown)
			}
			if letGoAt(held, bx, by); *clipboard != tt.copies {
				t.Errorf("%s, up %v: copied %q\nwant %q", name, up, *clipboard, tt.copies)
			}
		}
	}

	// A cell that breaks has two lines, and one with a space in a row of cells.
	x, _, y := cellOf(t, m, "a    ")
	*clipboard = ""
	if letGoAt(dragTo(pressAt(m, x, y), x, y+1), x, y+1); *clipboard != "a\nb" {
		t.Errorf("a cell that breaks: copied %q", *clipboard)
	}
	_, last, _ := cellOf(t, m, "c & d")
	*clipboard = ""
	if letGoAt(dragTo(pressAt(m, x, y), last, y), last, y); *clipboard != "a b\tc & d" {
		t.Errorf("a row whose cell breaks: copied %q", *clipboard)
	}
}

// The cells of a table in a quote are copied from where they show, beside the line of the quote.
func TestADragCopiesATableInAQuote(t *testing.T) {
	m, clipboard := copyBoard(t, "Of the kiln:", "", "> > | Pot | Shelf |", "> > |---|---|", "> > | Vase | upper |", "> > | Bowl | lower |", "", "End")
	for _, tt := range []struct{ from, to, copies string }{
		{"Vase", "Vase", "Vase"},
		{"upper", "upper", "upper"},
		{"Vase", "upper", "Vase\tupper"},
		{"Pot", "lower", "Pot\tShelf\nVase\tupper\nBowl\tlower"},
	} {
		x, _, y := cellOf(t, m, tt.from)
		_, last, end := cellOf(t, m, tt.to)
		*clipboard = ""
		held := dragTo(dragTo(pressAt(m, x, y), x+1, y), last, end)
		if shown := selected(held); len(shown) == 1 && strings.Join(strings.Fields(shown[0]), "\t") != tt.copies {
			t.Errorf("from %s to %s: %q shows as selected", tt.from, tt.to, shown)
		}
		if letGoAt(held, last, end); *clipboard != tt.copies {
			t.Errorf("from %s to %s: copied %q, want %q", tt.from, tt.to, *clipboard, tt.copies)
		}
	}
}
