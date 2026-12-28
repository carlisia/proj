package claude

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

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
	typed := localCommand(t, "recap", printed("Painting the boat. Next: buy a sail."))
	model := localCommand(t, "model", printed("Set the model. Next: nothing."))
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
		"typed, behind a picture":      {[]string{typed, picture, hello, steps}, "Painting the boat.", "Buy a sail."},
		"typed, the newest of two":     {[]string{older, picture, typed, picture, hello, steps}, "Painting the boat.", "Buy a sail."},
		"typed, the older of two":      {[]string{localCommand(t, "recap", printed("Building the shed.")), picture, said, picture, hello, steps}, "Painting the boat.", "Buy a sail."},
		"behind another command":       {[]string{typed, model, picture, model, picture, hello, steps}, "Painting the boat.", "Buy a sail."},
		"only another command":         {[]string{model, picture, hello, steps}, "", ""},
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
	// The recap that the user asks for with /recap, whose mark is a byte longer, and what
	// another command printed, which has that mark too.
	typed := localCommand(t, "recap", printed("Painting the boat. Next: buy a sail."))
	typedMarkAt := strings.Index(typed, string(typedMark))
	if typedMarkAt < 0 {
		t.Fatalf("no mark in %q", typed)
	}
	typedCut := func(into int) int { return recapBlock - len(typed) - 1 + typedMarkAt + into }
	model := localCommand(t, "model", printed("Set the model. Next: nothing."))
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

		"typed, some blocks back":          {[]string{typed}, 3*recapBlock + 17, recap{"Painting the boat.", "Buy a sail."}},
		"typed, its mark starts a block":   {[]string{bash, typed}, typedCut(0), recap{"Painting the boat.", "Buy a sail."}},
		"typed, its mark cut after a byte": {[]string{bash, typed}, typedCut(1), recap{"Painting the boat.", "Buy a sail."}},
		"typed, its mark cut in two":       {[]string{bash, typed}, typedCut(len(typedMark) / 2), recap{"Painting the boat.", "Buy a sail."}},
		"typed, cut before its last byte":  {[]string{bash, typed}, typedCut(len(typedMark) - 1), recap{"Painting the boat.", "Buy a sail."}},
		"typed, its mark ends a block":     {[]string{bash, typed}, typedCut(len(typedMark)), recap{"Painting the boat.", "Buy a sail."}},
		"typed, the newer of two":          {[]string{entry("Rigging the mast.", ""), bash, typed}, 9, recap{"Painting the boat.", "Buy a sail."}},
		"typed, the older of two":          {[]string{typed, bash, entry("Rigging the mast.", "")}, 9, recap{"Rigging the mast.", ""}},
		"behind what others printed":       {[]string{short, model, bash, model}, 9, recap{"Painting the boat.", "Buy a sail."}},
		"only what another printed":        {[]string{bash, model}, 9, recap{}},
		"behind lines of the system":       {[]string{short, turn, bash, turn}, 9, recap{"Painting the boat.", "Buy a sail."}},
		"typed, behind such lines":         {[]string{typed, turn, bash, turn}, 9, recap{"Painting the boat.", "Buy a sail."}},
		"only lines of the system":         {[]string{turn, bash, turn}, 9, recap{}},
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
