package claude

import (
	"slices"
	"strings"
)

// said returns a message line by line, for Activity.Said. Empty lines are left out where they
// come first, last, or after another.
//
// Of a message longer than maxSaid lines it returns the last ones, and how many come earlier.
func said(message string) (lines []string, earlier int) {
	whole := slices.Collect(strings.Lines(message))
	for i, at := range Fences(whole) {
		line := whole[i]
		if at == Inside {
			// Code keeps all of its empty lines.
			lines = append(lines, cut(written(line)))
			continue
		}
		text := printable(line)
		if text == "" && (len(lines) == 0 || lines[len(lines)-1] == "") {
			continue
		}
		if text != "" {
			indent := strings.TrimRight(line, "\r\n")
			indent = indent[:len(indent)-len(strings.TrimLeft(indent, " \t"))]
			text = strings.ReplaceAll(indent, "\t", "    ") + text
		}
		lines = append(lines, cut(text))
	}
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	if earlier = len(lines) - maxSaid; earlier <= 0 {
		return lines, 0
	}
	if lines[earlier] == "" {
		earlier++
	}
	last := lines[earlier:]
	if at := Fences(lines); at[earlier] == Inside || at[earlier] == Closes {
		start := earlier
		for at[start] != Opens {
			start--
		}
		block := readFence(lines[start])
		last = slices.Insert(last, 0, strings.Repeat(" ", block.indent)+block.marks)
	}
	return last, earlier
}

// cut takes the middle out of a line that is longer than maxLine. What is left is longer than that
// still, also without the halves of two characters, which is how IsCut knows it. So a line is cut as
// it is shown: anything taken out of it later could make it too short for that.
func cut(line string) string {
	if len(line) <= maxLine {
		return line
	}
	const half = maxLine/2 + 2
	return strings.ToValidUTF8(line[:half], "") + " ... " + strings.ToValidUTF8(line[len(line)-half:], "")
}

// IsCut reports whether a line of Activity.Said lacks what was between its start and its end.
func IsCut(line string) bool { return len(line) > maxLine }
