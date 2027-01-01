package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A README.md that is a link to a file that is no note is not written through by the commands
// that record a session, and no session starts for it.
func TestCommandsWriteThroughALinkOnlyToANote(t *testing.T) {
	const text = "{\"permissions\": {\"deny\": [\"Bash\"]}}\n"
	for name, run := range map[string]func(w *world) error{
		"record":       func(w *world) error { _, err := w.record(other, w.p.Dir); return err },
		"open":         func(w *world) error { return w.open(w.load(w.p.Dir), false) },
		"open --fresh": func(w *world) error { return w.open(w.load(w.p.Dir), true) },
	} {
		w := newWorld(t)
		w.session(other)
		target := filepath.Join(t.TempDir(), "settings.json")
		w.write(target, text)
		readme := filepath.Join(w.p.Dir, "README.md")
		if err := os.Remove(readme); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, readme); err != nil {
			t.Fatal(err)
		}
		err := run(w)
		if err == nil || !strings.Contains(err.Error(), readme+" is a link to ") || !strings.Contains(err.Error(), "settings.json, and a link is written through only to a file whose name ends in .md") {
			t.Errorf("%s: %v", name, err)
		}
		if now := w.read2(target); now != text || len(w.tabs()) != 0 {
			t.Errorf("%s: the file has %q, and the tabs are %q", name, now, w.tabs())
		}
	}
}
