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

// What a message emphasises is slanted, without the marks that say so. A mark that sets
// nothing off stays: that of a list, of a name, of a glob. Code is as it was written.
func TestSaidEmphasis(t *testing.T) {
	fence := "```"
	for name, tt := range map[string]struct {
		said []string
		want []string
	}{
		"an aside in asterisks":    {[]string{"Done. *(More on that later.)*"}, []string{"Done. /(More on that later.)/"}},
		"a word in underscores":    {[]string{"It is _not_ merged."}, []string{"It is /not/ merged."}},
		"strong":                   {[]string{"**Next:** merge it."}, []string{"*Next:* merge it."}},
		"strong and slanted":       {[]string{"***Stop.*** Read _**this**_."}, []string{"/*Stop.*/ Read /*this*/."}},
		"a bullet of an asterisk":  {[]string{"* one", "* *two*"}, []string{"* one", "* /two/"}},
		"a bullet of a dash":       {[]string{"- one", "  - _two_"}, []string{"- one", "  - /two/"}},
		"a numbered item":          {[]string{"1. *one*"}, []string{"1. /one/"}},
		"a name with underscores":  {[]string{"I renamed read_file and _write_file."}, []string{"I renamed read_file and _write_file."}},
		"a glob":                   {[]string{"Apply 0*.patch and *.diff, 2*3 times."}, []string{"Apply 0*.patch and *.diff, 2*3 times."}},
		"a code span":              {[]string{"Run `go test ./... -run _x_` and *wait*."}, []string{"Run `go test ./... -run _x_` and /wait/."}},
		"a fenced block":           {[]string{fence, "x := *p + _y_", fence}, []string{"  x := *p + _y_"}},
		"a heading":                {[]string{"## The *one* thing"}, []string{"*The */*one*/* thing*"}},
		"a row of a table":         {[]string{"| *a* | b_c |"}, []string{"| /a/ | b_c |"}},
		"a mark without a partner": {[]string{"An *open mark, and 5 * 3."}, []string{"An *open mark, and 5 * 3."}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, line := range (model{}).saidLines(tt.said, 60).lines {
				got = append(got, marked(line))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	// Slanted text that takes more than a line is slanted on each, and breaks where plain
	// text does.
	long := "The plan holds. *(One thing to know: the second step waits on the first, and the third on both.)* That is all."
	var got, text []string
	for _, line := range (model{}).saidLines([]string{long}, 40).lines {
		got, text = append(got, marked(line)), append(text, strings.ReplaceAll(marked(line), "/", ""))
	}
	want := []string{
		"The plan holds. /(One thing to know: the/",
		"/second step waits on the first, and the/",
		"/third on both.)/ That is all.",
	}
	if plain := strings.Split(ansi.Wrap(undressed(long), 40, ""), "\n"); !slices.Equal(got, want) || !slices.Equal(text, plain) {
		t.Errorf("got %q, want %q, with the breaks of %q", got, want, plain)
	}
	// A table is cut off at the width with its styles.
	if got := marked(clip(dressed("| *slanted* | and a long cell |", normal, nil, nil), 20)); got != "| /slanted/ | and a..." {
		t.Errorf("a row cut off reads %q", got)
	}

	// The detail draws it so, and says a message once that is the question alone.
	m := detailBoard(t)
	look := detailLook()
	did := look.did["s1"]
	did.Said = []string{"The shed is up. *(The door sticks.)*", "", "Paint it _green_?"}
	look.did["s1"] = did
	m = update(m, look)
	if drawn := detailDrawn(m, detailWide, detailHigh); !strings.Contains(drawn, "\x1b[3m(The door sticks.)\x1b[m") || strings.Contains(ansi.Strip(drawn), "*(The") ||
		!strings.Contains(ansi.Strip(drawn), "Paint it green?") {
		t.Errorf("the detail draws the message as:\n%q", strings.Join(detailLines(m, detailWide, detailHigh), "\n"))
	}
	did.Said, did.Text = []string{"Paint it _green_?"}, "Paint it green?"
	look.did["s1"] = did
	if detail := strings.Join(detailLines(update(m, look), detailWide, detailHigh), "\n"); strings.Contains(detail, saidHeading) {
		t.Errorf("a message that is the question alone is said twice:\n%s", detail)
	}
}

// The latest message is under its heading as any text of the detail is: at the same edge, with no
// mark before it, and in the terminal's own ink.
func TestSaidIsPlain(t *testing.T) {
	m := detailBoard(t)
	for name, on := range map[string]model{"an unknown background": m, "a known one": update(m, tea.BackgroundColorMsg{Color: color.Black})} {
		drawn := strings.Split(detailDrawn(on, detailWide, detailTall), "\n")
		for text, attributes := range map[string]string{"  The shed": "1 ", "  The kit has two paints:": ""} {
			at := slices.IndexFunc(drawn, func(line string) bool { return strings.TrimRight(ansi.Strip(line), " ") == text })
			if at < 0 {
				t.Fatalf("on %s no line reads %q:\n%s", name, text, ansi.Strip(strings.Join(drawn, "\n")))
			}
			if c := screenCells(drawn[at])[0][detailEdge]; c != (cell{text: "T", attributes: attributes}) {
				t.Errorf("on %s %q starts with %+v", name, text, c)
			}
		}
	}
}

// Code in a message is as bright as the text around it, and on a band: a code span as wide
// as its text, and a fenced block as wide as the text goes. Without a band, a block is
// indented, and a span keeps its marks.
func TestSaidCode(t *testing.T) {
	fence := "```"
	said := []string{
		"Run `go test ./...` and **`make lint`**, then _read `x_y`_.",
		fence + "sh",
		"go test ./... -run TestOneWithAVeryLongNameThatGoesOn",
		"",
		"  make lint",
		fence,
		"| `a` | b |",
	}
	on := model{background: color.Black}
	var got []string
	for _, line := range on.saidLines(said, 40).lines {
		got = append(got, marked(line))
	}
	want := []string{
		"Run [go test ./...] and [*make lint*], then",
		"/read /[/x_y/].",
		"[  go test ./... -run TestOneWithAVer... ]",
		"[                                        ]",
		"[    make lint                           ]",
		"| [a] | b |",
	}
	if !slices.Equal(got, want) {
		t.Errorf("on a known background:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range on.saidLines(said, 40).lines {
		for _, s := range line {
			if s.style.GetFaint() {
				t.Errorf("%q is dim", s.text)
			}
		}
	}
	// The band is the gray of the board on the terminal's background, and fills its line.
	block := on.saidLines(said[1:6], 40).lines
	if ground := block[0][0].style.GetBackground(); ground != on.mix(on.ink(gray), codeShare) || spanWidth(block[0]) != 40 {
		t.Errorf("the band is %v, %d wide", ground, spanWidth(block[0]))
	}

	got = nil
	for _, line := range (model{}).saidLines(said, 40).lines {
		got = append(got, marked(line))
	}
	want = []string{
		"Run `go test ./...` and *`make lint`*,",
		"then /read //`x_y`/.",
		"  go test ./... -run TestOneWithAVery...",
		"",
		"    make lint",
		"| `a` | b |",
	}
	if !slices.Equal(got, want) {
		t.Errorf("on an unknown background:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A fenced block goes on to its own end, whatever fences it shows, and the text after it is text.
func TestSaidBlockThatShowsFences(t *testing.T) {
	said := []string{"````md", "```sh", "fire the *kiln*", "````", "", "Is it *hot*?"}
	var got []string
	for _, line := range (model{}).saidLines(said, 40).lines {
		got = append(got, marked(line))
	}
	if want := []string{"  ```sh", "  fire the *kiln*", "", "Is it /hot/?"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A line of a message that takes more than one row goes on under its text: past the mark
// of a list item, and past its indent.
func TestSaidHangingIndent(t *testing.T) {
	said := []string{
		"A paragraph that is long enough to wrap starts each of its rows at the edge.",
		"- A bullet whose text is long enough to wrap goes on under its text.",
		"* So does one with an *asterisk for a mark*, slanted text and all.",
		"  - A nested one goes on under its own text, further in.",
		"    More of the nested item, on a line of its own in the message.",
		"1. A numbered item goes on past its number and the dot.",
		"12) And a longer number takes its item further in still.",
		"- [ ] A task goes on under its text, and has no mark of a list.",
		"-not a list item, since nothing parts the dash from the text of it.",
	}
	var got []string
	for _, line := range (model{}).saidLines(said, 40).lines {
		got = append(got, marked(line))
	}
	want := []string{
		"A paragraph that is long enough to wrap",
		"starts each of its rows at the edge.",
		"- A bullet whose text is long enough to",
		"  wrap goes on under its text.",
		"* So does one with an /asterisk for a/",
		"  /mark/, slanted text and all.",
		"  - A nested one goes on under its own",
		"    text, further in.",
		"    More of the nested item, on a line",
		"    of its own in the message.",
		"1. A numbered item goes on past its",
		"   number and the dot.",
		"12) And a longer number takes its item",
		"    further in still.",
		"[ ] A task goes on under its text, and",
		"    has no mark of a list.",
		"-not a list item, since nothing parts",
		"the dash from the text of it.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range got {
		if w := ansi.StringWidth(strings.NewReplacer("/", "").Replace(line)); w > 40 {
			t.Errorf("%q is %d wide", line, w)
		}
	}
	// A line with too little room beside its indent wraps from the edge.
	deep := strings.Repeat(" ", 26) + "- far in, with a text that is long"
	got = nil
	for _, line := range (model{}).saidLines([]string{deep}, 40).lines {
		got = append(got, marked(line))
	}
	if want := strings.Split(ansi.Wrap(deep, 40, ""), "\n"); !slices.Equal(got, want) || len(got) < 2 {
		t.Errorf("a line far in: got %q, want %q", got, want)
	}
}

// A dash with a space on each side can fall just past the end of a row. The row is as wide as the
// others all the same, or the detail would cut words off it.
func TestSaidDashAtTheEndOfARow(t *testing.T) {
	const said = "The kiln is hot, the door is shut and the glaze is dry - shall I fire it - or wait?"
	for width := 16; width <= len(said); width++ {
		var got []string
		for _, line := range (model{}).saidLines([]string{said}, width).lines {
			if spanWidth(line) > width {
				t.Errorf("a row of %d is %d wide: %q", width, spanWidth(line), marked(line))
			}
			got = append(got, marked(line))
		}
		if whole := strings.Join(got, " "); whole != said {
			t.Errorf("in rows of %d it says %q", width, whole)
		}
	}

	m, look := detailBoard(t), detailLook()
	did := look.did["s1"]
	did.Said = []string{strings.Repeat("a", maxDetailText-7) + " kilns - and more."}
	look.did["s1"] = did
	if drawn := ansi.Strip(detailDrawn(update(m, look), 2*maxDetailText, detailTall)); !strings.Contains(drawn, " kilns") || !strings.Contains(drawn, "- and more.") {
		t.Errorf("the detail draws:\n%s", drawn)
	}
}

// The titles and the questions of the cards are broken by the same rule.
func TestWrapDashAtTheEndOfALine(t *testing.T) {
	const text = "The kiln is hot and the glaze is dry - shall I fire it - or wait?"
	for width := 16; width <= len(text); width++ {
		lines := wrap(text, width, len(text))
		if whole := strings.Join(lines, " "); whole != text {
			t.Errorf("in lines of %d it says %q", width, whole)
		}
		for _, line := range lines {
			if len(line) > width {
				t.Errorf("a line of %d is %d wide: %q", width, len(line), line)
			}
		}
	}
}

// undressed is a line without the marks that dress its words.
func undressed(line string) string {
	var text strings.Builder
	for _, run := range claude.Inline(line, nil) {
		text.WriteString(run.Text)
	}
	return text.String()
}
