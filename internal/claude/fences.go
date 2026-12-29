package claude

import (
	"regexp"
	"strings"
)

// Fenced is where a line of a message stands to the message's fenced blocks.
type Fenced int

const (
	Outside Fenced = iota // in no block
	Opens                 // starts a block
	Inside                // in a block
	Closes                // ends a block
)

// fence is a line that can start or end a fenced block. The zero value is any other line.
type fence struct {
	indent int    // how far in its marks are
	listed bool   // whether it is the first line of a list item, as "- ```sh" is
	marks  string // three or more backticks or tildes
	info   string // what follows them, such as the name of a language
}

var fenceLine = regexp.MustCompile("^((?:[ \t]*(?:[-*+]|\\d+[.)])[ \t]+)*)([ \t]*)(`{3,}|~{3,})(.*)")

func readFence(line string) fence {
	parts := fenceLine.FindStringSubmatch(line)
	if parts == nil {
		return fence{}
	}
	f := fence{listed: parts[1] != "", marks: parts[3], info: strings.TrimSpace(parts[4])}
	f.indent = len(strings.ReplaceAll(parts[1]+parts[2], "\t", "    "))
	if f.marks[0] == '`' && strings.Contains(f.info, "`") {
		return fence{} // a code span
	}
	return f
}

// Fences reads the fenced blocks of a message as Markdown has them, and returns where each of
// its lines stands. A block ends at a line that has nothing but at least as many of the marks
// that it starts with, no more than three spaces further in, or else with the message.
//
// It differs from Markdown for a block that shows others with as many marks as its own. When
// each of those has its end, the block goes on to an end of its own: Claude writes such blocks,
// and what follows one is no code.
func Fences(lines []string) []Fenced {
	at, fences := make([]Fenced, len(lines)), make([]fence, len(lines))
	for i, line := range lines {
		fences[i] = readFence(line)
	}
	for i := 0; i < len(lines); i++ {
		if fences[i].marks == "" {
			continue
		}
		at[i] = Opens
		end := i + 1 + fences[i].end(fences[i+1:])
		for i++; i < end; i++ {
			at[i] = Inside
		}
		if end < len(lines) {
			at[end] = Closes
		}
	}
	return at
}

// end returns which of the lines after the start of a block ends it, or their number when none
// does.
func (f fence) end(lines []fence) int {
	first, shown := len(lines), 0 // first is the end as Markdown has it
	for i, g := range lines {
		switch {
		case g.marks == "" || g.marks[0] != f.marks[0] || len(g.marks) < len(f.marks):
		case g.info != "":
			shown++
		case g.listed || g.indent > f.indent+3:
		case shown == 0:
			return i
		default:
			first = min(first, i)
			shown--
		}
	}
	return first
}
