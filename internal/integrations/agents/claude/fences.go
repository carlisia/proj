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
	ends := map[fence][]int{} // what ends returns, by what of a fence it goes by
	for i := 0; i < len(lines); i++ {
		if fences[i].marks == "" {
			continue
		}
		at[i] = Opens
		start := fence{indent: fences[i].indent, marks: fences[i].marks}
		if ends[start] == nil {
			ends[start] = start.ends(fences)
		}
		end := ends[start][i+1]
		for i++; i < end; i++ {
			at[i] = Inside
		}
		if end < len(lines) {
			at[end] = Closes
		}
	}
	return at
}

// ends returns, for each line, which one ends a block with the marks of f that has that line as its
// first, or the number of lines when none does. It goes through the lines once, from the last to the
// first, since a message can have thousands of blocks.
func (f fence) ends(lines []fence) []int {
	ends := make([]int, len(lines)+1)
	ends[len(lines)] = len(lines)
	first := len(lines)     // the nearest end as Markdown has it
	shown := 0              // how many more blocks start than end, from the last line back to this one
	closed := map[int]int{} // the nearest end after which shown is this
	for i := len(lines) - 1; i >= 0; i-- {
		switch g := lines[i]; {
		case g.marks == "" || g.marks[0] != f.marks[0] || len(g.marks) < len(f.marks):
		case g.info != "":
			shown++
		case g.listed || g.indent > f.indent+3:
		default:
			first, closed[shown] = i, i
			shown--
		}
		ends[i] = first
		// The end of its own is the first one that ends more blocks than start from here on.
		if own, has := closed[shown+1]; has {
			ends[i] = own
		}
	}
	return ends
}
