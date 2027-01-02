package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// boxed is the end of a screen of Claude Code, with rows in its prompt and a line under it.
func boxed(under string, rows ...string) string {
	line := "\x1b[37m" + strings.Repeat("\u2500", 40) + "\x1b[0m\r\n"
	return "\u23fa Done.\r\n\r\n" + line + strings.Join(rows, "\r\n") + "\r\n" + line + "  " + under + "\r\n\r\n"
}

// What the user has in the prompt is told from what Claude Code shows there by itself, and a
// screen without a prompt from one whose prompt is empty.
func TestPromptOn(t *testing.T) {
	const mark = "\u276f\u00a0"
	for name, tt := range map[string]struct {
		screen string
		found  bool
		typed  string
	}{
		"empty":                       {boxed("42%", mark), true, ""},
		"empty, with a dim mark":      {boxed("42%", "\x1b[2m"+mark+"\x1b[0m"), true, ""},
		"empty, with a cursor":        {boxed("42%", mark+"\x1b[7m \x1b[0m"), true, ""},
		"a suggestion":                {boxed("42%", mark+"\x1b[2mrun the tests\x1b[0m"), true, ""},
		"one with the cursor on it":   {boxed("42%", mark+"\x1b[7mr\x1b[0m\x1b[2mun the tests\x1b[0m"), true, ""},
		"half-written":                {boxed("42%", mark+"run the \x1b[7m \x1b[0m"), true, "runthe"},
		"one letter under the cursor": {boxed("42%", mark+"\x1b[7mr\x1b[0m"), true, "r"},
		"in a color with a 2 in it":   {boxed("42%", mark+"\x1b[38;2;2;2;2m/rex-proj-checkpoint\x1b[38;5;2m 26\x1b[39m"), true, "/rex-proj-checkpoint26"},
		"with a hint behind it":       {boxed("42%", mark+"/rex-proj-checkpoint \x1b[2m[PROJECT]\x1b[22m"), true, "/rex-proj-checkpoint"},
		"of two rows":                 {boxed("42%", mark+"one", "  two"), true, "onetwo"},
		"an earlier prompt above":     {boxed("42%", mark+"old") + boxed("42%", mark), true, ""},
		"with a name in its line": {
			"\u2500\u2500 seeds " + strings.Repeat("\u2500", 9) + "\n" + mark + "\n" + strings.Repeat("\u2500", 18) + "\n", true, "",
		},
		"a shell command":      {boxed("42%", "!\u00a0ls"), false, ""},
		"a question to choose": {strings.Repeat("\u2500", 40) + "\n Bash command\n\u276f 1. Yes\n  2. No\n\n Esc to cancel\n", false, ""},
		"a shell":              {"$ ls\r\nREADME.md\r\n$ ", false, ""},
		"nothing":              {"", false, ""},
		"a shell after Claude": {boxed("42%", mark) + strings.Repeat("$ ls\r\nREADME.md\r\n", 9), false, ""},
		"a question under it":  {boxed("42%", mark) + strings.Repeat("\u2500", 40) + "\n Allow?\n\u276f 1. Yes\n", false, ""},
	} {
		got, found := PromptOn(tt.screen)
		if found != tt.found || got.Typed != tt.typed {
			t.Errorf("%s: got %q, %v; want %q, %v", name, got.Typed, found, tt.typed, tt.found)
		}
	}
}

// Text may be typed in an empty prompt alone, and with the keys of vim in one that says it is in
// insert mode: any other letter is a command there.
func TestPromptTakes(t *testing.T) {
	empty, _ := PromptOn(boxed("42%", "\u276f\u00a0"))
	inserts, _ := PromptOn(boxed("-- INSERT -- 42%", "\u276f\u00a0"))
	full, _ := PromptOn(boxed("-- INSERT -- 42%", "\u276f\u00a0hm"))
	for name, tt := range map[string]struct {
		settings, state       string
		empty, inserts, taken string // the errors
	}{
		"plain":                {`{}`, `{}`, "", "", "its prompt has text in it"},
		"vim in the settings":  {`{"editorMode":"vim"}`, `{}`, "its prompt is not in insert mode", "", "its prompt has text in it"},
		"vim in its own state": {`{}`, `{"editorMode":"vim"}`, "its prompt is not in insert mode", "", "its prompt has text in it"},
		"files that say none":  {`{`, `[]`, "", "", "its prompt has text in it"},
	} {
		config := t.TempDir()
		t.Setenv("CLAUDE_CONFIG_DIR", config)
		for file, text := range map[string]string{"settings.json": tt.settings, ".claude.json": tt.state} {
			if err := os.WriteFile(filepath.Join(config, file), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range []struct {
			prompt Prompt
			want   string
		}{{empty, tt.empty}, {inserts, tt.inserts}, {full, tt.taken}} {
			got := ""
			if err := p.prompt.Takes(); err != nil {
				got = err.Error()
			}
			if got != p.want {
				t.Errorf("%s: a prompt %+v says %q, want %q", name, p.prompt, got, p.want)
			}
		}
	}
}
