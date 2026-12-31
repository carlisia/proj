package claude

import (
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

// What a reader keeps of a transcript is of that transcript alone. Claude Code can take out a message
// that it wrote, and go on: by the next look the transcript can be longer than it was, with other lines.
func TestActivityOfATranscriptThatWentBack(t *testing.T) {
	const (
		first  = `{"type":"user","timestamp":"2026-12-24T08:00:00Z","origin":{"kind":"human"},"message":{"content":"Paint it."}}`
		second = `{"type":"user","timestamp":"2026-12-24T13:00:00Z","origin":{"kind":"human"},"message":{"content":"Red."}}`
		titled = `{"type":"custom-title","customTitle":"Boat"}`
		older  = `{"type":"system","subtype":"away_summary","content":"Building the shed."}`
		newer  = `{"type":"system","subtype":"away_summary","content":"Painting the boat."}`
	)
	long := strings.Replace(hello, "more", strings.Repeat("more ", 200), 1)
	far := `{"type":"user","message":{"content":"` + strings.Repeat("x", 1<<18) + `"}}`
	steps := strings.TrimSuffix(strings.Repeat(bash+"\n", maxSteps+2), "\n")
	// With it, the end that is read first starts in the step before it.
	cut := strings.Repeat("x", 1<<18-len(bash)-len(steps)+7)
	for name, tt := range map[string]struct{ was, is []string }{
		"a prompt where a message was": {[]string{first, long}, []string{first, second, long, long}},
		"a recap that is gone":         {[]string{older, hello, newer, far, hello, steps}, []string{older, hello, far, hello, steps, steps}},
		"a message that is gone":       {[]string{far, asking, long}, []string{far, asking, bash, cut, steps}},
		"another start and title":      {[]string{titled, first, hello}, []string{second, long, long}},
	} {
		path := writeTranscript(t, strings.Join(tt.was, "\n")+"\n")
		reader := new(Reader)
		was := reader.Activity("s1")
		if err := os.WriteFile(path, []byte(strings.Join(tt.is, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		got, want := reader.Activity("s1"), new(Reader).Activity("s1")
		if !reflect.DeepEqual(got, want) || reflect.DeepEqual(got, was) {
			t.Errorf("%s: sent %v, started %v, goal %q, title %q, text %q; want %v, %v, %q, %q, %q", name,
				got.Sent, got.Started, got.Goal, got.Title, got.Text, want.Sent, want.Started, want.Goal, want.Title, want.Text)
		}
	}
}

// failing is a transcript on a disk that fails for each read that starts before a byte.
type failing struct {
	*strings.Reader
	before int64
}

func (f failing) ReadAt(to []byte, at int64) (int, error) {
	if at < f.before {
		return 0, syscall.EIO
	}
	return f.Reader.ReadAt(to, at)
}

// What could not be read for a search is searched again, and is not taken for a part that has nothing.
func TestSearchAfterAReadThatFailed(t *testing.T) {
	const (
		first = `{"type":"user","timestamp":"2026-12-24T08:00:00Z","origin":{"kind":"human"},"message":{"content":"Paint it."}}`
		about = `{"type":"system","subtype":"away_summary","content":"Painting the boat."}`
	)
	text := strings.Join([]string{first, about, strings.Repeat("x", 3<<20), hello, strings.Repeat(bash+"\n", maxSteps+2)}, "\n")
	size := int64(len(text))
	got, found, read := readActivity(failing{strings.NewReader(text), 1 << 20}, size, searched{})
	if !read || got.Text != "Done. See the log" || got.Goal != "" || !found.failed {
		t.Errorf("while a part cannot be read: read %v, text %q, goal %q, failed %v", read, got.Text, got.Goal, found.failed)
	}
	got, found, read = readActivity(failing{strings.NewReader(text), 0}, size, found)
	if !read || got.Goal != "Painting the boat." || got.Sent.IsZero() || found.failed {
		t.Errorf("once it can: read %v, goal %q, sent %v, failed %v", read, got.Goal, got.Sent, found.failed)
	}
}
