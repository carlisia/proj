package board

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// spanStyles are the styles that a span can have: each weight and mark, and all of them, in each
// kind of color that the board uses, or in none.
func spanStyles() []lipgloss.Style {
	var styles []lipgloss.Style
	inks := []color.Color{nil, lipgloss.Blue, lipgloss.BrightCyan, rgb(0x8a93a6)}
	for marks := range 1 << 5 {
		for _, ink := range inks {
			for _, ground := range inks {
				s := lipgloss.NewStyle()
				for i, set := range []func(bool) lipgloss.Style{s.Bold, s.Italic, s.Faint, s.Underline, s.Strikethrough} {
					if marks&(1<<i) != 0 {
						s = s.Inherit(set(true))
					}
				}
				if ink != nil {
					s = s.Foreground(ink)
				}
				if ground != nil {
					s = s.Background(ground)
				}
				styles = append(styles, s)
			}
		}
	}
	return append(styles, normal.UnsetBold().UnsetItalic(), bold.Bold(false))
}

// paint gives the same as Render, to the byte, in every style that a span can have.
func TestPaintIsRender(t *testing.T) {
	t.Parallel()
	for i, style := range spanStyles() {
		for _, text := range []string{"", " ", "Paint it green?", "  two  spaces ", "\u7a91 \u5143", "e\u0301\u200d", "a\tb", "a\nlonger b", "a\r\nb"} {
			if got, want := paint(style, text), style.Render(text); got != want {
				t.Errorf("style %d draws %q as %q, want %q", i, text, got, want)
			}
		}
	}
}

// A row is as wide as it is asked to be at every width, and is cut off where its text says so.
func TestARowHasItsWidth(t *testing.T) {
	t.Parallel()
	left := []span{{"Garden ", bold}, {"\u7a91\u5143 shed", normal.Foreground(lipgloss.Blue)}, {" struck", normal.Strikethrough(true)}}
	right := []span{{"! ", normal}, {"asks 5m", dim}}
	const whole, end = "Garden \u7a91\u5143 shed struck", "! asks 5m"
	for _, ground := range []color.Color{nil, rgb(0x2b3f63)} {
		for width := range 60 {
			line := row(width, ground, left, right)
			tail := ansi.Truncate(end, width, "")
			start := ansi.Truncate(whole, width-ansi.StringWidth(tail), "...")
			want := start + strings.Repeat(" ", max(0, width-ansi.StringWidth(start+tail))) + tail
			if got := ansi.Strip(line); got != want {
				t.Errorf("%d columns: %q, want %q", width, got, want)
			}
			if ground != nil && width > 0 {
				for x, cell := range screenCells(line)[0] {
					if cell.ground != groundOf(rgb(0x2b3f63)) {
						t.Errorf("%d columns: column %d has the ground %q", width, x, cell.ground)
					}
				}
			}
		}
	}
}
