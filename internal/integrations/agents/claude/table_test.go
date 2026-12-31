package claude

import (
	"reflect"
	"strings"
	"testing"
)

func TestTableAt(t *testing.T) {
	for name, tt := range map[string]struct {
		said   string
		rows   [][]string // nil where there is no table
		aligns []Align
		lines  int
	}{
		"a table":                  {"| a | b |\n| --- | --- |\n| 1 | 2 |\n\n| 3 | 4 |", [][]string{{"a", "b"}, {"1", "2"}}, []Align{Left, Left}, 3},
		"sides":                    {"|a|b|c|d|\n|:--|:-:|--:|-|", [][]string{{"a", "b", "c", "d"}}, []Align{Left, Center, Right, Left}, 2},
		"no bars at the ends":      {"a | b\n--- | ---\n1 | 2", [][]string{{"a", "b"}, {"1", "2"}}, []Align{Left, Left}, 3},
		"empty headings":           {"| | b |\n|---|---|\n| 1 | |", [][]string{{"", "b"}, {"1", ""}}, []Align{Left, Left}, 3},
		"too few and too many":     {"|a|b|\n|-|-:|\n|1|\n|1|2|3|", [][]string{{"a", "b", ""}, {"1", "", ""}, {"1", "2", "3"}}, []Align{Left, Right, Left}, 4},
		"bars that are text":       {"|a|b|\n|-|-|\n| x \\| y | `p|q` `r\\|s` |", [][]string{{"a", "b"}, {"x | y", "`p|q` `r|s`"}}, []Align{Left, Left}, 3},
		"a backtick alone":         {"|a|b|\n|-|-|\n| ` | b |\n| \\", [][]string{{"a", "b"}, {"`", "b"}, {"\\", ""}}, []Align{Left, Left}, 4},
		"a line without bars":      {"|a|b|\n|-|-|\nmore", [][]string{{"a", "b"}, {"more", ""}}, []Align{Left, Left}, 3},
		"a list after it":          {"|a|b|\n|-|-|\n- c | d", [][]string{{"a", "b"}}, []Align{Left, Left}, 2},
		"a heading after it":       {"|a|b|\n|-|-|\n## c | d", [][]string{{"a", "b"}}, []Align{Left, Left}, 2},
		"a block after it":         {"|a|b|\n|-|-|\n```\n|1|2|\n```", [][]string{{"a", "b"}}, []Align{Left, Left}, 2},
		"a tab in a cell":          {"|a\tb|\n|-|", [][]string{{"a b"}}, []Align{Left}, 2},
		"other numbers of cells":   {"| a | b |\n| --- |\n| 1 | 2 |", nil, nil, 0},
		"no delimiters":            {"| a | b |\n| 1 | 2 |", nil, nil, 0},
		"rows without their start": {"| --- | --- |\n| 1 | 2 |", nil, nil, 0},
		"a heading over a rule":    {"a | b\n---", nil, nil, 0},
		"within a code block":      {"```\n| a |\n| - |\n```", nil, nil, 0},
		"a last line":              {"| a |", nil, nil, 0},
		"an item of a list":        {"- a | b\n--- | ---", nil, nil, 0},
	} {
		lines := strings.Split(tt.said, "\n")
		at := 0
		if lines[0] == "```" {
			at = 1
		}
		got := TableAt(lines, Fences(lines), at)
		if want := (Table{tt.rows, tt.aligns, tt.lines}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
}
