package board

import (
	"image/color"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

const (
	// codeShare is how much of the gray the band behind code has.
	codeShare = 0.2

	// codeIndent goes before a line of a code block. codeMargin is the least room after it, within
	// the band behind the block.
	codeIndent = "  "
	codeMargin = 1

	// codeMark is on either side of a code span where the board has no band to draw.
	codeMark = "`"

	// minHangingText is how wide the text of a line stays beside what it has before it. A
	// line with less room than that wraps from the edge.
	minHangingText = 16
)

// lineLead matches what a line of a message has before its text: its indent, and the mark
// of a list item where it is one, be it a bullet or a number.
var lineLead = regexp.MustCompile(`^\s*(?:(?:[-*+]|\d+[.)])\s+)?`)

// scrolled is a place in the last message of a session. It is of that message alone: another one,
// or the same words said at another time, has a place of its own.
type scrolled struct {
	key  string // of the session's row
	said []string
	at   time.Time
	top  int // which of the lines that the message is laid out in shows first
}

// in reports whether the place is in the last message of a session.
func (p scrolled) in(s session) bool {
	return p.key == key(s.target) && p.at.Equal(s.did.SaidAt) && slices.Equal(p.said, s.did.Said)
}

// scrollSaid scrolls the last message in the detail by some lines, as far as it goes. A message
// that shows whole stays as it is.
func (m *model) scrollSaid(by int) {
	s, isUp := m.detailed()
	if !isUp || m.detailWidth() == 0 {
		return
	}
	drawn := m.drawDetail(m.detailWidth()-ruleWidth, m.bodyHeight())
	if drawn.end == 0 {
		return
	}
	m.scrolled = scrolled{}
	if top := max(0, drawn.top+by); top < drawn.end {
		m.scrolled = scrolled{key(s.target), s.did.Said, s.did.SaidAt, top}
	}
}

// laid is the message that was laid out last. The board draws one message again and again, and
// laying out a long one can take longer than all else in a draw.
type laid struct {
	said  []string
	width int
	band  color.Color
	lines [][]span
	rows  []saidRow // one for each of the lines
}

// saidRow is what a line that a message is laid out in shows: a line of the message, and what it has
// of a table.
type saidRow struct {
	line   int
	source string // the text of a line that is cut off where it is too long: code as Claude wrote it
	tableRow
}

// laidOut returns what saidLines does, and keeps it for the next draw.
func (m model) laidOut(said []string, width int) laid {
	if m.drawn == nil {
		return m.saidLines(said, width)
	}
	band := m.mix(m.ink(gray), codeShare)
	if was := m.drawn.laid; was.width != width || was.band != band || !slices.Equal(was.said, said) {
		m.drawn.laid = m.saidLines(said, width)
	}
	return m.drawn.laid
}

// saidLines lays a message out in a width. A heading is in bold. The lines of a fenced block
// stay whole, cut off where they are too long, as does a line that starts with a bar and is
// in no table. A table is as layTable has it, and other text is wrapped.
// Outside a fenced block, what a line sets off as strong is in bold and what it emphasises
// is slanted, without the marks that say so.
//
// Code is as bright as the text around it, and a band sets it apart: behind a code span,
// and behind a fenced block as wide as the text goes. While the terminal's background is
// unknown there is no band: a fenced block is indented, and a code span keeps its marks.
//
// A line that takes more than one row goes on under its own text: past its indent, and
// past the mark of a list item. A quote has a line at the left of each of its rows, an item of
// a task list has its box alone, and a rule goes across the text.
func (m model) saidLines(said []string, width int) laid {
	band := m.mix(m.ink(gray), codeShare)
	fences := claude.Fences(said)
	lines, rows := m.layOut(said, fences, width, band, claude.RefsOf(said, fences))
	return laid{said, width, band, lines, rows}
}

// layOut lays some lines of a message out, whose claude.Fences are given, and the refs of all of it.
func (m model) layOut(said []string, fences []claude.Fenced, width int, band color.Color, refs claude.Refs) (lines [][]span, rows []saidRow) {
	plain := 0      // the first line that can start a heading with a line under it
	underlined := 0 // the line under the heading that the lines before it are
	for i := 0; ; i++ {
		// What the line before was laid out in has no rows yet, unless it has some of its own.
		for len(rows) < len(lines) {
			rows = append(rows, saidRow{line: i - 1})
		}
		if i == len(said) {
			return lines, rows
		}
		text := said[i]
		hung := func(lead, rest []span) {
			hang := spanWidth(lead)
			for i, part := range wrapSpans(rest, width-hang) {
				if i > 0 {
					lead = []span{{strings.Repeat(" ", hang), normal}}
				}
				lines = append(lines, append(slices.Clip(lead), part...))
			}
		}
		if t := claude.TableAt(said, fences, i); t.Lines > 0 {
			edge := len(text) - len(strings.TrimLeft(text, " "))
			if width-edge < minHangingText {
				edge = 0
			}
			drawn, shows := layTable(t, edge, width, band, refs)
			lines = append(lines, drawn...)
			for _, row := range shows {
				rows = append(rows, saidRow{line: i + min(row.row, 1) + row.row, tableRow: row})
			}
			i += t.Lines - 1
			continue
		}
		if fences[i] == claude.Outside && i >= plain && text != "" {
			count, isHeading := claude.UnderlinedAt(said, fences, i)
			if plain = i + count; isHeading {
				underlined = plain
				plain++
			}
		}
		trimmed := strings.TrimSpace(text)
		switch at := fences[i]; {
		case at == claude.Opens || at == claude.Closes:
		case at == claude.Inside:
			lines = append(lines, codeRow(strings.ReplaceAll(text, "\t", tabSpaces), width, band))
			rows = append(rows, saidRow{line: i, source: text})
		case text == "":
			lines = append(lines, nil)
		case i < underlined:
			lines = append(lines, wrapSpans(dressed(trimmed, bold, band, refs), width)...)
		case i == underlined && i > 0:
		case strings.HasPrefix(trimmed, "|"):
			row := oneLine(dressed(text, normal, band, refs))
			lines = append(lines, clip(row, width))
			rows = append(rows, saidRow{line: i, source: textOf(row)})
		case claude.IsRule(text):
			lines = append(lines, []span{{strings.Repeat("\u2500", width) + ruleMark, dim}})
		default:
			if heading, isHeading := claude.HeadingOf(text); isHeading {
				lines = append(lines, wrapSpans(dressed(heading, bold, band, refs), width)...)
				continue
			}
			lead := lineLead.FindString(text)
			if _, isQuoted := claude.Unquoted(text[len(lead):]); isQuoted {
				var quoted []string
				for j := i; j < len(said) && fences[j] == claude.Outside; j++ {
					rest := said[j]
					if j == i {
						rest = rest[len(lead):]
					}
					if rest, isQuoted = claude.Unquoted(rest); !isQuoted {
						break
					}
					quoted = append(quoted, rest)
				}
				drawn, shows := m.layQuote(quoted, lead, width, band, refs)
				for _, row := range shows {
					row.line += i
					rows = append(rows, row)
				}
				lines = append(lines, drawn...)
				i += len(quoted) - 1
				continue
			}
			if task, isTask := claude.TaskOf(text); isTask {
				box := normal
				if task.Done() {
					box = m.muted()
				}
				first := []span{{task.Lead, normal}, {task.Box, box}, {" ", normal}}
				if width-spanWidth(first) >= minHangingText {
					hung(first, dressed(task.Text, normal, band, refs))
				} else {
					lines = append(lines, wrapSpans(append(first, dressed(task.Text, normal, band, refs)...), width)...)
				}
				continue
			}
			hang := lipgloss.Width(lead)
			if hang == 0 || width-hang < minHangingText {
				lines = append(lines, wrapSpans(dressed(text, normal, band, refs), width)...)
				continue
			}
			hung([]span{{lead, normal}}, dressed(text[len(lead):], normal, band, refs))
		}
	}
}

// quoteLine is at the left of each row of a quote.
const quoteLine = "\u2502"

// layQuote lays the lines of a quote out after what the first one has before it, such as the mark of a
// list item. They have no more marks of this quote, and the line that shows it is there while the text
// beside it has room.
func (m model) layQuote(quoted []string, lead string, width int, band color.Color, refs claude.Refs) (lines [][]span, rows []saidRow) {
	edge := lipgloss.Width(lead)
	inner := width - edge - len(" ") - lipgloss.Width(quoteLine)
	if inner < minHangingText {
		for i, line := range quoted {
			for isQuoted := true; isQuoted; {
				line, isQuoted = claude.Unquoted(line)
			}
			quoted[i] = line
		}
		return m.layOut(quoted, claude.Fences(quoted), width, band, refs)
	}
	lines, rows = m.layOut(quoted, claude.Fences(quoted), inner, band, refs)
	moved := map[*table]bool{}
	for i, line := range lines {
		if i > 0 {
			lead = strings.Repeat(" ", edge)
		}
		lines[i] = append([]span{{lead, normal}, {quoteLine, dim}, {" " + quoteMark, normal}}, line...)
		for c := range rows[i].cells {
			rows[i].cells[c].at += width - inner
		}
		if t := rows[i].in; t != nil && !moved[t] {
			moved[t] = true
			for c := range t.starts {
				t.starts[c] += width - inner
			}
		}
	}
	return lines, rows
}

// codeRow is a line of code as a row of a width, on a band where the board has one, and cut off
// where it is too long.
func codeRow(code string, width int, band color.Color) []span {
	if band == nil && code == "" {
		return nil
	}
	if band == nil {
		return []span{{codeIndent + codeMarks + ansi.Truncate(code, max(0, width-len(codeIndent)), "..."), normal}}
	}
	code = codeIndent + codeMarks + ansi.Truncate(code, max(0, width-len(codeIndent)-codeMargin), "...")
	return []span{{code + strings.Repeat(" ", max(0, width-lipgloss.Width(code))), normal.Background(band)}}
}

// dressed reads the Markdown within a line into spans of a style: bold for what the line
// sets off as strong, slanted for what it emphasises, struck through for what it strikes, and
// underlined for a link. A break in the line is a span of its own, see segments.
func dressed(line string, style lipgloss.Style, band color.Color, refs claude.Refs) []span {
	runs := claude.Inline(line, refs)
	spans := make([]span, 0, len(runs))
	for _, run := range runs {
		as := style
		if run.Strong {
			as = as.Bold(true)
		}
		if run.Emph {
			as = as.Italic(true)
		}
		if run.Struck {
			as = as.Strikethrough(true)
		}
		if run.Link {
			as = as.Underline(true)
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

// wrapText breaks text into lines of a width, as ansi.Wrap does. That lets a dash at an end of a
// word go past the width, where the end of the line would be cut off, and then gets less room.
func wrapText(text string, width int) []string {
	for room := width; ; room-- {
		lines := strings.Split(ansi.Wrap(text, room, ""), "\n")
		if room <= 1 || !slices.ContainsFunc(lines, func(line string) bool { return ansi.StringWidth(line) > width }) {
			return lines
		}
	}
}

// lineBreak is the text of a span that a line of a message breaks at.
const lineBreak = "\n"

// segments splits the spans of a line where it breaks.
func segments(spans []span) (all [][]span) {
	from := 0
	for i, s := range spans {
		if s.text == lineBreak {
			all, from = append(all, spans[from:i]), i+1
		}
	}
	return append(all, spans[from:])
}

// oneLine is a line of spans with a space for each break.
func oneLine(spans []span) []span {
	spans = slices.Clone(spans)
	for i := range spans {
		if spans[i].text == lineBreak {
			spans[i].text = " "
		}
	}
	return spans
}

// textOf is the text of a line of spans.
func textOf(spans []span) string {
	var text strings.Builder
	for _, s := range spans {
		text.WriteString(s.text)
	}
	return text.String()
}

// wrapSpans breaks a line of spans into lines of a width: where it breaks of itself, and at the places
// where wrapText breaks its text.
func wrapSpans(spans []span, width int) [][]span {
	var lines [][]span
	for _, part := range segments(spans) {
		lines = append(lines, wrapLine(part, width)...)
	}
	return lines
}

// wrapLine is wrapSpans for a line without breaks.
func wrapLine(spans []span, width int) [][]span {
	text := textOf(spans)
	wrapped := wrapText(text, width)
	plain := func() [][]span {
		// The text is not what the spans hold, so it has the style of the first one.
		style := normal
		if len(spans) > 0 {
			style = spans[0].style
		}
		lines := make([][]span, len(wrapped))
		for i, part := range wrapped {
			if i > 0 {
				part = goesOn(1) + part
			}
			lines[i] = []span{{part, style}}
		}
		return lines
	}

	var lines [][]span
	at, of, end := 0, -1, 0 // where the text is read to, in which span, and where that one ends
	for i, part := range wrapped {
		var line []span
		before := at
		starts := i > 0 // whether the line is to have the mark of goesOn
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
			if starts {
				piece.WriteString(goesOn(at - before))
				starts = false
			}
			piece.WriteRune(r)
			at += utf8.RuneLen(r)
		}
		flush()
		if starts {
			line = append(line, span{goesOn(1), normal})
		}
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
