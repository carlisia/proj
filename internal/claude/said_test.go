package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	hello    = `{"type":"assistant","message":{"content":[{"type":"text","text":"## **Done.** See [the log](x)\n\nmore"}]}}`
	asking   = `{"type":"assistant","message":{"content":[{"type":"text","text":"Built it.\n\nWant the ` + "`rest`" + ` too?"}]}}`
	sidework = `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"subagent"}]}}`
	bash     = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"x","description":"Run tests"}}]}}`
	escapes  = `{"type":"assistant","message":{"content":[{"type":"text","text":"a\u001b[31mb\u001b]0;title\u0007c\u202ed"}]}}`
	result   = `{"type":"user","message":{"content":[{"type":"tool_result","content":"\"assistant\""}]}}`
)

func TestSaid(t *testing.T) {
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
			if got := r.Said("s1"); got != tc.want {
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
			if got := r.Said("s1"); got != "Want the rest too?" {
				t.Errorf("after growing: %q", got)
			}
		})
	}
	if got := new(Reader).Said("missing"); got != "" {
		t.Errorf("missing transcript: %q", got)
	}
}

func writeTranscript(t *testing.T, text string) string {
	t.Helper()
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	path := filepath.Join(config, "projects", "-work", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
