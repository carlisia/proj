package claude

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Run is a stretch of a line of Markdown, and how the line dresses it.
type Run struct {
	Text   string
	Strong bool // between two pairs of asterisks
	Emph   bool // between two asterisks, or two underscores
	Code   bool // a code span, whose text is as it was written
	Struck bool // between two pairs of tildes
	Link   bool // what a link shows
	Break  bool // the line goes on in a new one; Text is a line end
}

// piece is a part of a line as Inline reads it: text, runs that marks around them can set off as they
// are, such as a code span or a link, or a run of marks.
type piece struct {
	text          string
	runs          []Run
	mark          byte // one of marks for a run of marks that can set text off
	opens, closes bool // whether text can start after the marks, and end before them
	partner       int  // the piece with the marks at the other end of the text, or -1
}

const (
	marks    = "*_~"
	maxMarks = 3 // asterisks in a row that still set text off: strong and emphasised

	// A mark opens after one of openers, and text can end with one of closers.
	openers = "([{\"'\u201c\u2018"
	closers = ")]}\"'\u201d\u2019.,;:!?%\u2026"

	// A backslash makes one of plainAfter plain text, and one of plainFirst at the start of the line.
	plainAfter = marks + "`[]<>&!#"
	plainFirst = "-+="
)

// entities are the characters that Inline reads by their names.
var entities = map[string]string{
	"&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": "\"", "&#39;": "'", "&nbsp;": "\u00a0",
}

var lineBreak = regexp.MustCompile(`^(?i:<br\s*/?>)`)

// Inline reads the Markdown within a line: its code spans, its links, the text that asterisks,
// underscores and tildes set off, the entities, and "<br>". The runs it returns are the line without
// those marks. A link shows its text, or its address where it has none, see linkAt. The refs are
// those of the message.
//
// A mark sets text off only where it touches that text on one side and stands free on the
// other: after the start of the line, a space or an opening bracket or quote, and before
// its end, a space or closing punctuation. So the underscores of a name, the asterisk of a
// glob or of a product, and the mark of a list stay as they are, and so does a mark with
// no partner in its line. Underscores in a row are never marks, and neither is one tilde. A
// backslash before a mark or a backtick makes it plain text.
func Inline(line string, refs Refs) []Run {
	pieces := readPieces(line, refs)
	// A closing run of marks pairs with the nearest open one of its kind and length, and
	// those that opened in between are plain text.
	var open []int
	waiting := map[string]int{} // how many of open there are, by their marks
	for i, p := range pieces {
		if p.mark == 0 {
			continue
		}
		if p.closes && waiting[p.text] > 0 {
			for pieces[i].partner < 0 {
				o := open[len(open)-1]
				open = open[:len(open)-1]
				waiting[pieces[o].text]--
				if pieces[o].text == p.text {
					pieces[o].partner, pieces[i].partner = i, o
				}
			}
		} else if p.opens {
			open = append(open, i)
			waiting[p.text]++
		}
	}

	var runs []Run
	var text strings.Builder // of the last run, which has it once the run is whole
	end := func() {
		if len(runs) > 0 {
			runs[len(runs)-1].Text = text.String()
			text.Reset()
		}
	}
	strong, emph, struck := 0, 0, 0
	add := func(run Run) {
		if !run.Break {
			run.Strong, run.Emph, run.Struck = run.Strong || strong > 0, run.Emph || emph > 0, run.Struck || struck > 0
		}
		if n := len(runs); n > 0 && !run.Code && !run.Break {
			if last := runs[n-1]; last == (Run{last.Text, run.Strong, run.Emph, false, run.Struck, run.Link, false}) {
				text.WriteString(run.Text)
				return
			}
		}
		end()
		text.WriteString(run.Text)
		runs = append(runs, run)
	}
	for i, p := range pieces {
		if p.mark == 0 || p.partner < 0 {
			for _, run := range p.runs {
				add(run)
			}
			if p.text != "" {
				add(Run{Text: p.text})
			}
			continue
		}
		step := 1
		if p.partner < i {
			step = -1
		}
		if p.mark == '~' {
			struck += step
			continue
		}
		// One mark emphasises, two make strong, and three do both.
		if len(p.text) != 2 {
			emph += step
		}
		if len(p.text) >= 2 {
			strong += step
		}
	}
	end()
	return runs
}

// readPieces splits a line into its text, its code spans and links, and its runs of marks.
func readPieces(line string, refs Refs) []piece {
	var found []piece
	alone := map[int]bool{} // the lengths of runs of backticks that have no partner from here on
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			found = append(found, piece{text: text.String(), partner: -1})
			text.Reset()
		}
	}
	whole := func(size int, runs ...Run) int {
		flush()
		found = append(found, piece{runs: runs, partner: -1})
		return size
	}
	for i := 0; i < len(line); {
		c := line[i]
		n := 1
		for i+n < len(line) && line[i+n] == c && c != '[' && c != 'h' && c != 'H' {
			n++
		}
		if n == 1 && (strings.IndexByte("[!<", c) >= 0 || (c == 'h' || c == 'H') && scheme(line[i:]) > 0) {
			if shown, size := linkAt(line, i, refs); size > 0 {
				i += whole(size, shown...)
				continue
			}
		}
		switch {
		case c == '&':
			if name := entityAt(line[i:]); name != "" {
				text.WriteString(entities[name])
				i += len(name)
				continue
			}
		case c == '<':
			if size := len(lineBreak.FindString(line[i:])); size > 0 {
				said := strings.TrimRight(text.String(), " ")
				text.Reset()
				text.WriteString(said)
				i += whole(size, Run{Text: "\n", Break: true})
				i += len(line[i:]) - len(strings.TrimLeft(line[i:], " "))
				continue
			}
		case c == '\\' && i+1 < len(line) && (strings.IndexByte(plainAfter, line[i+1]) >= 0 || i == 0 && strings.IndexByte(plainFirst, line[1]) >= 0):
			text.WriteByte(line[i+1])
			i += 2
			continue
		case c == '`' && !alone[n]:
			if span, size := spanOfCode(line[i:], n); size > 0 {
				i += whole(size, Run{Text: span, Code: true})
				continue
			}
			alone[n] = true
		case c == '*' && n <= maxMarks || c == '_' && n == 1 || c == '~' && n == 2:
			before, _ := utf8.DecodeLastRuneInString(line[:i])
			after, _ := utf8.DecodeRuneInString(line[i+n:])
			isWhole := text.Len() == 0 && len(found) > 0 && len(found[len(found)-1].runs) > 0 // what is before
			opens := (i == 0 || unicode.IsSpace(before) || strings.ContainsRune(openers+marks, before)) && (startsText(after) || startsWhole(line, i+n, refs))
			closes := i > 0 && (isWhole || endsText(before)) && standsFree(line[i+n:])
			if c == '~' {
				// Tildes set off a path as well, which starts and ends with neither.
				opens = opens || (i == 0 || unicode.IsSpace(before) || strings.ContainsRune(openers+marks, before)) && i+n < len(line) && !unicode.IsSpace(after)
				closes = closes || i > 0 && !unicode.IsSpace(before) && standsFree(line[i+n:])
			}
			if opens || closes {
				flush()
				found = append(found, piece{text: line[i : i+n], mark: c, opens: opens, closes: closes, partner: -1})
				i += n
				continue
			}
		}
		text.WriteString(line[i : i+n])
		i += n
	}
	flush()
	return found
}

// spanOfCode reads the code span that a line starts with, between two runs of n backticks. It
// returns the code and how much of the line the span takes, which is 0 when the backticks
// have no partner. A space at either end of the code only keeps it off the backticks.
func spanOfCode(line string, n int) (code string, size int) {
	for at := n; at < len(line); {
		if line[at] != '`' {
			at++
			continue
		}
		end := at
		for end < len(line) && line[end] == '`' {
			end++
		}
		if end-at == n {
			code = line[n:at]
			if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
				code = code[1 : len(code)-1]
			}
			return code, end
		}
		at = end
	}
	return "", 0
}

// entityAt returns the name of the entity that a text starts with, if Inline reads it.
func entityAt(text string) string {
	if end := strings.IndexByte(text[:min(len(text), len("&quot;"))], ';'); end > 0 && entities[text[:end+1]] != "" {
		return text[:end+1]
	}
	return ""
}

// startsWhole reports whether an entity, a picture or an address in angle brackets is at a place of a
// line, which marks can set off as they can text.
func startsWhole(line string, at int, refs Refs) bool {
	if at == len(line) || strings.IndexByte("&!<", line[at]) < 0 {
		return false
	}
	_, size := linkAt(line, at, refs)
	return size > 0 || entityAt(line[at:]) != ""
}

// startsText reports whether text that marks set off can start with a rune: a letter, a
// digit, an opening bracket or quote, a code span, or marks of the other kind.
func startsText(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(openers+marks+"`", r)
}

// endsText reports whether such text can end with a rune.
func endsText(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(closers+marks+"`", r)
}

// standsFree reports whether marks before the rest of a line close what they set off: the
// rest is empty, or starts with a space, with other marks, or with closing punctuation
// that one of those follows. The dot of "0*.patch" is no such punctuation.
func standsFree(rest string) bool {
	rest = strings.TrimLeft(rest, closers)
	next, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || unicode.IsSpace(next) || strings.ContainsRune(marks, next)
}

// undressed is a line without the marks that Inline reads, and with a space for a break.
func undressed(line string) string {
	var text strings.Builder
	for _, run := range Inline(line, nil) {
		if run.Break {
			run.Text = " "
		}
		text.WriteString(run.Text)
	}
	return text.String()
}
