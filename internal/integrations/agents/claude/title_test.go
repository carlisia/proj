package claude

import (
	"os"
	"strings"
	"testing"
)

// The title of a session is the newest that its transcript has, on one safe line. One that the user
// gave goes before one that Claude Code made up.
func TestTitle(t *testing.T) {
	const said = `{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}` + "\n"
	made := func(title string) string {
		return `{"type":"ai-title","aiTitle":"` + title + `","sessionId":"s1"}` + "\n"
	}
	given := func(title string) string {
		return `{"type":"custom-title","customTitle":"` + title + `","sessionId":"s1"}` + "\n"
	}
	for name, tt := range map[string]struct{ transcript, want string }{
		"none":                         {said, ""},
		"before a message":             {made("Water the garden") + said, "Water the garden"},
		"without a message":            {made("Water the garden"), "Water the garden"},
		"the newest":                   {made("Water the garden") + said + made("Prune the roses"), "Prune the roses"},
		"one that the user gave":       {given("Roses") + said + made("Prune the roses"), "Roses"},
		"an empty one after another":   {made("Water the garden") + made(""), "Water the garden"},
		"a last line that is cut":      {made("Water the garden") + strings.TrimSuffix(made("Prune"), "\"}\n"), "Water the garden"},
		"what a terminal would act on": {made(`red \u001b[31mink\u001b[0m\n and \u202egnp.x\u0007`), "red ink and gnp.x"},
		"in the text of a message":     {`{"type":"assistant","message":{"content":[{"type":"text","text":"{\"type\":\"ai-title\",\"aiTitle\":\"No\"}"}]}}`, ""},
		"in a part of another line":    {`{"type":"user","part":{"type":"ai-title","aiTitle":"No"}}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, tt.transcript)
			if got := new(Reader).Activity("s1").Title; got != tt.want {
				t.Errorf("the title is %q, want %q", got, tt.want)
			}
		})
	}
}

// A title stays when the transcript grows past it, and goes with a transcript that another replaces.
func TestTitleStays(t *testing.T) {
	const title = `{"type":"ai-title","aiTitle":"Water the garden"}` + "\n"
	const said = `{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}` + "\n"
	long := `{"type":"user","text":"` + strings.Repeat("x", 1<<19) + `"}` + "\n"
	path := writeTranscript(t, title)
	var r Reader
	for _, tt := range []struct{ transcript, want string }{
		{title, "Water the garden"},
		{title + long + strings.Repeat(said, maxSteps), "Water the garden"},
		{said, ""},
	} {
		if err := os.WriteFile(path, []byte(tt.transcript), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := r.Activity("s1").Title; got != tt.want {
			t.Errorf("in %d bytes the title is %q, want %q", len(tt.transcript), got, tt.want)
		}
	}
}
