package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWhatToDoComesBeforeThePath has the errors of "proj open" that name a path say what to do
// first: the board shows the start of an error that is too long for it.
func TestWhatToDoComesBeforeThePath(t *testing.T) {
	before := func(t *testing.T, err error, advice, path string) {
		t.Helper()
		if err == nil {
			t.Fatalf("no error, want one with %q", advice)
		}
		said, onBoard := err.Error(), onBoard(err).Error()
		for _, text := range []string{said, onBoard} {
			if at := strings.Index(text, path); at < 0 || !strings.Contains(text[:at], advice) && !strings.Contains(text[:at], "the R key") {
				t.Errorf("%q: want %q, or the key of the board, before %s", text, advice, path)
			}
		}
	}
	t.Run("a checkpoint that is gone", func(t *testing.T) {
		w := newWorld(t)
		sub := filepath.Join(w.p.Dir, "2026-12-01")
		w.write(filepath.Join(sub, "README.md"), "# Checkpoint\n")
		if _, err := w.record(old, sub); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(sub); err != nil {
			t.Fatal(err)
		}
		before(t, w.open(w.load(w.p.Dir), true), `set another with the CLI command "proj record PATH"`, sub)
	})
	t.Run("a transcript that is gone", func(t *testing.T) {
		w := newWorld(t)
		const lost = "44444444-4444-4444-4444-444444444444"
		repo := filepath.Join(t.TempDir(), "repo") // no numbered project, so nothing starts fresh by itself
		w.write(filepath.Join(repo, "README.md"), "---\nclaude_session: "+lost+"\n---\n# X\n")
		before(t, w.open(w.load(repo), false), "starts a fresh one", lost)
	})
	t.Run("a directory that may not be read", func(t *testing.T) {
		w := newWorld(t)
		closed := filepath.Join(t.TempDir(), "closed")
		cwd := filepath.Join(closed, "work")
		w.write(filepath.Join(w.p.Dir, "README.md"), "---\nstatus: active\nclaude_session: "+old+"\nclaude_cwd: "+cwd+"\n---\n# X\n")
		w.write(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-w", old+".jsonl"), fmt.Sprintf("{\"cwd\":%q}\n", cwd))
		w.write(filepath.Join(cwd, "x"), "")
		if err := os.Chmod(closed, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })
		if _, err := os.Stat(cwd); err == nil {
			t.Skip("this user reads a folder that is closed")
		}
		before(t, w.open(w.load(w.p.Dir), false), "starts a fresh one", cwd)
	})
}
