package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// A reader is asked about several sessions at once, and about one of them by two commands of the
// board: each gets what its own transcript says.
func TestActivitySideBySide(t *testing.T) {
	dir := filepath.Dir(writeTranscript(t, hello))
	const sessions = 20
	said := func(n int) string {
		return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"text","text":"This is %d."}]}}`+"\n", n)
	}
	path := func(n int) string { return filepath.Join(dir, fmt.Sprintf("n%d.jsonl", n)) }
	for n := range sessions {
		if err := os.WriteFile(path(n), []byte(said(n)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var r Reader
	for look := range 3 {
		var all sync.WaitGroup
		for n := range 2 * sessions {
			all.Go(func() {
				want := fmt.Sprintf("This is %d.", n%sessions+look)
				if got := r.Activity(fmt.Sprintf("n%d", n%sessions)); got.Text != want {
					t.Errorf("look %d, session %d: %q, want %q", look, n%sessions, got.Text, want)
				}
			})
		}
		all.Wait()
		for n := range sessions {
			f, err := os.OpenFile(path(n), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = f.WriteString(said(n + look + 1))
			f.Close()
		}
	}
}
