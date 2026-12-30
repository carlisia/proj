package claude

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

var (
	link = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)

	// leading is all that a line can have of marks before its words, as "> - [x] " has
	// three. picture is what sets a link to a picture apart, and strong and struck are the
	// marks around text that Inline leaves, as around a path. Those of a glob touch a slash
	// inside: "**/" before a name, or "/**" after one.
	leading = regexp.MustCompile(`^(?:(?:#+|>|[-*+]|\d+[.)])\s+)+(?:\[[ xX]\]\s+)?`)
	picture = regexp.MustCompile(`!(\[[^\]]+\]\()`)
	strong  = regexp.MustCompile(`(^|[\s([{"'])\*\*([^\s*](?:[^*]*[^\s*/])?)\*\*`)
	struck  = regexp.MustCompile(`~~([^\s~](?:[^~]*[^\s~])?)~~`)
)

// Plain is text on one line without its Markdown and without anything a terminal would act
// on. An asterisk or an underscore that belongs to a name or to a glob stays.
func Plain(text string) string {
	text = picture.ReplaceAllString(leading.ReplaceAllString(printable(text), ""), "$1")
	text = undressed(link.ReplaceAllString(text, "$1"))
	return struck.ReplaceAllString(strong.ReplaceAllString(text, "$1$2"), "$1")
}

// Shown is a path that a transcript names, as text to show: without control characters and the
// marks that reorder text. The path itself is for finding the folder and telling it apart.
func Shown(path string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, path)
}

// written is a line of a message as it is, without its end and without anything that a terminal
// would act on but tabs.
func written(line string) string {
	const joiner = '\u200d' // makes one character of several
	return strings.Map(func(r rune) rune {
		if r != '\t' && r != joiner && (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)) {
			return -1
		}
		return r
	}, ansi.Strip(line))
}

// printable puts text on one line, without anything a terminal would act on.
func printable(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, ansi.Strip(text))
	return strings.Join(strings.Fields(text), " ")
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
