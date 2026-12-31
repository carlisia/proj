package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const (
	hello    = `{"type":"assistant","message":{"content":[{"type":"text","text":"## **Done.** See [the log](x)\n\nmore"}]}}`
	asking   = `{"type":"assistant","message":{"content":[{"type":"text","text":"Built it.\n\nWant the ` + "`rest`" + ` too?"}]}}`
	sidework = `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"subagent"}]}}`
	bash     = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"x","description":"Run tests"}}]}}`
	escapes  = `{"type":"assistant","message":{"content":[{"type":"text","text":"a\u001b[31mb\u001b]0;title\u0007c\u202ed"}]}}`
	result   = `{"type":"user","message":{"content":[{"type":"tool_result","content":"\"assistant\""}]}}`
	// A line of the system that is neither a recap nor what a command printed.
	turn = `{"type":"system","subtype":"turn_duration","durationMs":1200}`
)

// localCommand is the line that Claude Code writes for what a command of its own printed,
// such as /recap. A command that is "" is one that the line does not name.
func localCommand(t *testing.T, command, content string) string {
	t.Helper()
	entry := map[string]any{"type": "system", "subtype": "local_command", "level": "info", "isSidechain": false, "content": content}
	if command != "" {
		entry["commandRun"] = map[string]string{"command": command, "args": ""}
	}
	line, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	return string(line)
}

// printed is what a command of Claude Code's own printed, as a transcript holds it.
func printed(text string) string {
	return "<local-command-stdout>" + text + "</local-command-stdout>"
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
