// Package lock keeps separate runs of proj out of each other's way.
package lock

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// On waits for the lock on a file or directory. Closing the result releases it, and so does
// the end of the process.
func On(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return f, wait(f)
}

// Named waits for a lock that is known by a name.
func Named(name string) (*os.File, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, "proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	file := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	return f, wait(f)
}

func wait(f *os.File) error {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	return nil
}

// Taken is the error for a claim that was made a moment ago.
type Taken struct{ Ago, Left time.Duration }

func (t Taken) Error() string {
	return fmt.Sprintf("claimed %.0f seconds ago, for another %.0f", t.Ago.Seconds(), t.Left.Seconds())
}

// Claim reserves a name for a while, also beyond the end of the process. It returns Taken
// when the name is reserved already. Calling giveBack ends the reservation early.
func Claim(name string, hold time.Duration) (giveBack func(), err error) {
	f, err := Named(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	// The file has content while it stands for a claim, made when it was last written.
	if ago := time.Since(info.ModTime()); info.Size() > 0 && ago >= 0 && ago < hold {
		return nil, Taken{ago, hold - ago}
	}
	if err := f.Truncate(0); err != nil {
		return nil, err
	}
	if _, err := f.WriteString("claimed\n"); err != nil {
		return nil, err
	}
	return func() { _ = os.Truncate(f.Name(), 0) }, nil
}
