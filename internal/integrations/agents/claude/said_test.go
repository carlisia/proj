package claude

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The whole of the latest message is there line by line, with the Markdown that shows what
// a line is or how it dresses its words, and without its links.
func TestActivitySaid(t *testing.T) {
	entry := func(text string) string {
		quoted, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return `{"type":"assistant","message":{"content":[{"type":"text","text":` + string(quoted) + `}]}}`
	}
	fence := "```"
	message := "\n\n## **Done.** See [the log](x)\n\n\n- one\n  - `two`\n\n" + fence + "go\n\tx := `y` // **z**\n" + fence + "\n" +
		"| a | b |\r\n\u001b[31mred\u001b[0m\n \n\nWant the *rest*?\n\n"
	want := []string{
		"## **Done.** See [the log](x)", "", "- one", "  - `two`", "", fence + "go", "\tx := `y` // **z**", fence,
		"| a | b |", "red", "", "Want the *rest*?",
	}
	writeTranscript(t, strings.Join([]string{entry("An older one."), entry(message), bash}, "\n"))
	if got := new(Reader).Activity("s1"); !slices.Equal(got.Said, want) || got.Text != "Want the rest?" {
		t.Errorf("said %q, with the line %q; want %q", got.Said, got.Text, want)
	}

	// Of a long message the end is there, with how many lines come before it.
	var long strings.Builder
	for i := range maxSaid + 50 {
		fmt.Fprintf(&long, "line %d\n", i+1)
	}
	writeTranscript(t, entry(long.String()))
	if got := new(Reader).Activity("s1"); len(got.Said) != maxSaid || got.Said[0] != "line 51" || got.Said[maxSaid-1] != fmt.Sprintf("line %d", maxSaid+50) || got.Earlier != 50 {
		t.Errorf("a long message has %d lines after %d, from %q", len(got.Said), got.Earlier, got.Said[0])
	}
	// A fenced block that the cut falls in is opened again, and an empty line is not first.
	cut := strings.Repeat("early\n", 9) + fence + "sh\n" + strings.Repeat("code\n", 20) + fence + "\n" + strings.Repeat("late\n", maxSaid-11)
	writeTranscript(t, entry(cut))
	if got := new(Reader).Activity("s1"); len(got.Said) != maxSaid+1 || !slices.Equal(got.Said[:3], []string{fence, "code", "code"}) || got.Said[11] != fence || got.Earlier != 20 {
		t.Errorf("a block that the cut falls in starts %q after %d lines, with %d lines", got.Said[:3], got.Earlier, len(got.Said))
	}
	writeTranscript(t, entry("early\n\n"+strings.Repeat("late\n", maxSaid)))
	if got := new(Reader).Activity("s1"); len(got.Said) != maxSaid || got.Said[0] != "late" || got.Earlier != 2 {
		t.Errorf("after an empty line the end starts with %q after %d lines, with %d lines", got.Said[0], got.Earlier, len(got.Said))
	}
	// A line of any length is no way round that: it has its start and its end, in whole characters.
	huge := "- start " + strings.Repeat("\u00e9", 1<<20) + " and the end."
	writeTranscript(t, entry("early\n"+huge+"\n"+fence+"json\n"+huge+"\n"+fence+"\nWell?"))
	if got := new(Reader).Activity("s1"); len(got.Said) != 6 || got.Earlier != 0 {
		t.Errorf("a message with huge lines has %d lines after %d", len(got.Said), got.Earlier)
	} else {
		for _, i := range []int{1, 3} {
			line := got.Said[i]
			if n := len(line); !IsCut(line) || n > maxLine+9 || !utf8.ValidString(line) || !strings.HasPrefix(line, "- start \u00e9") || !strings.Contains(line, "\u00e9 ... \u00e9") || !strings.HasSuffix(line, "\u00e9 and the end.") {
				t.Errorf("a huge line has %d bytes, from %.20q", n, line)
			}
		}
	}
	short := new(Reader)
	writeTranscript(t, entry("one\ntwo"))
	if got := short.Activity("s1"); len(got.Said) != 2 || got.Earlier != 0 || !got.SaidAt.IsZero() {
		t.Errorf("a short message has %d lines after %d, said at %v", len(got.Said), got.Earlier, got.SaidAt)
	}
	// The message has the time of its entry, and not that of what Claude did after it.
	at := time.Date(2026, 12, 27, 9, 30, 0, 0, time.UTC)
	stamp := func(line string, at time.Time) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+at.Format(time.RFC3339Nano)+`",`, 1)
	}
	writeTranscript(t, strings.Join([]string{stamp(entry("An older one."), at.Add(-time.Hour)), stamp(entry("The last one."), at), stamp(bash, at.Add(time.Minute))}, "\n"))
	if got := new(Reader).Activity("s1"); got.Text != "The last one." || !got.SaidAt.Equal(at) {
		t.Errorf("%q was said at %v, want %v", got.Text, got.SaidAt, at)
	}
	writeTranscript(t, bash)
	if got := new(Reader).Activity("s1").Said; got != nil {
		t.Errorf("without a message: %q", got)
	}
}
