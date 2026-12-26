package project

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Every writer changes a different property, so all of the changes must be there afterwards.
func TestConcurrentWritesKeepEachOther(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	for range 50 {
		write(t, filepath.Join(dir, "README.md"), "---\nstatus: backlog\n---\n# X\n")
		var wg sync.WaitGroup
		for _, change := range []func() error{
			func() error { return (&Project{Dir: dir}).SetStatus(Done) },
			func() error { return (&Project{Dir: dir}).SetRank(7.5) },
			func() error { _, err := Record(root, dir, idA, "/w", never); return err },
		} {
			wg.Go(func() {
				if err := change(); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		p, err := Load(dir)
		if err != nil || p.Status != Done || p.Rank != 7.5 || p.Session != idA {
			t.Fatalf("a change was lost: %+v, %v", p, err)
		}
	}
}

func TestCurrentSkipsUnreadableProject(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 good", "README.md"), "---\nstatus: active\n---\n")
	bad := filepath.Join(root, "P-002 bad", "README.md")
	write(t, bad, "x")
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	got, err := Current(root)
	if len(got) != 1 || got[0].Name != "P-001 good" {
		t.Errorf("Current = %+v, want the good project", got)
	}
	if err == nil || !strings.Contains(err.Error(), "P-002 bad") {
		t.Errorf("err = %v, want one that names the bad project", err)
	}
}

func TestWriteKeepsAnEditMadeMeanwhile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	first := true
	err := writeFields(path, func([]string, string) []field {
		if first {
			first = false
			write(t, path, "---\nstatus: active\n---\nedited\n")
		}
		return []field{{keyStatus, Done}}
	})
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nedited\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestWriteKeepsWindowsLineEnds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	for _, mark := range []string{"", "\ufeff"} {
		write(t, path, mark+"---\r\ntags: [a]\r\nstatus: waiting\r\n---\r\n# X\r\n")
		if err := (&Project{Dir: dir}).SetRank(3); err != nil {
			t.Fatal(err)
		}
		if got := read(t, path); got != "---\r\ntags: [a]\r\nstatus: waiting\r\nrank: 3\r\n---\r\n# X\r\n" {
			t.Errorf("got %q", got)
		}
	}
}

func TestInterruptedWriteLeavesNothingBehind(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".proj-tmp"), "half a no")
	if err := (&Project{Dir: dir}).SetStatus(Done); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".proj-tmp")); err == nil {
		t.Error("the interrupted write's file is still there")
	}
}

func TestRecordThroughLinkedVault(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "P-001 x")
	write(t, filepath.Join(dir, "sub", "README.md"), "# X\n")
	readme, err := Record(link, filepath.Join(dir, "sub"), idA, "/w", never)
	if err != nil || readme != filepath.Join(dir, "README.md") {
		t.Errorf("Record = %q, %v", readme, err)
	}
}

func TestRecordNeedsTheCheckpointFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	write(t, filepath.Join(dir, "sub", "notes.md"), "")
	if _, err := Record(root, filepath.Join(dir, "sub"), idA, "/w", never); err == nil {
		t.Error("Record accepted a folder without a README.md")
	}
}

func TestCreateSkipsNumbersInUse(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "P-002 linked")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "P-99999999999999999999 x", "a.md"), "")
	dir, err := Create(root, "t")
	if err != nil || filepath.Base(dir) != "P-003 t" {
		t.Errorf("Create = %q, %v", dir, err)
	}
}

func TestRootIsAbsolute(t *testing.T) {
	vault := t.TempDir()
	write(t, filepath.Join(vault, "01 Projects", "P-001 x", "a.md"), "")
	t.Chdir(vault)
	t.Setenv("VAULT_MAIN", ".")
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Current(root); err != nil || len(got) != 1 {
		t.Errorf("Current = %v, %v", got, err)
	}
}

// A write that was interrupted in a note that may not be written leaves a file of that mode.
func TestWriteReplacesALeftoverItMayNotWrite(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "README.md"), "---\nstatus: active\n---\n")
	write(t, filepath.Join(dir, ".proj-tmp"), "half a no")
	if err := os.Chmod(filepath.Join(dir, ".proj-tmp"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := (&Project{Dir: dir}).SetStatus(Done); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "README.md")); got != "---\nstatus: done\n---\n" {
		t.Errorf("got %q", got)
	}
}

// An editor that writes the note in place can do so after the last comparison, into the
// file that the write then replaces.
func TestWriteKeepsAnEditInPlaceAtTheLastMoment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	edits := 0
	beforeRename = func() {
		if edits++; edits > 1 {
			return
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString("edited\n"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { beforeRename = func() {} })
	err := writeFields(path, only(field{keyStatus, Done}))
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nold\nedited\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

// A project that is a link to a disk that is away now still has its number.
func TestCreateCountsALinkToNowhere(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 here", "a.md"), "")
	if err := os.Symlink(filepath.Join(t.TempDir(), "away"), filepath.Join(root, "P-002 away")); err != nil {
		t.Fatal(err)
	}
	if dir, err := Create(root, "t"); err != nil || filepath.Base(dir) != "P-003 t" {
		t.Errorf("Create = %q, %v", dir, err)
	}
}

func TestCreateRefusesAfterTheLastNumber(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-9223372036854775807 last", "a.md"), "")
	dir, err := Create(root, "t")
	if err == nil || !strings.Contains(err.Error(), "P-9223372036854775807") {
		t.Errorf("Create = %q, %v", dir, err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 1 {
		t.Errorf("%d folders are there, want the one", len(entries))
	}
}

func TestNewRootSaysThatALinkLeadsNowhere(t *testing.T) {
	vault := t.TempDir()
	if err := os.Symlink(filepath.Join(t.TempDir(), "away"), filepath.Join(vault, "01 Projects")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VAULT_MAIN", vault)
	if _, err := NewRoot(); err == nil || !strings.Contains(err.Error(), "link to a folder that is not there") {
		t.Errorf("NewRoot: %v", err)
	}
}
