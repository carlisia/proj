package claude

import (
	"encoding/json"
	"strings"
	"testing"
)

// The branch is that of the latest step that says where the session was.
func TestActivityBranch(t *testing.T) {
	step := func(cwd, branch string) string {
		entry := map[string]any{"type": "assistant", "message": map[string]any{
			"content": []map[string]string{{"type": "text", "text": "Done."}},
		}}
		if cwd != "" {
			entry["cwd"], entry["gitBranch"] = cwd, branch
		}
		line, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	for name, tt := range map[string]struct {
		lines       []string
		dir, branch string
	}{
		"the latest step":          {[]string{step("/work/a", "main"), step("/work/b", "fix/login")}, "/work/b", "fix/login"},
		"a step that names no dir": {[]string{step("/work/a", "main"), step("", "")}, "/work/a", "main"},
		"no branch":                {[]string{step("/work/a", "main"), step("/tmp/x", "HEAD")}, "/tmp/x", ""},
		"outside a repository":     {[]string{step("/work/a", "main"), step("/tmp/x", "")}, "/tmp/x", ""},
		"a name a terminal reads":  {[]string{step("/work/a", "ma\u001b[31min")}, "/work/a", "main"},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			got := new(Reader).Activity("s1")
			if got.Dir != tt.dir || got.Branch != tt.branch {
				t.Errorf("in %q on %q, want %q on %q", got.Dir, got.Branch, tt.dir, tt.branch)
			}
		})
	}
}
