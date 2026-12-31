package claude

import (
	"os"
	"strings"
	"testing"
	"time"
)

// A session started at the first time of its own transcript, whatever was done with it since.
func TestActivityStarted(t *testing.T) {
	at := time.Date(2026, 12, 24, 8, 24, 37, 0, time.UTC)
	later := at.Add(72 * time.Hour)
	const (
		mode     = `{"type":"mode","sessionId":"s1"}`
		snapshot = `{"type":"file-history-snapshot","snapshot":{"timestamp":"2026-12-01T10:00:00Z"}}`
		boundary = `{"type":"system","subtype":"compact_boundary","content":"Conversation compacted"}`
		summary  = `{"type":"user","isCompactSummary":true,"message":{"content":"They paint."}}`
		copied   = `{"type":"user","forkedFrom":{"sessionId":"s0"},"message":{"content":"Paint it."}}`
		typed    = `{"type":"user","message":{"content":"Paint it."}}`
	)
	stamp := func(at time.Time, line string) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+at.Format(time.RFC3339Nano)+`",`, 1)
	}
	text := func(lines ...string) string { return strings.Join(lines, "\n") + "\n" }
	for name, tt := range map[string]struct {
		text string
		want time.Time
	}{
		"a new one":                     {text(mode, snapshot, stamp(at, typed), stamp(later, hello)), at},
		"resumed":                       {text(mode, stamp(at, typed), stamp(at, hello), mode, stamp(later, typed), stamp(later, hello)), at},
		"compacted":                     {text(mode, stamp(at, typed), stamp(later, boundary), stamp(later, summary), stamp(later, hello)), at},
		"forked":                        {text(mode, stamp(at, copied), stamp(at, copied), stamp(later, typed), stamp(later, hello)), later},
		"forked, and nothing since":     {text(mode, stamp(at, copied), hello), time.Time{}},
		"begins with a compaction":      {text(mode, snapshot, stamp(later, boundary), stamp(at, typed), hello), time.Time{}},
		"begins with a summary":         {text(stamp(later, summary), stamp(later, typed), hello), time.Time{}},
		"begins with a damaged line":    {text(mode, `{"type":"user","timest`, stamp(later, typed), hello), time.Time{}},
		"begins with a time that is no": {text(`{"type":"user","timestamp":"soon"}`, stamp(later, typed), hello), time.Time{}},
		"has no time":                   {text(mode, typed, hello), time.Time{}},
	} {
		writeTranscript(t, tt.text)
		if got := new(Reader).Activity("s1"); !got.Started.Equal(tt.want) || got.Text == "" {
			t.Errorf("%s: started at %v with %q, want %v", name, got.Started, got.Text, tt.want)
		}
	}

	// The start is read once, as soon as its line is whole, and again only for another transcript.
	path := writeTranscript(t, text(mode)+stamp(at, typed))
	r := new(Reader)
	started := func(when, now string, want time.Time) {
		t.Helper()
		if now != "" {
			if err := os.WriteFile(path, []byte(now), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got := r.Activity("s1").Started; !got.Equal(want) {
			t.Errorf("%s: started at %v, want %v", when, got, want)
		}
	}
	started("with half a line", "", time.Time{})
	whole := text(mode, stamp(at, typed))
	since := strings.Repeat(text(hello), 1+keptEnd/len(hello)) // more than tells it from another one
	started("with that line whole", whole+since, at)
	started("grown, with another head", text(mode, stamp(later, typed))+since+text(hello), at)
	started("with a shorter one in its place", text(stamp(later, typed)), later)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	started("without a transcript", "", time.Time{})
}
