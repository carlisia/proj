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

// largest is a transcript that knows the largest part that was read of it at once.
type largest struct {
	*strings.Reader
	read *int
}

func (f largest) ReadAt(to []byte, at int64) (int, error) {
	*f.read = max(*f.read, len(to))
	return f.Reader.ReadAt(to, at)
}

// A message that is further back than the end that is read whole is found all the same, with the
// steps since, and the transcript is never in memory whole for it.
func TestAMessageFarBackIsReadALineAtATime(t *testing.T) {
	result := `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + strings.Repeat("a line of a file ", 500) + `"}]}}`
	read := strings.Replace(bash, "Run tests", "Read the plan", 1)
	for name, tt := range map[string]struct {
		near  int // the steps in the end that is read whole
		steps int
		first Step
	}{
		"few steps since":  {2, 5, Step{Said: true, Text: "Done. See the log"}},
		"many steps since": {maxSteps - 2, maxSteps, Step{Command: true, Note: "Read the plan", Text: "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Join([]string{bash, hello, read, bash, strings.Repeat(result+"\n", 2200) + strings.Repeat(bash+"\n", tt.near)}, "\n")
			biggest := 0
			got, found, ok := readActivity(largest{strings.NewReader(text), &biggest}, int64(len(text)), searched{})
			if !ok || got.Text != "Done. See the log" || len(got.Said) == 0 || got.Asks || len(got.Steps) != tt.steps || got.Steps[0] != tt.first {
				t.Errorf("read %v, text %q, %d lines, asks %v, steps %v; want the message and %d steps from %v on", ok, got.Text, len(got.Said), got.Asks, got.Steps, tt.steps, tt.first)
			}
			if biggest > 2*maxTail {
				t.Errorf("%d bytes of %d were read at once, want no more than %d", biggest, len(text), 2*maxTail)
			}
			// The next look has the message already.
			biggest = 0
			again, _, ok := readActivity(largest{strings.NewReader(text), &biggest}, int64(len(text)), found)
			if !ok || again.Text != got.Text || biggest > 2*maxTail {
				t.Errorf("the next look: read %v, text %q, %d bytes at once", ok, again.Text, biggest)
			}
		})
	}
}
