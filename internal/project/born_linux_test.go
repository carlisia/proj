package project

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A folder that is made after another one was deleted can have its number on the disk.
func TestRenamedTakesNoOtherProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), projectsDir, "work")
	old, other := filepath.Join(root, "P-026 Old"), filepath.Join(root, "P-031 Other")
	for range 20 {
		if err := os.MkdirAll(old, 0o755); err != nil {
			t.Fatal(err)
		}
		p, err := Load(old)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond) // the clock of a disk can stand still for 10
		if err := os.Remove(old); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(other, 0o755); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(other)
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(info, p.folder) {
			if now, ok := p.Renamed(); ok {
				t.Errorf("%s passes for %s, which is gone", now.Name, p.Name)
			}
			return
		}
		if err := os.Remove(other); err != nil {
			t.Fatal(err)
		}
	}
	t.Skip("the disk gives no number a second time")
}
