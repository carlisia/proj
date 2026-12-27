package board

import (
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/claude"
)

// saidLines lays a message out in a width. A heading is in bold. The lines of a fenced block
// and of a table stay whole, cut off where they are too long, and other text is wrapped.
// Outside a fenced block, what a line sets off as strong is in bold and what it emphasises
// is slanted, without the marks that say so.
func saidLines(said []string, width int) [][]span {
	var lines [][]span
	fenced := false
	for _, text := range said {
		trimmed := strings.TrimSpace(text)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			fenced = !fenced
		case text == "":
			lines = append(lines, nil)
		case fenced:
			lines = append(lines, []span{{ansi.Truncate(text, width, "..."), dim}})
		case strings.HasPrefix(trimmed, "|"):
			lines = append(lines, clip(dressed(text, normal), width))
		case strings.HasPrefix(trimmed, "#"):
			lines = append(lines, wrapSpans(dressed(strings.TrimLeft(trimmed, "# "), bold), width)...)
		default:
			lines = append(lines, wrapSpans(dressed(text, normal), width)...)
		}
	}
	return lines
}

// dressed reads the Markdown within a line into spans of a style: bold for what the line
// sets off as strong, and slanted for what it emphasises.
func dressed(line string, style lipgloss.Style) []span {
	var spans []span
	for _, run := range claude.Inline(line) {
		as := style
		if run.Strong {
			as = as.Bold(true)
		}
		if run.Emph {
			as = as.Italic(true)
		}
		spans = append(spans, span{run.Text, as})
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
