package project

import (
	"math"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// A note is as old after rex-proj wrote it as before, and keeps what Finder knows of it.
func TestWriteKeepsWhenTheNoteWasMade(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "P-001 x")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\nstatus: active\n---\n# X\n")
	old := time.Now().Add(-40 * 24 * time.Hour)
	if err := os.Chtimes(readme, old, old); err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(readme, "com.example.tag", []byte("kept"), 0); err != nil {
		t.Fatal(err)
	}
	p := Project{Dir: dir}
	for range 2 {
		if err := p.SetStatus(Done); err != nil {
			t.Fatal(err)
		}
		var now syscall.Stat_t
		if err := syscall.Stat(readme, &now); err != nil {
			t.Fatal(err)
		}
		if born := time.Unix(now.Birthtimespec.Unix()); math.Abs(born.Sub(old).Seconds()) > 2 {
			t.Errorf("the note was made %s, and is now made %s", old.Format(time.DateOnly), born.Format(time.DateOnly))
		}
		if changed := time.Unix(now.Mtimespec.Unix()); time.Since(changed) > time.Minute {
			t.Errorf("the note was last changed %s", changed)
		}
		value := make([]byte, 16)
		if n, err := unix.Getxattr(readme, "com.example.tag", value); err != nil || string(value[:n]) != "kept" {
			t.Errorf("the attribute: %q, %v", value[:max(n, 0)], err)
		}
	}
}
