package claude

import (
	"regexp"
	"slices"
	"strings"
)

// Table is a table of a message. Every row has a cell for each column, which is Markdown and can be
// empty, and the first row is the heading.
type Table struct {
	Rows   [][]string
	Aligns []Align // one for each column
	Lines  int     // that it takes in the message
}

// Align is the side of a column that its cells are at.
type Align int

const (
	Left Align = iota
	Center
	Right
)

var (
	delimiter = regexp.MustCompile(`^:?-+:?$`)

	// otherBlock matches a line that is a heading, a quote, a list item or a rule.
	otherBlock = regexp.MustCompile(`^\s*(?:#{1,6}(?:\s|$)|>|(?:[-+*]|\d+[.)])(?:\s|$)|(?:-\s*){3,}$|(?:_\s*){3,}$|(?:\*\s*){3,}$)`)
)

// TableAt reads the table that starts at one of the lines of a message, whose Fences are given. It
// has no Lines where none does.
//
// As in GitHub's Markdown, a table is a line of headings and a line of delimiters with as many cells,
// and goes on to an empty line or one that starts another block. It differs from that in two things,
// so that nothing which Claude wrote is lost: a bar in a code span is text, and a row can have more
// cells than the heading.
func TableAt(lines []string, fences []Fenced, at int) Table {
	if at+1 >= len(lines) || !strings.Contains(lines[at], "|") || !strings.Contains(lines[at+1], "|") ||
		fences[at] != Outside || fences[at+1] != Outside || otherBlock.MatchString(lines[at]) {
		return Table{}
	}
	heading, marks := cellsOf(lines[at]), cellsOf(lines[at+1])
	if len(heading) != len(marks) {
		return Table{}
	}
	t := Table{Rows: [][]string{heading}, Lines: 2}
	for _, mark := range marks {
		if !delimiter.MatchString(mark) {
			return Table{}
		}
		align := Left
		if strings.HasSuffix(mark, ":") {
			if align = Right; strings.HasPrefix(mark, ":") {
				align = Center
			}
		}
		t.Aligns = append(t.Aligns, align)
	}
	for i := at + 2; i < len(lines) && fences[i] == Outside && strings.TrimSpace(lines[i]) != "" && !otherBlock.MatchString(lines[i]); i++ {
		t.Rows = append(t.Rows, cellsOf(lines[i]))
		t.Lines++
	}
	columns := 0
	for _, row := range t.Rows {
		columns = max(columns, len(row))
	}
	for i, row := range t.Rows {
		t.Rows[i] = append(row, make([]string, columns-len(row))...)
	}
	t.Aligns = append(t.Aligns, make([]Align, columns-len(t.Aligns))...)
	return t
}

// cellsOf splits a row of a table at its bars. One after a backslash, or in a code span, is text.
func cellsOf(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(strings.ReplaceAll(line, "\t", " ")), "|")
	var cells []string
	var cell strings.Builder
	for i := 0; i < len(line); {
		size := 1
		switch {
		case strings.HasPrefix(line[i:], `\|`):
			i++
		case line[i] == '\\':
			size = min(2, len(line)-i)
		case line[i] == '`':
			n := len(line[i:]) - len(strings.TrimLeft(line[i:], "`"))
			_, size = spanOfCode(line[i:], n)
			size = max(size, n)
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
			i++
			continue
		}
		part := line[i : i+size]
		if part[0] == '`' {
			part = strings.ReplaceAll(part, `\|`, "|")
		}
		cell.WriteString(part)
		i += size
	}
	if last := strings.TrimSpace(cell.String()); last != "" || len(cells) == 0 {
		cells = append(cells, last)
	}
	return slices.Clip(cells)
}
