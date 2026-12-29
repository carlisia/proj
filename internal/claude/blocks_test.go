package claude

import (
	"slices"
	"testing"
)

func TestRules(t *testing.T) {
	for line, want := range map[string]bool{
		"---": true, "***": true, "___": true, "- - -": true, "  -----": true,
		"--": false, "--- a": false, "-*-": false, "===": false, "- one": false, "": false, "**bold**": false,
	} {
		if got := IsRule(line); got != want {
			t.Errorf("%q: got %v, want %v", line, got, want)
		}
	}
}

func TestHeadingOf(t *testing.T) {
	for line, want := range map[string]string{
		"# One": "One", "###### Six": "Six", "  ## In": "In", "#": "", "#123 is in": "-", "#!/bin/sh": "-", "####### Seven": "-", "a # b": "-",
	} {
		if got, isHeading := HeadingOf(line); isHeading != (want != "-") || isHeading && got != want {
			t.Errorf("%q: got %q, %v, want %q", line, got, isHeading, want)
		}
	}
}

func TestTaskOf(t *testing.T) {
	for line, want := range map[string]Task{
		"- [ ] a":      {"", "[ ]", "a"},
		"  * [x] a b":  {"  ", "[x]", "a b"},
		"1. [X] a":     {"1. ", "[X]", "a"},
		"- a [x] b":    {},
		"[x] a":        {},
		"- [x]":        {},
		"- [x](a.md) ": {},
		"- [y] a":      {},
	} {
		if got, isTask := TaskOf(line); got != want || isTask != (want != Task{}) {
			t.Errorf("%q: got %+v, %v, want %+v", line, got, isTask, want)
		}
	}
}

// A line of dashes right under text makes that a heading, but not under what is no paragraph.
func TestUnderlinedAt(t *testing.T) {
	for name, tt := range map[string]struct {
		lines   []string
		at      int
		count   int
		heading bool
	}{
		"dashes":              {[]string{"One", "---"}, 0, 1, true},
		"equals":              {[]string{"One", "two", "==="}, 0, 2, true},
		"an empty line":       {[]string{"One", "", "---"}, 0, 1, false},
		"stars":               {[]string{"One", "***"}, 0, 1, false},
		"an item":             {[]string{"- one", "---"}, 0, 0, false},
		"text of an item":     {[]string{"- one", "two", "---"}, 1, 1, false},
		"an indented item":    {[]string{"- one", "", "  two", "---"}, 2, 1, false},
		"a table":             {[]string{"| a |", "|---|", "| b |", "---"}, 0, 0, false},
		"a quote":             {[]string{"> one", "---"}, 0, 0, false},
		"after a block":       {[]string{"```", "a", "```", "One", "---"}, 3, 1, true},
		"the end":             {[]string{"One"}, 0, 1, false},
		"text before a block": {[]string{"One", "```", "---", "```"}, 0, 1, false},
	} {
		if count, heading := UnderlinedAt(tt.lines, Fences(tt.lines), tt.at); count != tt.count || heading != tt.heading {
			t.Errorf("%s: got %d, %v, want %d, %v", name, count, heading, tt.count, tt.heading)
		}
	}
}

func TestRefsOf(t *testing.T) {
	lines := []string{"[1]: https://a.io", " [The  Log]: x", "```", "[2]: y", "```", "[3]:", "see [4]: z"}
	var got []string
	for name := range RefsOf(lines, Fences(lines)) {
		got = append(got, name)
	}
	slices.Sort(got)
	if want := []string{"1", "the log"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
