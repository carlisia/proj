package claude

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The whole message is there as Claude wrote it, also the lines that Activity.Said has no room for,
// and it is the one that Activity has: not a subagent's, an empty one, or what came after it.
func TestMessage(t *testing.T) {
	entry := func(text, more string) string {
		quoted, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return `{"type":"assistant"` + more + `,"message":{"content":[{"type":"text","text":` + string(quoted) + `}]}}`
	}
	whole := "# **All** of it\n\n```sh\n\techo  a\n\n\n\u001b[1mb\n```\n" + strings.Repeat("[line](x)\n", maxSaid+500)
	for name, after := range map[string][]string{
		"last":                          nil,
		"before a step":                 {bash},
		"before what is no message":     {entry(" \n", ""), entry("A subagent's.", `,"isSidechain":true`), `{"type":"user"}`, `{"type":"assist`},
		"further back than one reading": {`{"type":"user","text":"` + strings.Repeat("x", 1<<20) + `"}`},
	} {
		writeTranscript(t, strings.Join(append([]string{entry("An older one.", ""), entry(whole, "")}, after...), "\n"))
		if got, err := Message("s1"); got != whole || err != nil {
			t.Errorf("%s: %d bytes from %.20q, and %v", name, len(got), got, err)
		}
		if got := new(Reader).Activity("s1"); got.Text != "All of it" {
			t.Errorf("%s: the activity has %q", name, got.Text)
		}
	}
	writeTranscript(t, bash)
	if got, err := Message("s1"); got != "" || err == nil {
		t.Errorf("without a message: %q, %v", got, err)
	}
	if _, err := Message("missing"); err == nil {
		t.Error("without a transcript there is no error")
	}
}

// Code is as Claude wrote it, but for what a terminal would act on. A line that lacks its middle says so.
func TestActivitySaidKeepsCode(t *testing.T) {
	said, _ := said("Do:\n```sh\n\n\tfor  f in *; do  \n\n\n  \u001b[31mecho\u001b[0m \u202e$f\u0007\r\n```\n" + strings.Repeat("\u00e9", maxLine) + "\n" + strings.Repeat("a", maxLine))
	want := []string{"Do:", "```sh", "", "\tfor  f in *; do  ", "", "", "  echo $f", "```"}
	if !slices.Equal(said[:len(want)], want) {
		t.Errorf("said %q, want %q", said[:len(want)], want)
	}
	if rest := said[len(want):]; !IsCut(rest[0]) || IsCut(rest[1]) || IsCut(want[3]) {
		t.Errorf("of the long lines %v and %v are cut", IsCut(rest[0]), IsCut(rest[1]))
	}
}

// A line is cut as it is shown, so one that lacks its middle always says so.
func TestActivitySaidCutsWhatItShows(t *testing.T) {
	wide := strings.Repeat("word"+strings.Repeat(" ", 20), 300)
	lines, _ := said("| " + wide + "|\n" + strings.Repeat(wide, 5))
	if IsCut(lines[0]) || strings.Count(lines[0], "word") != 300 {
		t.Errorf("a line that is short without its spaces has %d of 300 words", strings.Count(lines[0], "word"))
	}
	if !IsCut(lines[1]) || !strings.Contains(lines[1], " ... ") {
		t.Errorf("a long line of %d bytes is not cut", len(lines[1]))
	}
}
