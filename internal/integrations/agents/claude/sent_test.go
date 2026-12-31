package claude

import (
	"os"
	"strings"
	"testing"
	"time"
)

// The latest message of the user is told from all else that a transcript has under the type
// of the user, and is found however far back it is.
func TestActivitySent(t *testing.T) {
	at := time.Date(2026, 12, 24, 8, 24, 37, 0, time.UTC)
	stamp := func(at time.Time, line string) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+at.Format(time.RFC3339Nano)+`",`, 1)
	}
	const (
		human    = `"origin":{"kind":"human"}`
		typed    = `{"type":"user","message":{"content":"Paint it."},` + human + `}`
		queued   = `{"type":"attachment","attachment":{"type":"queued_command","prompt":"Green.",` + human + `}}`
		injected = `{"type":"user","isMeta":true,"message":{"content":"Mind the rules."}}`
		notice   = `{"type":"user","message":{"content":"It is over."},"origin":{"kind":"task-notification"}}`
		peer     = `{"type":"attachment","attachment":{"type":"queued_command","prompt":"Hi.","origin":{"kind":"peer"}}}`
		command  = `{"type":"user","message":{"content":"<command-name>/model</command-name>"}}`
		hook     = `{"type":"attachment","attachment":{"type":"hook",` + human + `}}`
		subagent = `{"type":"user","isSidechain":true,"message":{"content":"Count."},` + human + `}`
		quoting  = `{"type":"user","message":{"content":[{"type":"tool_result","content":"{\"origin\":{\"kind\":\"human\"}"}]}}`
		nested   = `{"type":"user","toolUseResult":{` + human + `},"message":{"content":[]},"origin":{"kind":"peer"}}`
		answer   = `{"type":"assistant",` + human + `,"message":{"content":[]}}`
	)
	later := at.Add(time.Hour)
	var others []string
	for _, line := range []string{result, injected, notice, peer, command, hook, subagent, quoting, nested, answer, hello} {
		others = append(others, stamp(later, line))
	}
	rest := strings.Join(others, "\n")
	steps := strings.Repeat("\n"+bash, maxSteps)
	picture := `{"type":"user","message":{"content":[{"type":"image","source":{"data":"` + strings.Repeat("iVBOR", 300_000) + `"}}]}}`
	for name, tt := range map[string]struct {
		text string
		want time.Time
	}{
		"typed":                {stamp(at, typed) + "\n" + rest, at},
		"sent during a turn":   {stamp(at, queued) + "\n" + rest, at},
		"the newest of two":    {stamp(at, typed) + "\n" + stamp(later, queued) + "\n" + rest, later},
		"far back":             {stamp(at, typed) + "\n" + picture + "\n" + picture + "\n" + rest + steps, at},
		"none":                 {rest, time.Time{}},
		"none that has a time": {typed + "\n" + rest, time.Time{}},
	} {
		writeTranscript(t, tt.text)
		if got := new(Reader).Activity("s1"); !got.Sent.Equal(tt.want) || got.Text != "Done. See the log" {
			t.Errorf("%s: sent at %v with %q, want %v", name, got.Sent, got.Text, tt.want)
		}
	}

	// A reader keeps the time while the transcript grows, and takes that of a newer message,
	// which it reads once its line is whole.
	path := writeTranscript(t, stamp(at, typed)+"\n"+rest+"\n")
	r := new(Reader)
	sent := func(when string, want time.Time) {
		t.Helper()
		if got := r.Activity("s1"); !got.Sent.Equal(want) {
			t.Errorf("%s: sent at %v, want %v", when, got.Sent, want)
		}
	}
	more := func(text string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	sent("at first", at)
	more(picture + "\n" + rest + "\n")
	sent("after it grew", at)
	next := stamp(later, typed)
	more(next[:len(next)-3])
	sent("with half a line", at)
	more(next[len(next)-3:] + "\n")
	sent("with that line whole", later)
	// A shorter transcript under the same name is another session.
	if err := os.WriteFile(path, []byte(rest+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sent("with another in its place", time.Time{})
}
