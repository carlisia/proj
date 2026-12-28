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
// one but gray tells one thing: a state of a session.
type hue struct{ dark, light color.RGBA }

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

var (
	gray   = hue{rgb(0x8a93a6), rgb(0x5f6775)}
	cyan   = hue{rgb(0x45c1e8), rgb(0x0e7fa8)}
	yellow = hue{rgb(0xf2c037), rgb(0x9a6700)}
	purple = hue{rgb(0xc58af9), rgb(0x8b3fc7)}
	green  = hue{rgb(0x5bd08a), rgb(0x1c8048)}
	red    = hue{rgb(0xf2616b), rgb(0xc92a3a)}

	// brick is for the name of a session's model, wherever the board has it. It is a red with
	// less to it than the one of a session that failed, which stays the loudest of a row.
	brick = hue{rgb(0xc95e66), rgb(0xa8484f)}

	// orange is for the name of the selected card in the footer. No state has it.
	orange = hue{rgb(0xf59e42), rgb(0xb8560a)}

	// solid is for text on a ground that a hue fills.
	solid = hue{rgb(0x10131a), rgb(0xffffff)}

	// shades go with the columns from unsorted to done, in the bar of their shares.
	shades = []hue{
		{rgb(0x363b47), rgb(0xd6d9df)}, {rgb(0x525866), rgb(0xb3b8c2)}, {rgb(0x747b89), rgb(0x8a909c)},
		{rgb(0x9aa1ae), rgb(0x606673)}, {rgb(0xc9ced8), rgb(0x3a3f4a)},
	}
)

// ink returns a hue as it is on the terminal's background, which counts as dark while it is
// unknown.
// onPicked returns a hue as it is on the picked card, whose ground is the color of the
// terminal's text: the one made for the other kind of terminal, which contrasts there.
func (m model) onPicked(h hue) color.RGBA {
	if m.ink(h) == h.dark {
		return h.light
	}
	return h.dark
}

func (m model) ink(h hue) color.RGBA {
	if m.background != nil {
		if r, g, b, _ := m.background.RGBA(); 299*r+587*g+114*b > 500*0xffff {
			return h.light
		}
	}
	return h.dark
}

// badges describes what Claude Code is doing in a project's open session. The fill is the
// share of the hue in the title bar of a card: the more a state calls for the user, the more.
// A card whose fill is 0 has no bar.
var badges = map[string]struct {
	text string
	hue  hue
	fill float64
}{
	"working":   {"* working", cyan, 0.42},
	"blocked":   {"! needs you", yellow, 1},
	commitReady: {"$ commit ready", purple, 1},
	"error":     {"x failed", red, 1},
	"done":      {"+ unread", green, 0.42},
	"idle":      {"o idle", gray, 0.3},
	noReport:    {"? no report", gray, 0},
}

// noReport is the state of a session that Rex has no report of. What it does is not known:
// it can be at work, or need the user.
const noReport = ""

// badgeOf returns the badge of a state. One that the board does not know has its own name
// on the badge, as in "? paused", since it may be one that needs the user.
func badgeOf(state string) struct {
	text string
	hue  hue
	fill float64
} {
	if badge, known := badges[state]; known {
		return badge
	}
	badge := badges[noReport]
	badge.text = "? " + ansi.Truncate(strings.Join(strings.Fields(ansi.Strip(state)), " "), 16, "...")
	return badge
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
