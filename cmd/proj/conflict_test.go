package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// unmergedNote is the README.md of the project of a world as a pull leaves it when this computer and
// another each recorded a session since the last one.
const unmergedNote = "---\nstatus: active\n<<<<<<< HEAD\nclaude_session: " + old + "\n=======\n" +
	"claude_session: 22222222-2222-2222-2222-222222222222\n>>>>>>> 7d1dd5e\n---\n# X\n"

// refuses reports whether an error is the one that says what to do about a conflict.
func refuses(err error) bool {
	return err != nil && strings.Contains(err.Error(), "has a git conflict: resolve it first")
}

// A project whose README.md has a git conflict in its frontmatter is opened by no command, and none
// records, unlinks or sets a checkpoint in it: each says what to do, before a tab is made or a session
// started, and the note stays as git left it.
func TestNoCommandTakesAProjectWithAConflict(t *testing.T) {
	w := newWorld(t)
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	readme := filepath.Join(w.p.Dir, "README.md")
	notes := filepath.Join(w.p.Dir, "notes")
	w.write(filepath.Join(notes, "README.md"), "# A checkpoint\n")
	w.write(readme, unmergedNote)
	t.Chdir(t.TempDir())
	command := func(cmd func() *cobra.Command, args ...string) func() error {
		return func() error {
			_, _, err := ran(cmd(), args...)
			return err
		}
	}
	for name, run := range map[string]func() error{
		"open 1":                  command(openCmd, "1"),
		"open 1 --fresh":          command(openCmd, "1", "--fresh"),
		"open PATH":               command(openCmd, w.p.Dir),
		"open PATH --fresh":       command(openCmd, w.p.Dir, "--fresh"),
		"open a folder in it":     command(openCmd, notes),
		"the board opens it":      func() error { return w.open(w.p, false) }, // as it was read before the pull
		"the board starts fresh":  func() error { return w.open(w.p, true) },
		"record 1":                command(recordCmd, "1", "--session", old),
		"record PATH":             command(recordCmd, w.p.Dir, "--session", old),
		"record a folder in it":   command(recordCmd, notes, "--session", old),
		"record a checkpoint":     command(recordCmd, notes),
		"record 1 --session none": command(recordCmd, "1", "--session", "none"),
	} {
		if err := run(); !refuses(err) {
			t.Errorf("%s returns %v", name, err)
		}
		if tabs := w.tabs(); len(tabs) != 0 {
			t.Fatalf("%s opened %q", name, tabs)
		}
		if now := noteAt(t, readme); now != unmergedNote {
			t.Fatalf("%s changed the note to\n%s", name, now)
		}
	}
	out, said, err := ran(listCmd(), []string{}...)
	if err != nil || !strings.Contains(out, "P-001 x") || !refuses(errors.New(said)) || strings.Contains(said, "iCloud") {
		t.Errorf("list prints %q and notes %q, %v", out, said, err)
	}
}

// noteAt is what a file holds.
func noteAt(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A session is not sent /rex-proj-checkpoint to save a checkpoint of a project whose README.md has such a conflict:
// its "proj record" could not write the note, and the tab would close on a checkpoint that is not set.
func TestNoCheckpointIsAskedForInAConflict(t *testing.T) {
	s := newTalks(t)
	readme := filepath.Join(s.w.p.Dir, "README.md")
	s.w.write(readme, unmergedNote)
	if err := s.saver().save(t.Context(), s.on, s.w.p); !refuses(err) || len(s.sent) != 0 {
		t.Errorf("save returns %v after it sent %q", err, s.sent)
	}
	if now := noteAt(t, readme); now != unmergedNote {
		t.Errorf("the note is\n%s", now)
	}
}
