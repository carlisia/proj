// Package text makes text that comes from outside fit to show in a terminal.
package text

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Shown is a name or a path as text to show: without control characters and the marks that
// reorder text. The path itself is for finding the folder and telling it apart.
func Shown(path string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, path)
}

// OneLine makes one line of text that comes from outside, with nothing in it that a terminal obeys:
// no escape sequence, and nothing that Inert takes out.
func OneLine(text string) string { return Inert(ansi.Strip(text)) }

// Inert puts text on one line, with a space for each control character and without the marks
// that reorder text, which can make a command read as another one.
func Inert(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return ' '
		case unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, text)
	return strings.Join(strings.Fields(text), " ")
}
