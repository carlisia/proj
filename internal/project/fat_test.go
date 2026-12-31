package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// fatDisk mounts an empty FAT disk, and skips the test where macOS does not let it.
func fatDisk(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	image, at := filepath.Join(dir, "fat.dmg"), filepath.Join(dir, "disk")
	if err := os.Mkdir(at, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"create", "-quiet", "-size", "8m", "-fs", "MS-DOS", "-volname", "PROJFAT", image},
		{"attach", "-quiet", "-nobrowse", "-mountpoint", at, image},
	} {
		if out, err := exec.Command("/usr/bin/hdiutil", args...).CombinedOutput(); err != nil {
			t.Skipf("no FAT disk: hdiutil %s: %v %s", args[0], err, out)
		}
	}
	t.Cleanup(func() {
		if out, err := exec.Command("/usr/bin/hdiutil", "detach", "-quiet", "-force", at).CombinedOutput(); err != nil {
			t.Errorf("the disk stays mounted: %v %s", err, out)
		}
	})
	return at
}

// A FAT disk, as many USB sticks have, takes a save like any disk without a swap.
func TestWriteOnAFATDisk(t *testing.T) {
	dir := filepath.Join(fatDisk(t), "P-001 a")
	path := filepath.Join(dir, "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	beforeRename = func() {
		once.Do(func() {
			if err := appendTo(path, []byte("added\n")); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(func() { beforeRename = func() {} })
	if err := p.SetStatus(Waiting); err != nil {
		t.Errorf("SetStatus: %v", err)
	}
	if got := read(t, path); got != "---\nstatus: waiting\n---\nold\nadded\n" {
		t.Errorf("the note is %q", got)
	}
}
