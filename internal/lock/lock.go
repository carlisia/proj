// Package lock keeps separate runs of proj out of each other's way.
package lock

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Held is a lock that this process has.
type Held struct{ *os.File }

// Close releases the lock at once. Closing the file alone does not: a program that is being started
// at that moment has the file too, until it runs. Without a lock it does nothing.
func (h *Held) Close() {
	if h == nil {
		return
	}
	_ = syscall.Flock(int(h.Fd()), syscall.LOCK_UN)
	_ = h.File.Close()
}

// On waits for the lock on a file or directory. Closing the result releases it, and so does
// the end of the process.
func On(path string) (*Held, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return held(f, filepath.Base(path), waitLimit)
}

// Named waits for a lock that is known by a name.
func Named(name string) (*Held, error) {
	f, err := named(name)
	if err != nil {
		return nil, err
	}
	return held(f, name, waitLimit)
}

// Brief is how long a program waits for a lock while a person waits for the program: long
// enough for a holder that is at work, and too short to be felt.
const Brief = 250 * time.Millisecond

// OnBriefly is On, for a caller that a person waits for. It gives up after Brief.
func OnBriefly(path string) (*Held, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return held(f, filepath.Base(path), Brief)
}

// NamedBriefly is Named, for a caller that a person waits for. It gives up after Brief.
func NamedBriefly(name string) (*Held, error) {
	f, err := named(name)
	if err != nil {
		return nil, err
	}
	return held(f, name, Brief)
}

// named opens the file of a lock that is known by a name.
func named(name string) (*os.File, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, "proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	file := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
	return os.OpenFile(filepath.Join(dir, file), os.O_CREATE|os.O_RDWR, 0o644)
}

// Try takes the lock that is known by a name when no one has it, and returns nil when someone
// does. Closing the result releases it, and so does the end of the process.
func Try(name string) (*Held, error) {
	f, err := named(name)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	return &Held{f}, nil
}

// waitLimit is how long a lock is waited for. What runs under one takes milliseconds, so a
// holder that keeps it longer is stuck.
var waitLimit = 10 * time.Second

// held is wait, with the lock as its result.
func held(f *os.File, what string, limit time.Duration) (*Held, error) {
	if err := wait(f, what, limit); err != nil {
		return nil, err
	}
	return &Held{f}, nil
}

// wait takes the lock on f within limit. what names the lock in the error.
func wait(f *os.File, what string, limit time.Duration) error {
	for start := time.Now(); ; time.Sleep(5 * time.Millisecond) {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return nil
		case !errors.Is(err, syscall.EWOULDBLOCK):
			f.Close()
			return fmt.Errorf("lock %s: %w", f.Name(), err)
		case time.Since(start) > limit:
			f.Close()
			return fmt.Errorf("%s is locked by another proj process; try again, or end that process", what)
		}
	}
}

// Taken is the error for a claim that was made a moment ago.
type Taken struct{ Ago, Left time.Duration }

func (t Taken) Error() string {
	return fmt.Sprintf("claimed %.0f seconds ago, for another %.0f", t.Ago.Seconds(), t.Left.Seconds())
}

// The file of a claim starts with this while the claim stands. Its note follows.
const claimed = "claimed "

// Claim reserves a name for a while, also beyond the end of the process. It returns Taken
// when the name is reserved already.
func Claim(name string, hold time.Duration) error {
	f, err := Named(name)
	if err != nil {
		return err
	}
	defer f.Close()
	_, ago, err := read(f.File)
	if err != nil {
		return err
	}
	if ago < hold {
		return Taken{ago, hold - ago}
	}
	return write(f.File, claimed)
}

// Note adds a text to a claim, for Claimed to return.
func Note(name, text string) error {
	f, err := Named(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return write(f.File, claimed+text)
}

// Claimed returns the note of a claim that was made less than hold ago, or "".
func Claimed(name string, hold time.Duration) (note string, err error) {
	f, err := Named(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	note, ago, err := read(f.File)
	if err != nil || ago >= hold {
		return "", err
	}
	return note, nil
}

// Release ends a claim early, if it still has this note. Another process can have made a
// claim of its own since the note was read.
func Release(name, note string) error {
	f, err := Named(name)
	if err != nil {
		return err
	}
	defer f.Close()
	if now, _, err := read(f.File); err != nil || now != note {
		return err
	}
	return f.Truncate(0)
}

// read returns a claim's note and age. Without a claim the age is the largest there is, and
// a file that does not start as a claim's does is no claim.
func read(f *os.File) (note string, ago time.Duration, err error) {
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return "", 0, err
	}
	note, stands := strings.CutPrefix(string(data), claimed)
	if ago = time.Since(info.ModTime()); !stands || ago < 0 {
		return "", math.MaxInt64, nil
	}
	return note, ago, nil
}

// write puts text in the place of what the file holds. What a full disk has no room for leaves
// the claim that was there.
func write(f *os.File, text string) error {
	if _, err := f.WriteAt([]byte(text), 0); err != nil {
		return err
	}
	return f.Truncate(int64(len(text)))
}
