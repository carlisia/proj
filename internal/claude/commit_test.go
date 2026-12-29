package claude

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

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
		"a block that does not end":    {[]string{say("Run:\n" + fence + "\ngit commit -m 'one'\n")}, ""},
		"nothing but the block":        {[]string{hello, say(fence + "sh\ngit commit -m 'one'\n" + fence)}, "one"},
		"at work after the command":    {[]string{ready, run}, ""},
		"an older message":             {[]string{ready, hello}, ""},

		// Single quotes are read as fish writes them: \' is a quote, \\ a backslash, and a
		// backslash before anything else is itself.
		"an apostrophe, as fish writes it": {[]string{say(block("git add a.go \\\n  && git commit -m 'Don\\'t crash on an empty file'"))}, "Don't crash on an empty file"},
		"a backslash, as fish writes it":   {[]string{say(block(`git commit -m 'Read C:\\temp'`))}, `Read C:\temp`},
		"a backslash before a letter":      {[]string{say(block(`git commit -m 'Match \d+ in a title'`))}, `Match \d+ in a title`},
		// A title that goes on after its quotes, or that the shell works out, is not read.
		"an apostrophe, as sh writes it":  {[]string{say(block(`git commit -m 'Don'"'"'t crash on an empty file'`))}, Untitled},
		"an apostrophe, sh's other way":   {[]string{say(block(`git commit -m 'Don'\''t crash on an empty file'`))}, Untitled},
		"a message from a heredoc":        {[]string{say(block("git commit -m \"$(cat <<'EOF'\nFix the parser\n\nBody.\nEOF\n)\""))}, Untitled},
		"a title from a variable":         {[]string{say(block(`git commit -m "fix: $what"`))}, Untitled},
		"a dollar sign":                   {[]string{say(block(`git commit -m "fix: Cost \$5"`))}, "fix: Cost $5"},
		"a title after -am":               {[]string{say(block(`git commit -am "Fix the parser"`))}, Untitled},
		"a command right after the title": {[]string{say(block(`git commit -m "fix: It"; git push`))}, "fix: It"},
		// The title is what git log has for it, or the commit would seem to wait for ever.
		"a backslash in double quotes": {[]string{say(block(`git commit -m "fix: Match \d+, \"x\" and \\"`))}, `fix: Match \d+, "x" and \`},
		"two lines before the body":    {[]string{say(block("git commit -m 'fix: It\nand that\n\nbody'"))}, "fix: It and that"},
		"an empty line first":          {[]string{say(block("git commit -m '\nfix: It'"))}, "fix: It"},
		"the title of a tag after it":  {[]string{say(block("git commit -F a.txt && git tag -a v1 -m 'Release v1'"))}, Untitled},
		"that on the next line":        {[]string{say(block("git commit\ngit tag -a v1 -m 'Release v1'"))}, Untitled},
		"in a subshell":                {[]string{say(block(`(cd ../x && git commit -m 'fix: It')`))}, "fix: It"},
		"a directory in single quotes": {[]string{say(block("git -C '01 Projects/P-026 Gaps skill' add a.md \\\n" +
			"  && git -C '01 Projects/P-026 Gaps skill' \\\n    commit -m 'Add the notes'"))}, "Add the notes"},
		"a directory in double quotes":   {[]string{say(block(`git -C "01 Projects/P-026 Gaps skill" commit -m "Add the notes"`))}, "Add the notes"},
		"a directory, and single quotes": {[]string{say(block(`git -C ../proj commit -m 'Add the notes'`))}, "Add the notes"},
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
		// The commit's own directory is Commit.Dir, and is not among the others.
		run(6*time.Minute, "cd /work/repo && git -C . status"),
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
