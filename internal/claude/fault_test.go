package claude

import (
	"errors"
	"os"
	"path/filepath"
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
