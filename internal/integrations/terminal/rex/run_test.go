package rex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rexThat puts a made-up rex command on the PATH.
func rexThat(t *testing.T, does string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte("#!/bin/sh\n"+does+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// The error of a rex command that failed has a reason, also when the command gave none.
func TestRunSaysWhyItFailed(t *testing.T) {
	for does, want := range map[string]string{
		"echo no server >&2; exit 1": "rex window: no server",
		"exit 1":                     "rex window: exit status 1",
		"kill -9 $$":                 "rex window: signal: killed",
	} {
		rexThat(t, does)
		if _, err := run("window", "new"); err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %q", does, err, want)
		}
	}
}

// A rex command that ended well has its answer, also when a process that it left holds its output
// open. An error would have the user open the tab again, though it is there.
func TestRunThatLeavesAProcess(t *testing.T) {
	rexThat(t, "sleep 3 & echo done")
	if out, err := run("window", "new"); err != nil || strings.TrimSpace(string(out)) != "done" {
		t.Errorf("%q, %v", out, err)
	}
}

// A new tab prints its note as text, line by line, whatever a folder or a file that the note
// names is called.
func TestOpenTabPrintsItsNoteAsText(t *testing.T) {
	printed := filepath.Join(t.TempDir(), "printed")
	// The made-up rex runs the command of the tab, as Rex does in the tab, and keeps what it prints.
	rexThat(t, `while [ "$1" != -- ]; do shift; done; shift; "$@" >"`+printed+`" 2>&1; echo '{"block_ids":["p1"]}'`)
	note := "Starting fresh.\nwork\x1b]0;title\a\x1b[31m/P-001\u009b2J \u202ex\r is gone."
	if pane, err := OpenTab("a tab", t.TempDir(), note, []string{"/usr/bin/true"}); err != nil || pane != "p1" {
		t.Fatalf("pane %q, %v", pane, err)
	}
	got, err := os.ReadFile(printed)
	if want := "Starting fresh.\nwork]0;title[31m/P-0012J x is gone.\n\n"; err != nil || string(got) != want {
		t.Errorf("the tab prints %q, %v; want %q", got, err, want)
	}
}
