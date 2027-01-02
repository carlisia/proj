package rex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
)

// The key of the board works where its lock has no file: in a cache folder that cannot be written
// to, and where that folder cannot be made. Float hides the board that shows, and so does Hide.
func TestFloatAndHideWithoutAFileForTheLock(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes to every folder")
	}
	for name, locked := range map[string]string{
		"the cache folder cannot be written to": "Library/Caches/proj",
		"the cache folder cannot be made":       "Library/Caches",
	} {
		t.Run(name, func(t *testing.T) {
			dir, home := t.TempDir(), t.TempDir()
			script := `#!/bin/sh
while read -r line; do
	case $line in
	*session.view*) echo '{"found":{"session_id":"s","active_window_id":"up","windows":[{"window_id":"up","layers":[{"layer_id":"f","kind":"floating","blocks":[{"block_id":"b","label":"Projects"}]}]}]}}' ;;
	*block.method*) echo '{"found":{"child":{"argv0":"/now/proj"}}}' ;;
	*minimized*) echo hidden >>"` + dir + `/calls"; echo '{"found":{}}' ;;
	*) echo '{"found":{}}' ;;
	esac
done
`
			if err := os.WriteFile(filepath.Join(dir, "rex"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			folder := filepath.Join(home, locked)
			if err := os.MkdirAll(folder, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(folder, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("HOME", home)
			t.Setenv("REX_BLOCK", "b")
			if err := Float("Projects", []string{"/now/proj", "board"}, nil, nil); err != nil {
				t.Errorf("Float: %v", err)
			}
			if err := Hide("Projects"); err != nil {
				t.Errorf("Hide: %v", err)
			}
			calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
			if got := strings.Count(string(calls), "hidden\n"); got != 2 {
				t.Errorf("the board was hidden %d times, want once by each", got)
			}
		})
	}
}

// A turn that is held is still waited for.
func TestFloatWaitsForATurnThatIsHeld(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	held, err := floatTurn("Projects")
	if err != nil || held == nil {
		t.Fatalf("the first turn: %v, %v", held, err)
	}
	next := make(chan *lock.Held)
	go func() {
		turn, _ := floatTurn("Projects")
		next <- turn
	}()
	select {
	case turn := <-next:
		t.Fatalf("a second turn came beside the first: %v", turn)
	case <-time.After(200 * time.Millisecond):
	}
	held.Close()
	if turn := <-next; turn == nil {
		t.Error("no turn once the first had ended")
	} else {
		turn.Close()
	}
}
