package project

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A session without a transcript here can have one on another computer with the same workspace, so
// its ID stays in the note, unless that would push out one that is resumable here.
func TestRecordKeepsTheSessionThatItReplaces(t *testing.T) {
	const now, was, before = "33333333-3333-3333-3333-333333333333", idA, idB
	for name, tt := range map[string]struct {
		previous string
		here     string // the sessions that are resumable here
		want     string
	}{
		"resumable":                            {"", was, was},
		"not here":                             {"", "", was},
		"not here, nor the one before":         {before, "", was},
		"not here, but the one before":         {before, before, before},
		"not here, and the one before is back": {now, now, was},
		"both here":                            {before, was + before, was},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "P-001 x")
			write(t, filepath.Join(dir, "README.md"), "---\nclaude_session: "+was+"\nclaude_previous: "+tt.previous+"\n---\n")
			p := Project{Dir: dir}
			if _, err := p.SetSession(now, "/w", func(id string) bool { return strings.Contains(tt.here, id) }); err != nil {
				t.Fatal(err)
			}
			if p, err := Load(dir); err != nil || p.Session != now || p.Previous != tt.want {
				t.Errorf("session %s, previous %s, %v; want previous %s", p.Session, p.Previous, err, tt.want)
			}
		})
	}
}

// A shell opens the note for a command that writes to it only after the note was replaced.
func TestWriteKeepsWhatIsWrittenAfterTheReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	shell, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	wait := awaitLate
	t.Cleanup(func() { awaitLate = wait })
	awaitLate = func() {
		if _, err := shell.WriteString("late\n"); err != nil {
			t.Error(err)
		}
	}
	err = writeFields(path, only(field{keyStatus, Done}))
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nold\nlate\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

// A category or an inactive folder can be a link to another disk, where no rename leads.
func TestAMoveToAnotherDiskSaysWhatToDo(t *testing.T) {
	root := filed(t, "personal/P-004 b", "work/P-001 g")
	p, err := Load(filepath.Join(root, "personal", "P-004 b"))
	if err != nil {
		t.Fatal(err)
	}
	rename = func(from, to string) error {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
	}
	t.Cleanup(func() { rename = os.Rename })
	_, moved := p.MoveTo("work")
	_, put := p.Deactivate()
	for _, tt := range []struct {
		err  error
		want string
	}{
		{moved, `personal/P-004 b is on another disk than work; move its folder there by hand, as "P-002 b"`},
		{put, `personal/P-004 b is on another disk than x_inActive; move its folder there by hand, as "P-004 b"`},
	} {
		if tt.err == nil || tt.err.Error() != tt.want {
			t.Errorf("got %v, want %s", tt.err, tt.want)
		}
	}
	if !isFolder(p.Dir) {
		t.Error("the project is not where it was")
	}
}
