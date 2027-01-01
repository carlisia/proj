package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// The board can hold a project as it was before its README.md got a git conflict. While the session
// of that project is open, opening it goes to the tab, and the note stays as git left it. A fresh
// start is refused as for any project with a conflict, and so is opening it once the tab is closed.
func TestOpenGoesToTheTabOfAProjectWithAConflict(t *testing.T) {
	w := newWorld(t)
	readme := filepath.Join(w.p.Dir, "README.md")
	w.write(readme, unmergedNote)
	w.write(filepath.Join(w.fake, "panes", old), "")
	var out strings.Builder
	if err := open(&out, sessions.OpenSessions, w.p, false); err != nil || out.String() != "P-001 x is already open; switched to its tab\n" {
		t.Errorf("err = %v, out = %q", err, out.String())
	}
	if err := open(&out, sessions.OpenSessions, w.p, true); !refuses(err) {
		t.Errorf("a fresh start returns %v", err)
	}
	if tabs := w.tabs(); len(tabs) != 0 || noteAt(t, readme) != unmergedNote {
		t.Errorf("tabs = %q, and the note is\n%s", tabs, noteAt(t, readme))
	}
}
