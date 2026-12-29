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

	// fullNamePattern is for a name that can have the category before the number.
	fullNamePattern = regexp.MustCompile(`^((?:[^/]+/)?P-\d+)[\s-]*(.*)$`)

	// labelPattern matches a pane label that a Rex configuration put a position before,
	// such as "A2 - ".
	labelPattern = regexp.MustCompile(`^([A-Z]+\d+) - (.+)$`)
)

// hue is a color of the board's own, as it is on a dark terminal and on a light one. Each
// one but gray tells one thing: a state of a session.
type hue struct{ dark, light color.RGBA }

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

var (
	gray   = hue{rgb(0x8a93a6), rgb(0x5f6775)}
	cyan   = hue{rgb(0x45c1e8), rgb(0x0e7fa8)}
	yellow = hue{rgb(0xf2c037), rgb(0x9a6700)}
	green  = hue{rgb(0x5bd08a), rgb(0x1c8048)}
	red    = hue{rgb(0xf2616b), rgb(0xc92a3a)}

	// sage is for a commit to make. It is softer than the green of an unread session, and has
	// more yellow to it, so that a terminal with 16 colors tells the two apart as well.
	sage = hue{rgb(0xcfe8a9), rgb(0x5e6f1e)}

	// brick is for the name of a session's model, wherever the board has it. It is a red with
	// less to it than the one of a session that failed, which stays the loudest of a row.
	brick = hue{rgb(0xc95e66), rgb(0xa8484f)}

	// orange is for the name of the selected card in the footer. No state has it.
	orange = hue{rgb(0xf59e42), rgb(0xb8560a)}

	// blue is for the headings of the categories in All. No state has it, but with 16 colors it is
	// the same as cyan, so chipInk has another one there.
	blue = hue{rgb(0x4f97f7), rgb(0x1f4fb0)}

	// coral is for the words of a failure: red as it reads on body and on deep.
	coral = hue{rgb(0xff8a8f), rgb(0xc92a3a)}

	// solid is for text on a ground that a hue fills.
	solid = hue{rgb(0x10131a), rgb(0xffffff)}

	// paper is the ground of the button on the selected card, with solid on it, and the ink of
	// what is lit in the header.
	paper = hue{rgb(0xffffff), rgb(0x10131a)}

	// deep is the ground of what is selected: a card, a view, a category or a filter. What is
	// on it reads there, in paper or in the ink of its state.
	deep = hue{rgb(0x2b3f63), rgb(0xc8dbfb)}

	// body is the ground of a card whose session is open.
	body = hue{rgb(0x262b3b), rgb(0xeceef2)}

	// slate is for an idle session and for the muted text of the projects view. It reads on deep
	// and on body, where faint text does not.
	slate = hue{rgb(0xa8adbd), rgb(0x5f6775)}

	// rail is for the part of a limit's bar that is not used.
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

// strong returns a hue for text on the grounds of the projects view. A light terminal gets it
// darker than ink has it, since those grounds are darker than its own.
func (m model) strong(h hue) color.RGBA {
	c := m.ink(h)
	if c == h.light {
		for _, part := range []*uint8{&c.R, &c.G, &c.B} {
			*part = uint8(int(*part) * 4 / 5)
		}
	}
	return c
}

// muted is the style of the lesser text of the projects view. A terminal that does not tell its
// background gets its own faint text, which reads on any.
func (m model) muted() lipgloss.Style {
	if m.background == nil {
		return dim
	}
	return normal.Foreground(m.strong(slate))
}

// deepGround is the ground of what is selected in the projects view. A terminal that does not
// tell its background gets a blue on which dark and light text both read, and one with 16 colors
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

// span is a piece of text in one style.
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
	return paint(width, over(ground), left, right)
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

// invert swaps the colors of text and background, so that plain text gets the terminal's own
// two, which contrast in any theme, and colored text becomes a block of its color. What has
// a background already, such as a button, stays as it is.
func invert(s lipgloss.Style) lipgloss.Style {
	if hasBackground(s) {
		return s
	}
	return s.Faint(false).Reverse(true)
}

func hasBackground(s lipgloss.Style) bool {
	_, none := s.GetBackground().(lipgloss.NoColor)
	return !none
}

// paint lays out a line like row, and passes every style in it through on.
func paint(width int, on func(lipgloss.Style) lipgloss.Style, left, right []span) string {
	draw := func(spans []span) string {
		var b strings.Builder
		for _, s := range spans {
			b.WriteString(on(s.style).Render(s.text))
		}
		return b.String()
	}
	end := ansi.Truncate(draw(right), width, "")
	room := width - lipgloss.Width(end)
	start := ansi.Truncate(draw(left), room, "...")
	gap := on(normal).Render(strings.Repeat(" ", max(0, room-lipgloss.Width(start))))
	return start + gap + end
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
	lines := strings.Split(ansi.Wrap(text, width, ""), "\n")
	if len(lines) > most {
		lines = lines[:most]
		lines[most-1] = ansi.Truncate(lines[most-1]+"...", width, "...")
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
