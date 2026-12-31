package claude

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// Holds: damaged lines around a good message are skipped.
func TestActivitySkipsDamagedLines(t *testing.T) {
	good := `{"type":"assistant","timestamp":"2026-12-24T10:00:00Z","message":{"model":"claude-opus-5-6","content":[{"type":"text","text":"Fine."}]}}`
	writeTranscript(t, "{\"type\":\"assistant\"\x00\x00\n"+good+"\n{\"type\":\"assistant\",\"timestamp\":5}\n{\"type\":\"assistant\",\"mess")
	if got := new(Reader).Activity("s1"); got.Text != "Fine." {
		t.Errorf("Activity = %+v", got)
	}
}

func TestSessionDirSkipsDamagedLines(t *testing.T) {
	writeTranscript(t, "{\"type\":\"mode\"}\n{\"cwd\":\"/els{\"a\":\n{\"cwd\":\"/work\"}\n")
	if got, err := SessionDir("s1"); err != nil || got != "/work" {
		t.Errorf("SessionDir = %q, %v", got, err)
	}
}

// "Gone" makes the user start fresh, so it must not stand for "cannot look".
func TestUnreadableTranscriptsAreNotGone(t *testing.T) {
	folder := filepath.Dir(writeTranscript(t, "{}\n"))
	for _, dir := range []string{folder, filepath.Dir(folder)} {
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		_, err := SessionDir("s1")
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err == nil || errors.Is(err, ErrNoTranscript) {
			t.Errorf("%s unreadable: err = %v", dir, err)
		}
	}
}

// A session waits for the user as long as nothing says otherwise: a transcript that moved, or
// that cannot be read at one look, says nothing.
func TestActivityOutlastsALook(t *testing.T) {
	const title = `{"type":"custom-title","customTitle":"Boat"}` + "\n"
	path := writeTranscript(t, title+asking+"\n")
	reader := new(Reader)
	want := reader.Activity("s1")
	if want.Text != "Want the rest too?" || !want.Asks || want.Title != "Boat" {
		t.Fatalf("at first: %+v", want)
	}
	look := func(when string) {
		t.Helper()
		if got := reader.Activity("s1"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", when, got, want)
		}
	}
	mode := func(path string, mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}

	// Claude Code files the transcript under the directory that the session goes on in.
	moved := filepath.Join(filepath.Dir(filepath.Dir(path)), "-else", filepath.Base(path))
	if err := os.Mkdir(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	look("moved")

	// The file grows, so that it has to be read again.
	f, err := os.OpenFile(moved, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(turn + "\n"); err != nil {
		t.Fatal(err)
	}
	mode(moved, 0)
	look("unreadable")
	mode(moved, 0o644)
	mode(filepath.Dir(moved), 0)
	look("in a folder that is unreadable")
	mode(filepath.Dir(moved), 0o755)
	look("readable again")

	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	if got := reader.Activity("s1"); !reflect.DeepEqual(got, Activity{}) {
		t.Errorf("gone: %+v", got)
	}
}

// The input of a tool is the tool's own, and what it calls "command" can be a list. The step
// counts all the same: the message before it is not the last thing that Claude did.
func TestActivityToolWithInputOfItsOwn(t *testing.T) {
	for _, input := range []string{`{"command":["ls","-l"]}`, `{"description":{"a":1}}`, `["ls"]`, `"ls"`} {
		step := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__x__run","input":` + input + `}]}}`
		writeTranscript(t, asking+"\n"+step+"\n")
		if got := new(Reader).Activity("s1"); got.Asks || got.Text != "Want the rest too?" || len(got.Steps) != 2 {
			t.Errorf("%s: asks %v with %q after %d steps", input, got.Asks, got.Text, len(got.Steps))
		}
	}
}

// A message can be a fenced block and nothing else. It is the latest message all the same.
func TestActivityOnlyABlock(t *testing.T) {
	block := `{"type":"assistant","message":{"content":[{"type":"text","text":"` + "```sh\\n\\nls *_a*  # all\\npwd\\n```" + `"}]}}`
	writeTranscript(t, asking+"\n"+block+"\n")
	got := new(Reader).Activity("s1")
	if got.Asks || got.Text != "ls *_a* # all" || len(got.Steps) != 2 || len(got.Said) != 5 {
		t.Errorf("asks %v with %q after %d steps, and said %q", got.Asks, got.Text, len(got.Steps), got.Said)
	}
}

// One long line must not hold up the look, which reads all sessions: the work that it takes
// grows with the line, and not with its square. The bytes that are copied tell, also on a busy
// computer: they are 4 times as many for a line that is 4 times as long, where the square is 16.
func TestTheWorkGrowsWithTheLine(t *testing.T) {
	copied := func(sentences int) uint64 {
		line := strings.Repeat("Is it so. ", sentences)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if text, asks := gist(line + "Which one do you want?"); !asks || len(text) < len(line) {
			t.Errorf("asks %v with %d bytes", asks, len(text))
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	copied(100) // what is made once is not counted
	if short, long := copied(5_000), copied(20_000); long > 8*short {
		t.Errorf("a line 4 times as long takes %.1f times the bytes", float64(long)/float64(short))
	}
}
