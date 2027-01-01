package project

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// A board reads the projects at each look. With its notes kept, a look reads again only the
// README.md that the disk says has changed, and gives what a read of each one gives.
func TestNotesReadAReadmeAgainOnlyWhenItChanged(t *testing.T) {
	root := t.TempDir()
	t.Setenv("REXPROJ", root)
	one := filepath.Join(root, "work", "P-001 One", "README.md")
	two := filepath.Join(root, "work", "P-002 Two", "README.md")
	// The session of the first was started in a folder of the name that the project had before.
	moved := filepath.Join(root, "work", "P-001 One", "src")
	write(t, one, "---\nstatus: active\nclaude_session: 11111111-1111-7111-8111-111111111111\nclaude_cwd: "+filepath.Join(root, "work", "P-001 Uno", "src")+"\n---\n# One\n")
	write(t, two, "---\nstatus: paused\n---\n# Two\n")

	read := map[string]int{}
	fromDisk := Cloud.Read
	t.Cleanup(func() { Cloud.Read = fromDisk })
	Cloud.Read = func(path string) ([]byte, error) {
		read[path]++
		return fromDisk(path)
	}
	notes := new(Notes)
	look := func(name string, reads ...string) []Project {
		t.Helper()
		clear(read)
		got, err := notes.Current(root)
		if again := slices.Sorted(maps.Keys(read)); !slices.Equal(again, reads) {
			t.Errorf("%s: read %v, want %v", name, again, reads)
		}
		want, wantErr := Current(root)
		for _, all := range [][]Project{got, want} {
			for i := range all {
				all[i].folder = nil // each is another answer of the disk about the same folder
			}
		}
		if !reflect.DeepEqual(got, want) || fmt.Sprint(err) != fmt.Sprint(wantErr) {
			t.Errorf("%s:\n got %+v, %v\nwant %+v, %v", name, got, err, want, wantErr)
		}
		return got
	}

	if got := look("the first look", one, two); len(got) != 2 {
		t.Fatalf("%d projects, want 2", len(got))
	}
	look("a look with nothing new")

	write(t, two, "---\nstatus: active\n---\n# Two, with more\n")
	if got := look("after one was written", two); got[1].Status != "active" {
		t.Errorf("the status is %q, want the new one", got[1].Status)
	}

	// The folder of the session is looked for on the disk, and no README.md says that it came.
	if err := os.MkdirAll(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := look("after the folder of a session came"); got[0].Cwd != moved {
		t.Errorf("the session is in %q, want %q", got[0].Cwd, moved)
	}

	// A write that leaves the size and the time of the last write, as a program can.
	was, err := os.Stat(two)
	if err != nil {
		t.Fatal(err)
	}
	write(t, two, "---\nstatus: paused\n---\n# Two, with more\n")
	if err := os.Chtimes(two, was.ModTime(), was.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := look("after a write of the same size and time", two); got[1].Status != "paused" {
		t.Errorf("the status is %q, want the new one", got[1].Status)
	}

	// A README.md that may no longer be read is not answered from what it gave before.
	if os.Getuid() != 0 {
		if err := os.Chmod(two, 0); err != nil {
			t.Fatal(err)
		}
		if got := look("while one may not be read", two); len(got) != 1 {
			t.Errorf("%d projects, want the one that can be read", len(got))
		}
		if err := os.Chmod(two, 0o644); err != nil {
			t.Fatal(err)
		}
		look("once it may be read again", two)
	}

	// An editor saves a file by putting another in its place.
	write(t, two+".new", "---\nstatus: paused\n---\n# Two, with less\n")
	if err := os.Rename(two+".new", two); err != nil {
		t.Fatal(err)
	}
	look("after one was replaced", two)

	if err := os.RemoveAll(filepath.Dir(two)); err != nil {
		t.Fatal(err)
	}
	if got := look("after a project went"); len(got) != 1 || len(notes.kept) != 1 {
		t.Errorf("%d projects and %d kept, want one of each", len(got), len(notes.kept))
	}
}
