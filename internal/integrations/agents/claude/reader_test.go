package claude

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// A reader is asked about several sessions at once, and about one of them by two commands of the
// board: each gets what its own transcript says.
func TestActivitySideBySide(t *testing.T) {
	dir := filepath.Dir(writeTranscript(t, hello))
	const sessions = 20
	said := func(n int) string {
		return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"text","text":"This is %d."}]}}`+"\n", n)
	}
	path := func(n int) string { return filepath.Join(dir, fmt.Sprintf("n%d.jsonl", n)) }
	for n := range sessions {
		if err := os.WriteFile(path(n), []byte(said(n)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var r Reader
	for look := range 3 {
		var all sync.WaitGroup
		for n := range 2 * sessions {
			all.Go(func() {
				want := fmt.Sprintf("This is %d.", n%sessions+look)
				if got := r.Activity(fmt.Sprintf("n%d", n%sessions)); got.Text != want {
					t.Errorf("look %d, session %d: %q, want %q", look, n%sessions, got.Text, want)
				}
			})
		}
		all.Wait()
		for n := range sessions {
			f, err := os.OpenFile(path(n), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = f.WriteString(said(n + look + 1))
			f.Close()
		}
	}
}

// The last message of a session stays known while the session works on, also when so much comes after
// it that a look reads none of it. It asks and offers nothing then, as more has happened since. A
// newer message takes its place, and a transcript that got shorter is another one.
func TestActivityKeepsTheLastMessage(t *testing.T) {
	picture := `{"type":"user","message":{"content":[{"type":"image","source":{"data":"` + strings.Repeat("iVBOR", 60_000) + `"}}]}}`
	steps := strings.Repeat(bash+"\n", maxSteps+2)
	path := writeTranscript(t, hello+"\n"+asking+"\n")
	grow := func(text string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	r := new(Reader)
	first := r.Activity("s1")
	if first.Text == "" || !first.Asks {
		t.Fatalf("the message is read as %+v", first)
	}
	grow(picture + "\n" + picture + "\n" + steps)
	r.Activity("s1")
	// The file has another message in the place of that one, which a look that goes back to it finds.
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Replace(whole, []byte("Built"), []byte("Baked"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		grow(steps)
		got := r.Activity("s1")
		if got.Text != first.Text || !slices.Equal(got.Said, first.Said) || got.Earlier != first.Earlier || !got.SaidAt.Equal(first.SaidAt) {
			t.Errorf("the message is %q, want %q", got.Text, first.Text)
		}
		if got.Asks || got.Commit.Title != "" || len(got.Steps) != maxSteps {
			t.Errorf("it asks (%v) or offers %q after %d steps", got.Asks, got.Commit.Title, len(got.Steps))
		}
	}
	grow(hello + "\n" + picture + "\n" + steps)
	if got := r.Activity("s1"); got.Text != "Done. See the log" {
		t.Errorf("the newer message is %q", got.Text)
	}
	if err := os.WriteFile(path, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.Activity("s1"); got.Text != "" {
		t.Errorf("another transcript has the message %q", got.Text)
	}
}

// Reading the transcript of a session at work again, whose last message is far back.
func BenchmarkReadAgain(b *testing.B) {
	path := filepath.Join(b.TempDir(), "s.jsonl")
	result := `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + strings.Repeat("a line of a file ", 500) + `"}]}}`
	// Claude Code writes a time in each line. Without one in the first, every read would look
	// through the whole transcript for when the session started.
	first := strings.Replace(hello, `{`, `{"timestamp":"2026-12-24T10:00:00Z",`, 1)
	if err := os.WriteFile(path, []byte(first+"\n"+strings.Repeat(bash+"\n"+result+"\n", 4000)), 0o644); err != nil {
		b.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		b.Fatal(err)
	}
	read := func(before searched) (Activity, searched, bool) {
		f, err := os.Open(path)
		if err != nil {
			b.Fatal(err)
		}
		defer f.Close()
		return readActivity(f, info.Size(), before)
	}
	_, before, _ := read(searched{})
	b.ReportAllocs()
	for b.Loop() {
		if got, _, ok := read(before); !ok || got.Text == "" || got.Started.IsZero() {
			b.Fatal("the message or the start is not read")
		}
	}
}
