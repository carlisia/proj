package project

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/macos/icloud"
)

// timesOut is how macOS fails the read of a file that is off the disk when the program may download it
// and the drive does not deliver, as without a network: see ETIMEDOUT in read(2).
func timesOut(path string) error {
	return &fs.PathError{Op: "read", Path: path, Err: syscall.ETIMEDOUT}
}

// offline is a drive other than iCloud that has a file and cannot deliver it.
func offline(t *testing.T, readme string) *drive {
	t.Helper()
	d := newDrive(t, readme)
	d.err = icloud.ErrNotInCloud
	Cloud.Read = func(path string) ([]byte, error) {
		if d.missing(path) {
			return nil, timesOut(path)
		}
		return os.ReadFile(path)
	}
	open := readOpen
	t.Cleanup(func() { readOpen = open })
	readOpen = func(from io.Reader) ([]byte, error) {
		if d.missing(readme) {
			return nil, timesOut(readme)
		}
		return open(from)
	}
	return d
}

// Without a network, a project on another cloud drive stays among the projects as one that is away,
// nothing is written over its README.md, and it is read once it is back.
func TestAnotherCloudDriveWithoutANetwork(t *testing.T) {
	const text = "---\nstatus: active\n---\n# Mine\n"
	root := t.TempDir()
	dir := filepath.Join(root, "P-003 a")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, text)
	d := offline(t, readme)
	for range 3 {
		found, err := Current(root)
		if err != nil || len(found) != 1 {
			t.Fatalf("Current = %s, %v", fullNames(found), err)
		}
		if in, is := errors.AsType[InCloud](found[0].Away); !is || !in.Elsewhere || in.Why != "macOS did not download its README.md" {
			t.Fatalf("the project is %+v", found[0])
		}
		if _, is := errors.AsType[InCloud]((&Project{Dir: dir}).SetStatus(Done)); !is {
			t.Fatal("a write does not say that the file is away")
		}
	}
	if entries, _ := os.ReadDir(dir); read(t, readme) != text || len(entries) != 1 {
		t.Errorf("the folder has %v, and the README.md %q", entries, read(t, readme))
	}
	d.Lock()
	delete(d.away, readme)
	d.Unlock()
	if p, err := Load(dir); err != nil || p.Status != Active {
		t.Errorf("once it is back, Load = %+v, %v", p, err)
	}
}

// A drive that failed at once and then takes long, as when the network comes back, holds up neither the
// board nor a command for longer than the limit.
func TestAnotherCloudDriveThatIsSlowAfterAFailure(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-003 a")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\nstatus: active\n---\n")
	d := offline(t, readme)
	cloudLimit, cloudAgain = 300*time.Millisecond, 0
	_, _ = Load(dir)
	settled(t, readme)

	hang, held := make(chan struct{}), 3*time.Second
	Cloud.Read = func(path string) ([]byte, error) {
		if d.missing(path) {
			select {
			case <-hang:
			case <-time.After(held):
			}
			d.Lock()
			delete(d.away, path)
			d.Unlock()
		}
		return os.ReadFile(path)
	}
	for name, wait := range map[string]bool{"the board": false, "a command": true} {
		WaitForCloud(wait)
		t.Cleanup(func() { WaitForCloud(true) })
		d.take(readme)
		began := time.Now()
		found, err := Current(root)
		if took := time.Since(began); err != nil || len(found) != 1 || took > held/2 {
			t.Errorf("%s waited %v for %s, %v", name, took.Round(100*time.Millisecond), fullNames(found), err)
		}
	}
	close(hang)
}

// A file that goes off the disk after proj looked at it is away too when its read times out. A time-out
// of any other file, as on a network folder, keeps the text of the system.
func TestATimeOutIsOfTheCloudOnlyForAFileOffTheDisk(t *testing.T) {
	for name, goes := range map[string]bool{"off the disk": true, "on a network folder": false} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "P-003 a")
			readme := filepath.Join(dir, "README.md")
			write(t, readme, "x")
			d := newDrive(t)
			d.err = icloud.ErrNotInCloud
			Cloud.Read = func(path string) ([]byte, error) {
				if goes {
					d.take(readme)
				}
				return nil, timesOut(path)
			}
			_, err := Load(dir)
			if _, is := errors.AsType[InCloud](err); is != goes || !goes && !strings.HasSuffix(err.Error(), "operation timed out") {
				t.Errorf("Load: %v", err)
			}
			settled(t, readme)
		})
	}
}
