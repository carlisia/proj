package board

import (
	"image/color"
	"regexp"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
)

const (
	// codeShare is how much of the gray the band behind code has.
	codeShare = 0.2

	// codeMargin is the room on either side of a line of a code block, within its band.
	// codeIndent goes before such a line instead, where the board has no band to draw.
	codeMargin = 1
	codeIndent = "  "

	// codeMark is on either side of a code span where the board has no band to draw.
	codeMark = "`"

	// minHangingText is how wide the text of a line stays beside what it has before it. A
	// line with less room than that wraps from the edge.
	minHangingText = 16

	// quoteMark goes before every row of a message in the detail, down its left edge, so
	// that nothing in the message is taken for the detail's own: a heading of the message is
	// in bold as a label is.
	quoteMark = "\u258e "

	// quoteShare is how much of the color of the terminal's text a message in the detail
	// has. The rest is the terminal's background, which makes it a step dimmer than the
	// detail's own words.
	quoteShare = 0.72
)

// lineLead matches what a line of a message has before its text: its indent, and the mark
// of a list item where it is one, be it a bullet or a number.
var lineLead = regexp.MustCompile(`^\s*(?:(?:[-*+]|\d+[.)])\s+)?`)

// itemMark matches a line of a message that starts an item of a list.
var itemMark = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s`)

// saidLines lays a message out in a width. A heading is in bold. The lines of a fenced block
// and of a table stay whole, cut off where they are too long, and other text is wrapped.
// Outside a fenced block, what a line sets off as strong is in bold and what it emphasises
// is slanted, without the marks that say so.
//
// Code is as bright as the text around it, and a band sets it apart: behind a code span,
// and behind a fenced block as wide as the text goes. While the terminal's background is
// unknown there is no band: a fenced block is indented, and a code span keeps its marks.
//
// A line that takes more than one row goes on under its own text: past its indent, and
// past the mark of a list item.
func (m model) saidLines(said []string, width int) [][]span {
	band := m.mix(m.ink(gray), codeShare)
	var lines [][]span
	fenced := false
	for _, text := range said {
		trimmed := strings.TrimSpace(text)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			fenced = !fenced
		case fenced && band != nil:
			code := strings.Repeat(" ", codeMargin) + ansi.Truncate(text, max(0, width-2*codeMargin), "...")
			code += strings.Repeat(" ", max(0, width-lipgloss.Width(code)))
			lines = append(lines, []span{{code, normal.Background(band)}})
		case text == "":
			lines = append(lines, nil)
		case fenced:
			lines = append(lines, []span{{codeIndent + ansi.Truncate(text, max(0, width-len(codeIndent)), "..."), normal}})
		case strings.HasPrefix(trimmed, "|"):
			lines = append(lines, clip(dressed(text, normal, band), width))
		case strings.HasPrefix(trimmed, "#"):
			lines = append(lines, wrapSpans(dressed(strings.TrimLeft(trimmed, "# "), bold, band), width)...)
		default:
			lead := lineLead.FindString(text)
			hang := lipgloss.Width(lead)
			if hang == 0 || width-hang < minHangingText {
				lines = append(lines, wrapSpans(dressed(text, normal, band), width)...)
				continue
			}
			for i, part := range wrapSpans(dressed(text[len(lead):], normal, band), width-hang) {
				if i > 0 {
					lead = strings.Repeat(" ", hang)
				}
				lines = append(lines, append([]span{{lead, normal}}, part...))
			}
		}
	}
	return lines
}

// quoted is a row of a message as the detail has it: after quoteMark, and in an ink that is
// a step dimmer than the terminal's text, with what sets its words apart kept: bold, slanted,
// and the band of its code. While the terminal has not told its two colors, the row is faint.
func (m model) quoted(row []span) []span {
	var ink color.Color
	if m.foreground != nil {
		ink = m.mix(color.RGBAModel.Convert(m.foreground).(color.RGBA), quoteShare)
	}
	quoted := []span{{quoteMark, dim}}
	for _, s := range row {
		if s.style = s.style.Faint(ink == nil); ink != nil {
			s.style = s.style.Foreground(ink)
		}
		quoted = append(quoted, s)
	}
	return quoted
}

// dressed reads the Markdown within a line into spans of a style: bold for what the line
// sets off as strong, and slanted for what it emphasises.
func dressed(line string, style lipgloss.Style, band color.Color) []span {
	var spans []span
	for _, run := range claude.Inline(line) {
		as := style
		if run.Strong {
			as = as.Bold(true)
		}
		if run.Emph {
			as = as.Italic(true)
		}
		// A code span is on the band. Where the board has none to draw, it keeps its marks.
		text := run.Text
		switch {
		case run.Code && band != nil:
			as = as.Background(band)
		case run.Code:
			text = codeMark + text + codeMark
		}
		spans = append(spans, span{text, as})
	}
	return spans
}

// undressed is a line without the marks that dress its words.
func undressed(line string) string {
	var text strings.Builder
	for _, run := range claude.Inline(line) {
		text.WriteString(run.Text)
	}
	return text.String()
}

// wrapSpans breaks a line of spans into lines of a width, at the places where ansi.Wrap
// breaks its text.
func wrapSpans(spans []span, width int) [][]span {
	var whole strings.Builder
	for _, s := range spans {
		whole.WriteString(s.text)
	}
	text := whole.String()
	wrapped := strings.Split(ansi.Wrap(text, width, ""), "\n")
	plain := func() [][]span {
		// The text is not what the spans hold, so it has the style of the first one.
		style := normal
		if len(spans) > 0 {
			style = spans[0].style
		}
		lines := make([][]span, len(wrapped))
		for i, part := range wrapped {
			lines[i] = []span{{part, style}}
		}
		return lines
	}

	var lines [][]span
	at, of, end := 0, -1, 0 // where the text is read to, in which span, and where that one ends
	for _, part := range wrapped {
		var line []span
		var piece strings.Builder
		flush := func() {
			if piece.Len() > 0 {
				line = append(line, span{piece.String(), spans[of].style})
				piece.Reset()
			}
		}
		for _, r := range part {
			// A break takes the space around it.
			for at < len(text) {
				next, size := utf8.DecodeRuneInString(text[at:])
				if next == r {
					break
				}
				if next != ' ' {
					return plain()
				}
				at += size
			}
			if at >= len(text) {
				return plain()
			}
			for at >= end {
				flush()
				of++
				end += len(spans[of].text)
			}
			piece.WriteRune(r)
			at += utf8.RuneLen(r)
		}
		flush()
		lines = append(lines, line)
	}
	return lines
}

// clip cuts a line of spans off at a width, with dots where it is cut.
func clip(spans []span, width int) []span {
	if spanWidth(spans) <= width {
		return spans
	}
	const dots = "..."
	room := max(0, width-len(dots))
	var cut []span
	for _, s := range spans {
		if w := lipgloss.Width(s.text); w < room {
			cut, room = append(cut, s), room-w
			continue
		}
		return append(cut, span{ansi.Truncate(s.text, room, "") + dots[:min(len(dots), width)], s.style})
	}
	return cut
}
