package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/carlisia/rex-proj/internal/text"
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

// Whatever a transcript holds, nothing that an activity has to show can act on a terminal or
// reorder text. Its paths are as recorded, and Shown makes text of them.
func TestActivityHasNothingForATerminal(t *testing.T) {
	const dirt = "a\x1b[31mb\ac\u009bd\be\u202ef\x7fg\u0085h\u2028i\x1b]0;t\aj\u2067k"
	acts := func(text string) bool {
		return strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) })
	}
	line := func(content ...map[string]any) string {
		text, err := json.Marshal(map[string]any{
			"type": "assistant", "cwd": "/w/" + dirt, "gitBranch": dirt, "timestamp": "2026-01-02T03:04:05Z",
			"message": map[string]any{"model": "claude-opus-5-6-" + dirt, "content": content},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	steps := line(
		map[string]any{"type": "tool_use", "name": dirt, "input": map[string]any{"command": "echo " + dirt, "description": dirt}},
		map[string]any{"type": "tool_use", "name": dirt, "input": map[string]any{"file_path": "/x/" + dirt}},
		map[string]any{"type": "tool_use", "name": dirt, "input": map[string]any{"description": dirt}},
	)
	recap := localCommand(t, "recap", printed("We "+dirt+". Next: do "+dirt+"."))
	seen := 0
	var walk func(at string, v reflect.Value)
	walk = func(at string, v reflect.Value) {
		switch {
		case v.Kind() == reflect.String && !strings.HasSuffix(at, "Dir") && !strings.Contains(at, "Worked"):
			text := v.String()
			if strings.Contains(at, ".Said[") {
				text = strings.ReplaceAll(text, "\t", "") // which code keeps
			}
			if seen++; acts(text) {
				t.Errorf("%s is %q", at, v.String())
			}
		case v.Kind() == reflect.Slice:
			for i := range v.Len() {
				walk(fmt.Sprintf("%s[%d]", at, i), v.Index(i))
			}
		case v.Kind() == reflect.Struct && v.Type() != reflect.TypeFor[time.Time]():
			for i := range v.NumField() {
				walk(at+"."+v.Type().Field(i).Name, v.Field(i))
			}
		}
	}
	for name, message := range map[string]string{
		"a question": "# " + dirt + "\n\n \t- [" + dirt + "](" + dirt + ")\n\n```" + dirt + "\n\t" + dirt + "\n```\n\nWant `" + dirt + "`?",
		"a commit":   "Run:\n\n```\ngit commit -m '" + dirt + "'\n```\n",
	} {
		writeTranscript(t, strings.Join([]string{recap, steps, line(map[string]any{"type": "text", "text": message})}, "\n"))
		did := new(Reader).Activity("s1")
		if did.Goal == "" || did.StaleNext == "" || did.Branch == "" || len(did.Steps) < 4 || did.Asks == (did.Commit.Title != "") {
			t.Fatalf("%s: the transcript is not read as meant: %+v", name, did)
		}
		walk(name, reflect.ValueOf(did))
		if got := text.Shown(did.Dir); did.Dir != "/w/"+dirt || acts(got) || !strings.HasPrefix(got, "/w/a[31mbc") {
			t.Errorf("%s: the folder %q shows as %q", name, did.Dir, got)
		}
	}
	if seen < 20 {
		t.Errorf("only %d texts were looked at", seen)
	}
	if path := "/home/a  b/\U0001f469\u200d\U0001f4bb"; text.Shown(path) != path {
		t.Errorf("%q shows as %q", path, text.Shown(path))
	}
}
