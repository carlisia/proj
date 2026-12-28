package claude

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSplitNext(t *testing.T) {
	for next, want := range map[string][2]string{
		"":              {"", ""},
		"Merge the PR.": {"Merge the PR.", ""},
		"Merge the PR. Awaiting your answers, asked in chat: the claim, and the date.": {"Merge the PR.", "Your answers, asked in chat: the claim, and the date."},
		"Quit the editor, then source /tmp/plan/run.txt. Waiting on the build.":        {"Quit the editor, then source /tmp/plan/run.txt.", "The build."},
		"Merge it. Still waiting for your review of the PR. It is #12.":                {"Merge it.", "Your review of the PR. It is #12."},
		"Waiting on you to pick a colour.":                                             {"", "You to pick a colour."},
		"Check the logs, e.g. the last run. Now awaiting the deploy.":                  {"Check the logs, e.g. the last run.", "The deploy."},
		// A sentence that tells of waiting in other words, or not at its start, is a step.
		"Tell the reviewers that it is waiting for them.": {"Tell the reviewers that it is waiting for them.", ""},
		"Merge it, after waiting on the build.":           {"Merge it, after waiting on the build.", ""},
		"Ask the waiting list. A waiter is fine.":         {"Ask the waiting list. A waiter is fine.", ""},
	} {
		if step, wait := SplitNext(next); step != want[0] || wait != want[1] {
			t.Errorf("%q: got %q and %q, want %q and %q", next, step, wait, want[0], want[1])
		}
	}
}

func TestSplitRecap(t *testing.T) {
	for recap, want := range map[string][2]string{
		"Adding search. Next: merge the PR.":                              {"Adding search.", "Merge the PR."},
		"Adding search. Next: merge the PR. (turn off recaps in /config)": {"Adding search.", "Merge the PR."},
		"Adding search. Next: merge the PR. (disable recaps in /config)":  {"Adding search.", "Merge the PR."},
		"Adding search. Next: run both commands (board, then notes).":     {"Adding search.", "Run both commands (board, then notes)."},
		"The boat is painted; next, buy a sail.":                          {"The boat is painted", "Buy a sail."},
		"The boat is painted. Next, buy a sail.":                          {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Next I check the mast.":                     {"The boat is painted.", "I check the mast."},
		"The boat is painted. Next is the sail.":                          {"The boat is painted.", "The sail."},
		"The boat is painted. Next step is to buy a sail.":                {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Next step: buy a sail.":                     {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Your next step is to buy a sail.":           {"The boat is painted.", "Buy a sail."},
		"The boat is painted. The next step is yours: buy a sail.":        {"The boat is painted.", "Buy a sail."},
		"The boat is painted, and the next step is a sail.":               {"The boat is painted, and", "A sail."},
		"The **boat** is `painted`. Next: buy a sail.":                    {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Nothing is left.":                           {"The boat is painted. Nothing is left.", ""},
		"The annexe is painted. Nextcloud is up.":                         {"The annexe is painted. Nextcloud is up.", ""},
		"": {"", ""},
	} {
		if about, next := splitRecap(recap); about != want[0] || next != want[1] {
			t.Errorf("%q: got %q and %q, want %q and %q", recap, about, next, want[0], want[1])
		}
	}
}

func TestActivityRecap(t *testing.T) {
	recap := func(text string, more ...string) string {
		entry := map[string]any{"type": "system", "subtype": "away_summary", "content": text}
		for _, key := range more {
			entry[key] = true
		}
		line, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	said := recap("Painting the boat, e.g. the hull. The mast is next week. Next: buy a sail. (turn off recaps in /config)")
	older := recap("Building the shed. Next: order the wood.")
	// A tool's result that quotes a recap is no recap.
	quoted := `{"type":"user","message":{"content":[{"type":"tool_result","content":"{\"type\":\"system\",\"subtype\":\"away_summary\",\"content\":\"Quoted. Next: nothing.\"}"}]}}`
	many := strings.Split(strings.Repeat(bash+"\n", maxSteps+2), "\n")
	const boat, sail = "Painting the boat, e.g. the hull.", "Buy a sail."
	for name, tt := range map[string]struct {
		lines              []string
		about, next, stale string
	}{
		"after the last message":    {[]string{hello, said}, boat, sail, ""},
		"the newest of two":         {[]string{older, hello, said}, boat, sail, ""},
		"before the last message":   {[]string{said, hello}, boat, "", sail},
		"before the last step":      {[]string{hello, said, bash}, boat, "", sail},
		"long before the steps":     {append([]string{said, hello}, many...), boat, "", sail},
		"without a next step":       {[]string{hello, recap("Painting the boat.")}, "Painting the boat.", "", ""},
		"without one, and a step":   {[]string{recap("Painting the boat."), hello}, "Painting the boat.", "", ""},
		"only a next step":          {[]string{older, hello, recap("Next: buy a sail.")}, "", sail, ""},
		"only a next step, and one": {[]string{older, recap("Next: buy a sail."), hello}, "", "", sail},
		"of a subagent":             {[]string{hello, recap("Sanding. Next: stop.", "isSidechain")}, "", "", ""},
		"quoted by a tool":          {[]string{hello, quoted}, "", "", ""},
		"quoted after a real one":   {[]string{said, quoted}, boat, sail, ""},
		"quoted, long before":       {append([]string{said, quoted, hello}, many...), boat, "", sail},
		"none":                      {[]string{hello, bash, result}, "", "", ""},
		"a recap and nothing else":  {[]string{said}, boat, sail, ""},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			got := new(Reader).Activity("s1")
			if got.About != tt.about || got.Next != tt.next || got.StaleNext != tt.stale {
				t.Errorf("about %q, next %q, stale %q; want %q, %q and %q", got.About, got.Next, got.StaleNext, tt.about, tt.next, tt.stale)
			}
		})
	}
	// A recap is not a message: it asks nothing and offers no commit.
	writeTranscript(t, strings.Join([]string{hello, recap("Painting. Next: tell me which colour you want?")}, "\n"))
	if got := new(Reader).Activity("s1"); got.Asks || got.Text != "Done. See the log" || len(got.Steps) != 1 {
		t.Errorf("a recap changed the message: %+v", got)
	}
}

// A recap is read however far back it is. What a session writes after one can be of any
// size: a picture that the user pasted is one line of hundreds of kilobytes.
func TestActivityRecapFarBack(t *testing.T) {
	recap := func(text string) string {
		line, err := json.Marshal(map[string]any{"type": "system", "subtype": "away_summary", "content": text})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	said, older := recap("Painting the boat. Next: buy a sail."), recap("Building the shed. Next: order the wood.")
	picture := `{"type":"user","message":{"content":[{"type":"image","source":{"data":"` + strings.Repeat("iVBOR", 60_000) + `"}}]}}`
	steps := strings.TrimSuffix(strings.Repeat(bash+"\n", maxSteps+2), "\n")
	for name, tt := range map[string]struct {
		lines        []string
		about, stale string
	}{
		"behind a picture":             {[]string{said, picture, hello, steps}, "Painting the boat.", "Buy a sail."},
		"behind two pictures":          {[]string{said, picture, picture, hello, steps}, "Painting the boat.", "Buy a sail."},
		"the newest of two far back":   {[]string{older, picture, said, picture, hello, steps}, "Painting the boat.", "Buy a sail."},
		"an older one behind a recent": {[]string{older, picture, hello, said, steps}, "Painting the boat.", "Buy a sail."},
		"none behind a picture":        {[]string{hello, picture, hello, steps}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			// The step that a recap so far back names may be taken by now.
			if got := new(Reader).Activity("s1"); got.About != tt.about || got.Next != "" || got.StaleNext != tt.stale || len(got.Steps) != maxSteps {
				t.Errorf("about %q, next %q, stale %q, %d steps; want %q, no next step, %q and %d steps",
					got.About, got.Next, got.StaleNext, len(got.Steps), tt.about, tt.stale, maxSteps)
			}
		})
	}

	// A reader keeps the newest recap of a transcript, and looks for a newer one only in
	// what the transcript has grown by, however much that is.
	more := func(path string, lines ...string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(strings.Join(lines, "\n")); err != nil {
			t.Fatal(err)
		}
	}
	about := func(r *Reader, want string) {
		t.Helper()
		if got := r.Activity("s1"); got.About != want || len(got.Steps) != maxSteps {
			t.Errorf("about %q with %d steps, want %q with %d", got.About, len(got.Steps), want, maxSteps)
		}
	}
	path := writeTranscript(t, strings.Join([]string{older, picture, hello, steps}, "\n"))
	reader := new(Reader)
	about(reader, "Building the shed.")
	more(path, "", picture, hello, steps)
	about(reader, "Building the shed.")
	more(path, "", said, picture, hello, steps)
	about(reader, "Painting the boat.")
	more(path, "", picture, recap("Rigging the mast."), bash, hello, steps)
	about(reader, "Rigging the mast.")

	// A step that was next when the reader first read it may be done once more is written.
	path = writeTranscript(t, strings.Join([]string{hello, said}, "\n"))
	reader = new(Reader)
	if got := reader.Activity("s1"); got.Next != "Buy a sail." || got.StaleNext != "" {
		t.Errorf("after its recap the session has next %q and stale %q", got.Next, got.StaleNext)
	}
	for _, grown := range [][]string{{"", bash}, {"", picture, hello, steps}} {
		more(path, grown...)
		if got := reader.Activity("s1"); got.About != "Painting the boat." || got.Next != "" || got.StaleNext != "Buy a sail." {
			t.Errorf("after more steps the session is about %q, with next %q and stale %q", got.About, got.Next, got.StaleNext)
		}
	}

	// What it has searched it does not read again: a recap that goes from there stays known
	// to it, and a reader that starts on the transcript finds none.
	path = writeTranscript(t, strings.Join([]string{said, picture, hello, steps}, "\n"))
	reader = new(Reader)
	about(reader, "Painting the boat.")
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	blank := bytes.Replace(whole, []byte(said), bytes.Repeat([]byte(" "), len(said)), 1)
	if err := os.WriteFile(path, blank, 0o644); err != nil {
		t.Fatal(err)
	}
	more(path, "", bash)
	about(reader, "Painting the boat.")
	about(new(Reader), "")

	// A line that is half written when the transcript is read is searched when it is whole.
	half := strings.Index(said, string(recapMark)) + len(recapMark)
	path = writeTranscript(t, strings.Join([]string{hello, steps, said[:half]}, "\n"))
	reader = new(Reader)
	about(reader, "")
	more(path, said[half:], picture, hello, steps)
	about(reader, "Painting the boat.")

	// A transcript that got shorter is another one, and has the recaps that it holds.
	if err := os.WriteFile(path, []byte(strings.Join([]string{picture, hello, steps}, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	about(reader, "")
}

// The search for a recap reads a transcript in blocks, back from where its end was read. A
// recap is found where the edge of a block cuts its mark, and in a line of any length.
func TestRecapBefore(t *testing.T) {
	entry := func(text, pad string) string {
		line, err := json.Marshal(map[string]any{"type": "system", "subtype": "away_summary", "content": text, "pad": pad})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	short := entry("Painting the boat. Next: buy a sail.", "")
	mark := strings.Index(short, string(recapMark))
	if mark < 0 {
		t.Fatalf("no mark in %q", short)
	}
	// cut is how much goes after the recap's line for the edge of the first block that is
	// read to be so many bytes into the recap's mark.
	cut := func(into int) int { return recapBlock - len(short) - 1 + mark + into }
	// A line that quotes the mark and is no recap, longer than what lineAt reads at a time.
	quoting := `{"type":"user","quoted":{"type":"system","subtype":"away_summary","isSidechain":true,"content":"Sanding."},"pad":"` + strings.Repeat("x", 3*lineBlock) + `"}`
	for name, tt := range map[string]struct {
		lines []string
		after int // bytes after the last line, to where the search starts
		want  recap
	}{
		"right before the end":         {[]string{bash, short}, 0, recap{"Painting the boat.", "Buy a sail."}},
		"its mark starts a block":      {[]string{bash, short}, cut(0), recap{"Painting the boat.", "Buy a sail."}},
		"its mark cut after a byte":    {[]string{bash, short}, cut(1), recap{"Painting the boat.", "Buy a sail."}},
		"its mark cut in the middle":   {[]string{bash, short}, cut(len(recapMark) / 2), recap{"Painting the boat.", "Buy a sail."}},
		"its mark cut before a byte":   {[]string{bash, short}, cut(len(recapMark) - 1), recap{"Painting the boat.", "Buy a sail."}},
		"its mark ends a block":        {[]string{bash, short}, cut(len(recapMark)), recap{"Painting the boat.", "Buy a sail."}},
		"some blocks back":             {[]string{short}, 3*recapBlock + 17, recap{"Painting the boat.", "Buy a sail."}},
		"a line longer than a block":   {[]string{bash, entry("Rigging the mast.", strings.Repeat("x", 2*recapBlock))}, 5, recap{"Rigging the mast.", ""}},
		"behind a line that quotes it": {[]string{short, bash, quoting}, 9, recap{"Painting the boat.", "Buy a sail."}},
		"only a line that quotes it":   {[]string{bash, quoting}, 9, recap{}},
		"none":                         {[]string{bash, hello}, 2 * recapBlock, recap{}},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Join(tt.lines, "\n") + "\n" + strings.Repeat("y", tt.after)
			if got := recapBefore(strings.NewReader(text), 0, int64(len(text))); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}

	// It reads no further back than it is told to, and nothing where there is nothing to read.
	text := short + "\n" + bash + "\n"
	for _, from := range []int{len(short) + 1, len(text)} {
		if got := recapBefore(strings.NewReader(text), int64(from), int64(len(text))); got != (recap{}) {
			t.Errorf("from byte %d it found %+v", from, got)
		}
	}
	if got := recapBefore(strings.NewReader(text), 0, int64(len(short)+1)); got != (recap{"Painting the boat.", "Buy a sail."}) {
		t.Errorf("to the end of the recap's line it found %+v", got)
	}
}
