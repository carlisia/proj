package claude

import (
	"os"
	"strings"
	"testing"
)

func TestActivityText(t *testing.T) {
	big := `{"type":"attachment","x":"` + strings.Repeat("y", 1<<20) + `"}`
	for name, tc := range map[string]struct {
		lines []string
		want  string
	}{
		"first line, without Markdown": {[]string{asking, hello}, "Done. See the log"},
		"closing question":             {[]string{hello, asking, sidework}, "Want the rest too?"},
		"tool call after text":         {[]string{hello, bash, result}, "Done. See the log"},
		"text after a tool call":       {[]string{bash, result, hello}, "Done. See the log"},
		"far from the end":             {[]string{hello, big, big, `{"type":"assist`}, "Done. See the log"},
		"terminal escapes":             {[]string{escapes}, "abcd"},
		"nothing":                      {[]string{result}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeTranscript(t, strings.Join(tc.lines, "\n"))
			var r Reader
			if got := r.Activity("s1").Text; got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			// Growth must be noticed.
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if _, err := f.WriteString("\n" + asking + "\n"); err != nil {
				t.Fatal(err)
			}
			if got := r.Activity("s1").Text; got != "Want the rest too?" {
				t.Errorf("after growing: %q", got)
			}
		})
	}
	if got := new(Reader).Activity("missing").Text; got != "" {
		t.Errorf("missing transcript: %q", got)
	}
}
