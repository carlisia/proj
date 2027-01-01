package claude

import (
	"strings"
	"testing"
	"time"
)

func TestModelName(t *testing.T) {
	for id, want := range map[string]string{
		"claude-opus-5-6": "Opus 5.6", "claude-haiku-4-5-20251001": "Haiku 4.5",
		"claude-sonnet-4-20250514": "Sonnet 4", "<synthetic>": "",
		"gateway/example-large-2":      "gateway/example-large-2",
		"anthropic.claude-opus-5-6":    "anthropic.claude-opus-5-6",
		"claude-5-6-opus":              "claude-5-6-opus",
		"acme\u0007-large\u001b[31m-2": "acme-large-2",
		"acme\n large\t2":              "acme large 2",
	} {
		if got := modelName(id); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

// A message that Claude Code makes up itself has no model of its own: the session keeps the
// model of the last real message.
func TestModelOfTheLastRealMessage(t *testing.T) {
	at := func(ago time.Duration, line string) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+time.Now().Add(-ago).UTC().Format(time.RFC3339Nano)+`",`, 1)
	}
	real := `{"type":"assistant","message":{"model":"gateway/example-large-2","content":[{"type":"text","text":"Done."}]}}`
	made := `{"type":"assistant","message":{"model":"<synthetic>","content":[{"type":"text","text":"Made up."}]}}`
	writeTranscript(t, strings.Join([]string{at(2*time.Minute, real), at(time.Minute, made)}, "\n"))
	if got := new(Reader).Activity("s1").Model; got != "gateway/example-large-2" {
		t.Errorf("the model is %q, want the last real one", got)
	}
}
