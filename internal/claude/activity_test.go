package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	hello    = `{"type":"assistant","message":{"content":[{"type":"text","text":"## **Done.** See [the log](x)\n\nmore"}]}}`
	asking   = `{"type":"assistant","message":{"content":[{"type":"text","text":"Built it.\n\nWant the ` + "`rest`" + ` too?"}]}}`
	sidework = `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"subagent"}]}}`
	bash     = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"x","description":"Run tests"}}]}}`
	escapes  = `{"type":"assistant","message":{"content":[{"type":"text","text":"a\u001b[31mb\u001b]0;title\u0007c\u202ed"}]}}`
	result   = `{"type":"user","message":{"content":[{"type":"tool_result","content":"\"assistant\""}]}}`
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

// A session began at the first time that its transcript tells, which comes after lines that
// tell none. That time stays what it is while the transcript grows, and is looked for again
// in a transcript that tells none so far.
func TestActivityBegan(t *testing.T) {
	at := time.Date(2026, 12, 24, 8, 24, 37, 0, time.UTC)
	stamp := func(at time.Time, line string) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+at.Format(time.RFC3339Nano)+`",`, 1)
	}
	head := `{"type":"mode","mode":"default"}` + "\n" + `{"type":"session-owner","pid":1}` + "\n"
	said := `{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}`
	start := `{"type":"attachment","attachment":{"type":"hook"}}`
	grown := func(t *testing.T, path, more string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(more); err != nil {
			t.Fatal(err)
		}
	}

	path := writeTranscript(t, head+stamp(at, start)+"\n"+"not JSON\n"+stamp(at.Add(time.Hour), said)+"\n")
	r := new(Reader)
	if got := r.Activity("s1"); !got.Began.Equal(at) || got.Text != "Done." {
		t.Errorf("the session began at %v with %q, want at %v", got.Began, got.Text, at)
	}
	grown(t, path, stamp(at.Add(2*time.Hour), said)+"\n")
	if got := r.Activity("s1"); !got.Began.Equal(at) || !got.SaidAt.Equal(at.Add(2*time.Hour)) {
		t.Errorf("after it grew, the session began at %v and said its last at %v", got.Began, got.SaidAt)
	}

	// A transcript that tells no time so far has none, and has one once it tells it.
	path = writeTranscript(t, head+said+"\n")
	r = new(Reader)
	if got := r.Activity("s1"); !got.Began.IsZero() || got.Text != "Done." {
		t.Errorf("a transcript with no time began at %v, with %q", got.Began, got.Text)
	}
	grown(t, path, stamp(at, said)+"\n")
	if got := r.Activity("s1"); !got.Began.Equal(at) {
		t.Errorf("once it tells a time, the session began at %v, want %v", got.Began, at)
	}

	// A first time further in than maxHead is not looked for.
	writeTranscript(t, head+`{"type":"attachment","text":"`+strings.Repeat("x", maxHead)+`"}`+"\n"+stamp(at, said)+"\n")
	if got := new(Reader).Activity("s1"); !got.Began.IsZero() || !got.SaidAt.Equal(at) {
		t.Errorf("a time past the head: the session began at %v and said its last at %v", got.Began, got.SaidAt)
	}
	// A shorter transcript under the same name is another session, with a start of its own.
	path = writeTranscript(t, head+stamp(at, said)+"\n"+stamp(at.Add(time.Hour), said)+"\n")
	r = new(Reader)
	if got := r.Activity("s1"); !got.Began.Equal(at) {
		t.Fatalf("the session began at %v, want %v", got.Began, at)
	}
	if err := os.WriteFile(path, []byte(head+stamp(at.Add(5*time.Hour), said)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.Activity("s1"); !got.Began.Equal(at.Add(5 * time.Hour)) {
		t.Errorf("another transcript in its place began at %v, want %v", got.Began, at.Add(5*time.Hour))
	}
}

// The whole of the latest message is there line by line, with the Markdown that tells what
// a line is or how it dresses its words, and without its links.
func TestActivitySaid(t *testing.T) {
	entry := func(text string) string {
		quoted, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return `{"type":"assistant","message":{"content":[{"type":"text","text":` + string(quoted) + `}]}}`
	}
	fence := "```"
	message := "\n\n## **Done.** See [the log](x)\n\n\n- one\n  - `two`\n\n" + fence + "go\n\tx := `y` // **z**\n" + fence + "\n" +
		"| a | b |\r\n\u001b[31mred\u001b[0m\n \n\nWant the *rest*?\n\n"
	want := []string{
		"## **Done.** See the log", "", "- one", "  - `two`", "", fence + "go", "    x := `y` // **z**", fence,
		"| a | b |", "red", "", "Want the *rest*?",
	}
	writeTranscript(t, strings.Join([]string{entry("An older one."), entry(message), bash}, "\n"))
	if got := new(Reader).Activity("s1"); !slices.Equal(got.Said, want) || got.Text != "Want the rest?" {
		t.Errorf("said %q, with the line %q; want %q", got.Said, got.Text, want)
	}

	// Of a long message the end is there, with how many lines come before it.
	var long strings.Builder
	for i := range maxSaid + 50 {
		fmt.Fprintf(&long, "line %d\n", i+1)
	}
	writeTranscript(t, entry(long.String()))
	if got := new(Reader).Activity("s1"); len(got.Said) != maxSaid || got.Said[0] != "line 51" || got.Said[maxSaid-1] != fmt.Sprintf("line %d", maxSaid+50) || got.Earlier != 50 {
		t.Errorf("a long message has %d lines after %d, from %q", len(got.Said), got.Earlier, got.Said[0])
	}
	// A fenced block that the cut falls in is opened again, and an empty line is not first.
	cut := strings.Repeat("early\n", 9) + fence + "sh\n" + strings.Repeat("code\n", 20) + fence + "\n" + strings.Repeat("late\n", maxSaid-11)
	writeTranscript(t, entry(cut))
	if got := new(Reader).Activity("s1"); len(got.Said) != maxSaid+1 || !slices.Equal(got.Said[:3], []string{fence, "code", "code"}) || got.Said[11] != fence || got.Earlier != 20 {
		t.Errorf("a block that the cut falls in starts %q after %d lines, with %d lines", got.Said[:3], got.Earlier, len(got.Said))
	}
	writeTranscript(t, entry("early\n\n"+strings.Repeat("late\n", maxSaid)))
	if got := new(Reader).Activity("s1"); len(got.Said) != maxSaid || got.Said[0] != "late" || got.Earlier != 2 {
		t.Errorf("after an empty line the end starts with %q after %d lines, with %d lines", got.Said[0], got.Earlier, len(got.Said))
	}
	short := new(Reader)
	writeTranscript(t, entry("one\ntwo"))
	if got := short.Activity("s1"); len(got.Said) != 2 || got.Earlier != 0 || !got.SaidAt.IsZero() {
		t.Errorf("a short message has %d lines after %d, said at %v", len(got.Said), got.Earlier, got.SaidAt)
	}
	// The message has the time of its entry, and not that of what Claude did after it.
	at := time.Date(2026, 12, 27, 9, 30, 0, 0, time.UTC)
	stamp := func(line string, at time.Time) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+at.Format(time.RFC3339Nano)+`",`, 1)
	}
	writeTranscript(t, strings.Join([]string{stamp(entry("An older one."), at.Add(-time.Hour)), stamp(entry("The last one."), at), stamp(bash, at.Add(time.Minute))}, "\n"))
	if got := new(Reader).Activity("s1"); got.Text != "The last one." || !got.SaidAt.Equal(at) {
		t.Errorf("%q was said at %v, want %v", got.Text, got.SaidAt, at)
	}
	writeTranscript(t, bash)
	if got := new(Reader).Activity("s1").Said; got != nil {
		t.Errorf("without a message: %q", got)
	}
}

func TestModelName(t *testing.T) {
	for id, want := range map[string]string{
		"claude-opus-5-6": "Opus 5.6", "claude-haiku-4-5-20251001": "Haiku 4.5",
		"claude-sonnet-4-20250514": "Sonnet 4", "<synthetic>": "",
	} {
		if got := modelName(id); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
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

func TestActivityCommit(t *testing.T) {
	say := func(text string) string {
		line, err := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{
			"content": []map[string]string{{"type": "text", "text": text}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	fence := "```"
	block := func(command string) string { return "Done.\n\n" + fence + "fish\n" + command + "\n" + fence + "\n" }
	ready := say(block("git add a.go \\\n    b.go \\\n    && git commit -m \"fix: Say \\\"when\\\" it breaks\"") + "\nI left c.go out.")
	run := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`
	for name, tt := range map[string]struct {
		lines []string
		want  string
	}{
		"command, then a closing line": {[]string{hello, ready}, `fix: Say "when" it breaks`},
		"single quotes":                {[]string{say(block("git commit -m 'feat: Add it'"))}, "feat: Add it"},
		"another directory":            {[]string{say(block("git -C ../x commit --message=\"docs: Fix\""))}, "docs: Fix"},
		"no title":                     {[]string{say(block("git add a && git commit"))}, Untitled},
		"the last of two blocks":       {[]string{say(block("git commit -m one") + block("git commit -m \"two\""))}, "two"},
		"only the first line":          {[]string{say(block("git commit -m \"one\n\nbody\""))}, "one"},
		"outside a block":              {[]string{say("Run `git commit -m \"x\"` when ready.")}, ""},
		"another command":              {[]string{say(block("git commit-graph write && git status"))}, ""},
		"at work after the command":    {[]string{ready, run}, ""},
		"an older message":             {[]string{ready, hello}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			if got := new(Reader).Activity("s1").Commit.Title; got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestActivityCommitPlace(t *testing.T) {
	at := time.Now().Add(-time.Minute).UTC().Truncate(time.Millisecond)
	fence := "```"
	line, err := json.Marshal(map[string]any{
		"type": "assistant", "cwd": "/work/repo", "timestamp": at.Format(time.RFC3339Nano),
		"message": map[string]any{"content": []map[string]string{
			{"type": "text", "text": "Done.\n" + fence + "\ngit commit -m \"fix: It\"\n" + fence},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeTranscript(t, string(line))
	activity := new(Reader).Activity("s1")
	got := activity.Commit
	if got.Title != "fix: It" || got.Dir != "/work/repo" || !got.At.Equal(at) {
		t.Errorf("got %+v, at %v", got, at)
	}
	if activity.Dir != "/work/repo" {
		t.Errorf("the session is in %q", activity.Dir)
	}
}

// A session can sit in one repository and offer a commit in another.
func TestActivityCommitWorked(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	offered := time.Now().Add(-3 * History)
	entry := func(ago time.Duration, content map[string]any) string {
		line, err := json.Marshal(map[string]any{
			"type": "assistant", "cwd": "/work/repo", "timestamp": offered.Add(-ago).Format(time.RFC3339Nano),
			"message": map[string]any{"content": []any{content}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	run := func(ago time.Duration, command string) string {
		return entry(ago, map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]string{"command": command}})
	}
	fence := "```"
	writeTranscript(t, strings.Join([]string{
		run(2*History, "cd /too/old && ls"),
		run(5*time.Minute, "cd ~/dots\nls; cd \"/a b\" && ls"),
		run(4*time.Minute, "git -C ../side status; cd $D"),
		entry(3*time.Minute, map[string]any{"type": "tool_use", "name": "Edit", "input": map[string]string{"file_path": "/x/y.go"}}),
		entry(0, map[string]any{"type": "text", "text": "Done.\n" + fence + "\ngit -C ../other commit -m \"fix: It\"\n" + fence}),
	}, "\n"))
	activity := new(Reader).Activity("s1")
	want := []string{"/work/other", "/x", "/work/side", "/home/me/dots", "/a b"}
	if got := activity.Commit.Worked; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestActivityAsks(t *testing.T) {
	opening := `{"type":"assistant","message":{"content":[{"type":"text","text":"Why?\n\nBecause."}]}}`
	run := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`
	for name, tt := range map[string]struct {
		lines []string
		want  bool
	}{
		"closing question":       {[]string{hello, asking}, true},
		"opening question":       {[]string{opening}, false},
		"no question":            {[]string{asking, hello}, false},
		"at work after question": {[]string{asking, run}, false},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			if got := new(Reader).Activity("s1").Asks; got != tt.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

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
