package board

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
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
			for _, line := range (model{}).saidLines(tt.said, 60) {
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
	for _, line := range (model{}).saidLines([]string{long}, 40) {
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
	if got := marked(clip(dressed("| *slanted* | and a long cell |", normal, nil), 20)); got != "| /slanted/ | and a..." {
		t.Errorf("a row cut off reads %q", got)
	}

	// The detail draws it so, and says a message once that is the question alone.
	m := detailBoard(t)
	look := detailLook()
	did := look.did["s1"]
	did.Said = []string{"The shed is up. *(The door sticks.)*", "", "Paint it _green_?"}
	look.did["s1"] = did
	m = update(m, look)
	if drawn := detailDrawn(m, detailWide, detailHigh); !strings.Contains(drawn, "\x1b[3;2m(The door sticks.)\x1b[m") || strings.Contains(ansi.Strip(drawn), "*(The") ||
		!strings.Contains(ansi.Strip(drawn), "Paint it green?") {
		t.Errorf("the detail draws the message as:\n%q", strings.Join(detailLines(m, detailWide, detailHigh), "\n"))
	}
	did.Said, did.Text = []string{"Paint it _green_?"}, "Paint it green?"
	look.did["s1"] = did
	if detail := strings.Join(detailLines(update(m, look), detailWide, detailHigh), "\n"); strings.Contains(detail, saidHeading) {
		t.Errorf("a message that is the question alone is said twice:\n%s", detail)
	}
}

// The latest message is quoted, so that nothing in it is taken for the detail's own: each
// row is after a mark, in an ink a step dimmer than the terminal's text, which the detail's
// own words are in. What sets its words apart stays.
func TestSaidIsQuoted(t *testing.T) {
	row := []span{{"plain ", normal}, {"strong", bold}, {" slanted", normal.Italic(true)}}
	// While the terminal has not told both of its colors, the row is faint.
	for name, unknown := range map[string]model{"no color": {}, "no background": {foreground: color.White}, "no text color": {background: color.Black}} {
		if got, want := marked(unknown.quoted(row)), "~"+quoteMark+"~~plain ~*~strong~*/~ slanted~/"; got != want {
			t.Errorf("with %s the row reads %q, want %q", name, got, want)
		}
	}
	on := model{background: color.Black, foreground: color.White}
	band := on.mix(on.ink(gray), codeShare)
	ink := on.mix(color.RGBA{0xff, 0xff, 0xff, 0xff}, quoteShare)
	got := on.quoted(append(row, span{"code", normal.Background(band)}))
	if marked(got) != "~"+quoteMark+"~plain *strong*/ slanted/[code]" || got[4].style.GetBackground() != band {
		t.Errorf("on known colors the row reads %q, with code on %v", marked(got), got[4].style.GetBackground())
	}
	for _, s := range got[1:] {
		if s.style.GetForeground() != ink {
			t.Errorf("%q is in %v, want %v", s.text, s.style.GetForeground(), ink)
		}
	}
	// The ink is between the terminal's two colors, and nearer to that of its text.
	if r, _, _, _ := ink.RGBA(); r>>8 <= 0x80 || r>>8 >= 0xf0 {
		t.Errorf("the ink of a quoted row is %v on black, for white text", ink)
	}
	if empty := on.quoted(nil); len(empty) != 1 || empty[0].text != quoteMark {
		t.Errorf("an empty row is quoted as %v", empty)
	}

	// The detail draws the message in the ink, once the terminal has told both of its colors.
	m := detailBoard(t)
	const inked = "38;2;183;183;183m"
	for name, tt := range map[string]struct {
		m    model
		want []string
	}{
		"unknown colors": {m, []string{"\x1b[2m" + quoteMark + "\x1b[m\x1b[1;2mThe shed\x1b[m", "\x1b[2mThe kit has two paints:\x1b[m"}},
		"known colors": {
			update(update(m, tea.BackgroundColorMsg{Color: color.Black}), tea.ForegroundColorMsg{Color: color.White}),
			[]string{"\x1b[2m" + quoteMark + "\x1b[m\x1b[1;" + inked + "The shed\x1b[m", "\x1b[" + inked + "The kit has two paints:\x1b[m"},
		},
	} {
		drawn := detailDrawn(tt.m, detailWide, detailTall)
		for _, want := range append(tt.want, "\x1b[1mGoal  \x1b[mWe're building the shed from the kit. ") {
			if !strings.Contains(drawn, want) {
				t.Errorf("on %s the detail lacks %q:\n%q", name, want, drawn)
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
	for _, line := range on.saidLines(said, 40) {
		got = append(got, marked(line))
	}
	want := []string{
		"Run [go test ./...] and [*make lint*], then",
		"/read /[/x_y/].",
		"[ go test ./... -run TestOneWithAVery... ]",
		"[                                        ]",
		"[   make lint                            ]",
		"| [a] | b |",
	}
	if !slices.Equal(got, want) {
		t.Errorf("on a known background:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range on.saidLines(said, 40) {
		for _, s := range line {
			if s.style.GetFaint() {
				t.Errorf("%q is dim", s.text)
			}
		}
	}
	// The band is the gray of the board on the terminal's background, and fills its line.
	block := on.saidLines(said[1:6], 40)
	if ground := block[0][0].style.GetBackground(); ground != on.mix(on.ink(gray), codeShare) || spanWidth(block[0]) != 40 {
		t.Errorf("the band is %v, %d wide", ground, spanWidth(block[0]))
	}

	got = nil
	for _, line := range (model{}).saidLines(said, 40) {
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
		"- [ ] A task goes on under its box, which is part of its text.",
		"-not a list item, since nothing parts the dash from the text of it.",
	}
	var got []string
	for _, line := range (model{}).saidLines(said, 40) {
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
		"- [ ] A task goes on under its box,",
		"  which is part of its text.",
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
	for _, line := range (model{}).saidLines([]string{deep}, 40) {
		got = append(got, marked(line))
	}
	if want := strings.Split(ansi.Wrap(deep, 40, ""), "\n"); !slices.Equal(got, want) || len(got) < 2 {
		t.Errorf("a line far in: got %q, want %q", got, want)
	}
}

// undressed is a line without the marks that dress its words.
func undressed(line string) string {
	var text strings.Builder
	for _, run := range claude.Inline(line) {
		text.WriteString(run.Text)
	}
	return text.String()
}
