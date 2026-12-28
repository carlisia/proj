package claude

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestActivity(t *testing.T) {
	stamp := func(ago time.Duration, line string) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+time.Now().Add(-ago).UTC().Format(time.RFC3339Nano)+`",`, 1)
	}
	run := `{"type":"assistant","message":{"model":"claude-opus-5-6","content":[` +
		`{"type":"tool_use","name":"Bash","input":{"command":"cd \"/a b\" && go test ./...\nmore","description":"Run tests"}},` +
		`{"type":"tool_use","name":"Edit","input":{"file_path":"/x/y.go"}}]}}`
	writeTranscript(t, strings.Join([]string{
		stamp(2*time.Hour, asking), stamp(time.Hour, asking), stamp(2*time.Minute, hello), stamp(time.Minute, run),
	}, "\n"))
	got := new(Reader).Activity("s1")
	if got.Model != "Opus 5.6" {
		t.Errorf("model %q", got.Model)
	}
	want := []Step{
		{Said: true, Text: "Want the rest too?"},
		{Said: true, Text: "Want the rest too?"},
		{Said: true, Text: "Done. See the log"},
		{Command: true, Note: "Run tests", Text: "go test ./..."},
		{Text: "Edit y.go"},
	}
	if !slices.Equal(got.Steps, want) {
		t.Errorf("steps %+v", got.Steps)
	}
}
