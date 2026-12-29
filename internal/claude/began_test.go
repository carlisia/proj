package claude

import (
	"os"
	"strings"
	"testing"
	"time"
)

// A session began at the first time that its transcript has, which comes after lines that
// have none. That time stays what it is while the transcript grows, and is looked for again
// in a transcript that has none so far.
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

	// A session whose transcript has no time so far has none, and has one once that does.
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
