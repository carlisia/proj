package claude

import (
	"regexp"
	"strings"
)

var (
	headingLine = regexp.MustCompile(`^\s*#{1,6}(?:\s+|$)`)
	ruleLine    = regexp.MustCompile(`^ {0,3}(?:(?:-\s*){3,}|(?:_\s*){3,}|(?:\*\s*){3,})$`)
	underline   = regexp.MustCompile(`^ {0,3}(?:-{2,}|={2,})\s*$`)
	quoteLine   = regexp.MustCompile(`^\s*> ?`)
	taskLine    = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+(\[[ xX]\])\s+(\S.*)$`)
)

// HeadingOf returns the text of a line that is a heading after "#", and whether it is one.
func HeadingOf(line string) (text string, isHeading bool) {
	if !startsWith(line, "#") {
		return line, false
	}
	mark := headingLine.FindString(line)
	return line[len(mark):], mark != ""
}

// IsRule reports whether a line outside a fenced block is a rule across the text: three or more of
// "-", "_" or "*". A line of dashes that UnderlinedAt has is none.
func IsRule(line string) bool { return startsWith(line, "-_*") && ruleLine.MatchString(line) }

// startsWith reports whether the text of a line starts with one of some marks. Most lines start with
// none, which is much faster to see so than with an expression.
func startsWith(line, marks string) bool {
	line = strings.TrimLeft(line, " \t")
	return line != "" && strings.IndexByte(marks, line[0]) >= 0
}

// Unquoted returns a line of a quote without its mark, and whether it is one. The rest can be a line of
// a quote in that one.
func Unquoted(line string) (rest string, isQuoted bool) {
	if !startsWith(line, ">") {
		return line, false
	}
	mark := quoteLine.FindString(line)
	return line[len(mark):], mark != ""
}

// Task is an item of a task list.
type Task struct {
	Lead string // the indent, with the number of an item that has one
	Box  string // "[ ]", or "[x]" for one that is done
	Text string
}

// Done reports whether the task is done.
func (t Task) Done() bool { return t.Box != "[ ]" }

// TaskOf reads a line as an item of a task list, and reports whether it is one.
func TaskOf(line string) (t Task, isTask bool) {
	if !strings.Contains(line, "] ") {
		return Task{}, false
	}
	parts := taskLine.FindStringSubmatch(line)
	if parts == nil {
		return Task{}, false
	}
	t = Task{Lead: parts[1], Box: parts[3], Text: parts[4]}
	if len(parts[2]) > 1 {
		t.Lead += parts[2] + " "
	}
	return t, true
}

// UnderlinedAt returns how many lines of text start at one of the lines of a message, whose Fences are
// given, and whether they are a heading: a line of "-" or "=" right under them makes them one, as
// Markdown has it. That line is the one after them.
func UnderlinedAt(lines []string, fences []Fenced, at int) (count int, isHeading bool) {
	isText := func(i int) bool {
		return fences[i] == Outside && strings.TrimSpace(lines[i]) != "" &&
			(!startsWith(lines[i], "#>-+*_0123456789") || !otherBlock.MatchString(lines[i]))
	}
	end := at
	for ; end < len(lines); end++ {
		if end > at && fences[end] == Outside && startsWith(lines[end], "-=") && underline.MatchString(lines[end]) {
			// Under an item of a list or a quote such a line is a rule, or text.
			isPart := at > 0 && strings.TrimSpace(lines[at-1]) != "" && fences[at-1] == Outside && partOfBlock.MatchString(lines[at-1])
			return end - at, !isPart && (indentOf(lines[at]) < 2 || indentOf(lines[at]) <= indentOf(lines[end]))
		}
		if !isText(end) || TableAt(lines, fences, end).Lines > 0 {
			break
		}
	}
	return end - at, false
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

// partOfBlock matches a line that the text after it goes on with: an item of a list, or a quote.
var partOfBlock = regexp.MustCompile(`^\s*(?:>|(?:[-+*]|\d+[.)])\s)`)
