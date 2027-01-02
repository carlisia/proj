package board

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Text has the terminal's own colors, so it follows its theme.
var (
	normal = lipgloss.NewStyle()
	dim    = lipgloss.NewStyle().Faint(true)
	bold   = lipgloss.NewStyle().Bold(true)

	namePattern = regexp.MustCompile(`^(P-\d+)[\s-]*(.*)$`)

	// labelPattern matches a pane label that a Rex configuration put a position before,
	// such as "A2 - ".
	labelPattern = regexp.MustCompile(`^([A-Z]+\d+) - (.+)$`)
)

// hue is a color of the board's own, as it is on a dark terminal and on a light one. Each
// one but gray shows one thing: a state of a session.
type hue struct{ dark, light color.RGBA }

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

var (
	gray   = hue{rgb(0x8a93a6), rgb(0x5f6775)}
	cyan   = hue{rgb(0x45c1e8), rgb(0x0e7fa8)}
	yellow = hue{rgb(0xf2c037), rgb(0x9a6700)}
	green  = hue{rgb(0x5bd08a), rgb(0x1c8048)}
	red    = hue{rgb(0xf2616b), rgb(0xc92a3a)}

	// straw is for a limit that is tight: a yellow softer than that of a session, which asks the user to
	// act.
	straw = hue{rgb(0xe3c878), rgb(0x9d7d30)}

	// blue is for the headings of the categories in All. No state has it, but with 16 colors it is
	// the same as cyan, so chipInk has another one there.
	blue = hue{rgb(0x4f97f7), rgb(0x1f4fb0)}

	// coral is for the words of a failure: red as it reads on deep.
	coral = hue{rgb(0xff8a8f), rgb(0xc92a3a)}

	// solid is for text on a ground that a hue fills.
	solid = hue{rgb(0x10131a), rgb(0xffffff)}

	// paper is the ground of the button on the selected card, with solid on it, and the ink of
	// the outline of that card and of what is lit in the header.
	paper = hue{rgb(0xffffff), rgb(0x10131a)}

	// deep is the ground of what is selected: a card, a row, a view, a category or a filter. What is
	// on it reads there, in paper or in the ink of its state.
	deep = hue{rgb(0x2b3f63), rgb(0xc8dbfb)}

	// slate is for an idle session and for the muted text of both views. It reads on deep,
	// where faint text does not.
	slate = hue{rgb(0xa8adbd), rgb(0x5f6775)}

	// pink is for the name of a model in the detail. It is less vivid than coral and red, which are
	// for what failed and for a limit that runs out.
	pink = hue{rgb(0xd0a0bc), rgb(0x8c5676)}

	// outline is for the outline of a card and for the lines under the headings of the columns and
	// between the views and the filters.
	outline = hue{rgb(0x454c5e), rgb(0xc4c9d3)}

	// seam is for the bar between the share of a limit and what is to come of it, which has text close
	// on both sides: brighter than an outline, and quieter than slate.
	seam = hue{rgb(0x7d8598), rgb(0x7f8796)}

	// rail is for the part of a limit's bar that is not used, and for the scroll bars.
	rail = hue{rgb(0x525866), rgb(0xb3b8c2)}
)

// fewColors reports whether the terminal has 16 colors, or fewer.
func fewColors() bool {
	_, few := lipgloss.Writer.Profile.Convert(blue.dark).(ansi.BasicColor)
	return few
}

// ink returns a hue as it is on the terminal's background, which counts as dark while it is
// unknown.
func (m model) ink(h hue) color.RGBA {
	if m.background != nil {
		if r, g, b, _ := m.background.RGBA(); 299*r+587*g+114*b > 500*0xffff {
			return h.light
		}
	}
	return h.dark
}

// strong returns a hue for text on the grounds of the two views. A light terminal gets it
// darker than ink has it, since those grounds are darker than its own. One with 16 colors gets the
// yellow of its own for the two yellows, of which the nearest is a red: the bright one where the
// background is known to be dark, since that one does not read on a light one.
func (m model) strong(h hue) color.Color {
	c := m.ink(h)
	if (h == yellow || h == straw) && fewColors() {
		if m.background != nil && c == h.dark {
			return lipgloss.BrightYellow
		}
		return lipgloss.Yellow
	}
	if c == h.light {
		for _, part := range []*uint8{&c.R, &c.G, &c.B} {
			*part = uint8(int(*part) * 4 / 5)
		}
	}
	return c
}

// muted is the style of the lesser text of the two views. A terminal that does not report its
// background gets its own faint text, which reads on any.
func (m model) muted() lipgloss.Style {
	if m.background == nil {
		return dim
	}
	return normal.Foreground(m.strong(slate))
}

// modelStyle is the style of the name of a model in the detail. A terminal that has 16 colors, or does
// not report its background, gets it as muted text: the nearest of 16 to pink is the red of a limit that
// runs out, on a dark ground.
func (m model) modelStyle() lipgloss.Style {
	if m.background == nil || fewColors() {
		return m.muted()
	}
	return normal.Foreground(m.ink(pink))
}

// lineStyle is the style of an outline or a line. A terminal that has 16 colors, or does not report
// its background, gets it as faint text: none of 16 is a gray that differs from slate on any theme.
func (m model) lineStyle() lipgloss.Style {
	if m.background == nil || fewColors() {
		return dim
	}
	return normal.Foreground(m.ink(outline))
}

// seamStyle is the style of the thenMark. A terminal that has 16 colors, or does not report its
// background, gets it as muted text.
func (m model) seamStyle() lipgloss.Style {
	if m.background == nil || fewColors() {
		return m.muted()
	}
	return normal.Foreground(m.ink(seam))
}

// barStyle is the style of a scroll bar on a ground. It is quieter than muted text and than the outline
// of the selected card, but for a ground of its own, on which rail does not show.
func (m model) barStyle(ground color.Color) lipgloss.Style {
	switch {
	case ground != nil:
		return over(ground)(m.muted())
	case m.background == nil || fewColors():
		return dim
	}
	return normal.Foreground(m.ink(rail))
}

// brightStyle is the style of the outline of the selected card. A terminal that does not report its
// background gets its own text for it, in bold.
func (m model) brightStyle() lipgloss.Style {
	if m.background == nil {
		return bold
	}
	return normal.Foreground(m.ink(paper))
}

// deepGround is the ground of what is selected in either view. A terminal that does not
// report its background gets a blue on which dark and light text both read, and one with 16 colors
// a blue of its own.
func (m model) deepGround() color.Color {
	switch {
	case m.background == nil:
		return rgb(0x3b74cc)
	case !fewColors():
		return m.ink(deep)
	case m.ink(deep) == deep.light:
		return lipgloss.BrightCyan
	}
	return lipgloss.Blue
}

// span is a piece of text in one style, which has colors and weights alone, see paint.
type span struct {
	text  string
	style lipgloss.Style
}

func spanWidth(spans []span) int {
	width := 0
	for _, s := range spans {
		width += lipgloss.Width(s.text)
	}
	return width
}

// row lays out one line of a width: text on the left, cut off to leave room for the text on
// the right. The ground, when there is one, fills the whole line.
func row(width int, ground color.Color, left, right []span) string {
	on := over(ground)
	draw := func(spans []span) string {
		var b strings.Builder
		for _, s := range spans {
			b.WriteString(paint(on(s.style), unmarked(s.text)))
		}
		return b.String()
	}
	end, taken := cutTo(draw(right), width, "")
	room := width - taken
	start, taken := cutTo(draw(left), room, "...")
	gap := paint(on(normal), strings.Repeat(" ", max(0, room-taken)))
	return start + gap + end
}

// cutTo cuts a line off after a width, where it ends with the tail then, and returns how wide
// it is.
func cutTo(line string, width int, tail string) (string, int) {
	wide := ansi.StringWidth(line)
	if wide > width {
		line = ansi.Truncate(line, width, tail)
		wide = ansi.StringWidth(line)
	}
	return line, wide
}

// paint is Render for a piece of one line in a style that has colors and weights alone, as that
// of a span. Render looks at every border and margin that a style can have, which takes longer
// than the rest of the drawing of a board. It still gets what it draws in parts: text that is
// underlined or struck through, and text with a tab or a line break.
func paint(s lipgloss.Style, text string) string {
	if s.GetUnderline() || s.GetStrikethrough() || strings.ContainsAny(text, "\t\r\n") {
		return s.Render(text)
	}
	var as ansi.Style
	if s.GetBold() {
		as = as.Bold()
	}
	if s.GetItalic() {
		as = as.Italic(true)
	}
	if s.GetFaint() {
		as = as.Faint()
	}
	if ink := s.GetForeground(); ink != (lipgloss.NoColor{}) {
		as = as.ForegroundColor(ink)
	}
	if ground := s.GetBackground(); ground != (lipgloss.NoColor{}) {
		as = as.BackgroundColor(ground)
	}
	return as.Styled(text)
}

// over puts styles that have no background on a ground.
func over(ground color.Color) func(lipgloss.Style) lipgloss.Style {
	return func(s lipgloss.Style) lipgloss.Style {
		if ground != nil && !hasBackground(s) {
			return s.Background(ground)
		}
		return s
	}
}

func hasBackground(s lipgloss.Style) bool {
	_, none := s.GetBackground().(lipgloss.NoColor)
	return !none
}

// mix puts a share of a color into the terminal's background. It is nil while that is
// unknown, which leaves a fill out.
func (m model) mix(with color.RGBA, share float64) color.Color {
	if m.background == nil {
		return nil
	}
	r, g, b, _ := m.background.RGBA()
	part := func(from uint32, to uint8) uint8 {
		return uint8(float64(from>>8)*(1-share) + float64(to)*share)
	}
	return color.RGBA{part(r, with.R), part(g, with.G), part(b, with.B), 0xff}
}

// wrap breaks text into lines, and cuts it off after the most there may be.
func wrap(text string, width, most int) []string {
	lines := wrapText(text, width)
	if len(lines) > most {
		lines = lines[:most]
		lines[most-1] = ansi.Truncate(lines[most-1]+"...", width, "...")
	}
	return lines
}

// wrapOn is wrap with the marks of goesOn, for text that can be copied. A line that is not in the text
// as it is there goes on after a space.
func wrapOn(text string, width, most int) []string {
	lines := wrap(text, width, most)
	for i, line := range lines {
		rest := strings.TrimLeft(text, " ")
		if spaces := len(text) - len(rest); i > 0 && (i == len(lines)-1 || strings.HasPrefix(rest, line)) {
			lines[i] = goesOn(spaces) + line
		} else if i > 0 {
			lines[i] = goesOn(1) + line
		}
		text = strings.TrimPrefix(rest, line)
	}
	return lines
}

// hyphen is one that no line ends at. It is never drawn: whoever breaks the lines puts "-" back.
const hyphen = "\u2011"

// wrapWhole is wrap for text with an ID in it, such as that of a session: it does not break a
// word at a hyphen, unless the word is wider than a line.
func wrapWhole(text string, width, most int) []string {
	lines := wrapWholeOn(text, width, most)
	for i := range lines {
		lines[i] = unmarked(lines[i])
	}
	return lines
}

// wrapWholeOn is wrapWhole with the marks of goesOn, for text that can be copied.
func wrapWholeOn(text string, width, most int) []string {
	lines := wrapOn(strings.ReplaceAll(text, "-", hyphen), width, most)
	for i := range lines {
		lines[i] = strings.ReplaceAll(lines[i], hyphen, "-")
	}
	return lines
}

// age is a duration in its largest unit.
func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
