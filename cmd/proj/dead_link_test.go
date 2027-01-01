package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A path that is a link to nothing is said to be one, as a project is that is named by its number.
func TestAPathThatIsALinkToNothing(t *testing.T) {
	w := newWorld(t)
	here := t.TempDir()
	t.Chdir(here)
	gone := filepath.Join(here, "unplugged", "notes")
	if err := os.Symlink(gone, "notes"); err != nil {
		t.Fatal(err)
	}
	want := "notes is a link to " + gone + ", which is not there"
	for _, path := range []string{"./notes", filepath.Join(here, "notes")} {
		if _, err := choose(strings.NewReader(""), io.Discard, []string{path}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("choose %s: %v; want %q", path, err, want)
		}
		if _, err := w.record(old, path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("record %s: %v; want %q", path, err, want)
		}
	}
	// A path with nothing at all by its name is another matter.
	if _, err := choose(strings.NewReader(""), io.Discard, []string{"./nots"}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("choose ./nots: %v", err)
	}
}
