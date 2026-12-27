package claude

import (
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
}

// piece is a part of a line as Inline reads it: text, a code span, or a run of marks.
type piece struct {
	text          string
	code          bool
	mark          byte // '*' or '_' for a run of marks that can set text off
	opens, closes bool // whether text can start after the marks, and end before them
	partner       int  // the piece with the marks at the other end of the text, or -1
}

const (
	marks    = "*_"
	maxMarks = 3 // asterisks in a row that still set text off: strong and emphasised

	// A mark opens after one of openers, and text can end with one of closers.
	openers = "([{\"'\u201c\u2018"
	closers = ")]}\"'\u201d\u2019.,;:!?%\u2026"
)

// Inline reads the Markdown within a line: its code spans, and the text that asterisks
// and underscores set off. The runs it returns are the line without those marks.
//
// A mark sets text off only where it touches that text on one side and stands free on the
// other: after the start of the line, a space or an opening bracket or quote, and before
// its end, a space or closing punctuation. So the underscores of a name, the asterisk of a
// glob or of a product, and the mark of a list stay as they are, and so does a mark with
// no partner in its line. Underscores in a row are never marks. A backslash before a mark
// or a backtick makes it plain text.
func Inline(line string) []Run {
	pieces := readPieces(line)
	// A closing run of marks pairs with the nearest open one of its kind and length, and
	// those that opened in between are plain text.
	var open []int
	for i, p := range pieces {
		if p.mark == 0 {
			continue
		}
		paired := false
		for j := len(open) - 1; j >= 0 && p.closes && !paired; j-- {
			if o := open[j]; pieces[o].mark == p.mark && len(pieces[o].text) == len(p.text) {
				pieces[o].partner, pieces[i].partner = i, o
				open, paired = open[:j], true
			}
		}
		if !paired && p.opens {
			open = append(open, i)
		}
	}

	var runs []Run
	strong, emph := 0, 0
	add := func(text string, code bool) {
		run := Run{Text: text, Strong: strong > 0, Emph: emph > 0, Code: code}
		if n := len(runs); n > 0 && runs[n-1].Strong == run.Strong && runs[n-1].Emph == run.Emph && !runs[n-1].Code && !code {
			runs[n-1].Text += text
			return
		}
		runs = append(runs, run)
	}
	for i, p := range pieces {
		if p.mark == 0 || p.partner < 0 {
			add(p.text, p.code)
			continue
		}
		step := 1
		if p.partner < i {
			step = -1
		}
		// One mark emphasises, two make strong, and three do both.
		if len(p.text) != 2 {
			emph += step
		}
		if len(p.text) >= 2 {
			strong += step
		}
	}
	return runs
}

// readPieces splits a line into its text, its code spans and its runs of marks.
func readPieces(line string) []piece {
	var found []piece
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			found = append(found, piece{text: text.String(), partner: -1})
			text.Reset()
		}
	}
	for i := 0; i < len(line); {
		c := line[i]
		n := 1
		for i+n < len(line) && line[i+n] == c {
			n++
		}
		switch {
		case c == '\\' && i+1 < len(line) && strings.IndexByte(marks+"`", line[i+1]) >= 0:
			text.WriteByte(line[i+1])
			i += 2
			continue
		case c == '`':
			if span, size := spanOfCode(line[i:], n); size > 0 {
				flush()
				found = append(found, piece{text: span, code: true, partner: -1})
				i += size
				continue
			}
		case strings.IndexByte(marks, c) >= 0 && n <= maxMarks && (c == '*' || n == 1):
			before, _ := utf8.DecodeLastRuneInString(line[:i])
			after, _ := utf8.DecodeRuneInString(line[i+n:])
			opens := (i == 0 || unicode.IsSpace(before) || strings.ContainsRune(openers+marks, before)) && startsText(after)
			closes := i > 0 && endsText(before) && standsFree(line[i+n:])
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

// undressed is a line without the marks that Inline reads.
func undressed(line string) string {
	var text strings.Builder
	for _, run := range Inline(line) {
		text.WriteString(run.Text)
	}
	return text.String()
}
