package usage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
)

// Store is where the reader of a provider keeps what it learned last, for every board: a file in the
// cache folder. The Unknown in it is why the last question had no answer, also while there are
// limits of before.
type Store struct {
	Name string // of the file, without its ending

	// Unkept has what could not be written, as on a full disk, for this process alone.
	Unkept atomic.Pointer[Limits]
}

// File is the path of the file.
func (s *Store) File() (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "proj", s.Name+".json"), err
}

// Last returns what was kept last, or the zero Limits when nothing can be read.
func (s *Store) Last() Limits {
	limits, _ := s.last()
	return limits
}

// last is Last, with an error when there is a file that cannot be read now, as for a process that
// can open no more files. What it holds is then not known, which is not the same as nothing.
func (s *Store) last() (Limits, error) {
	if limits := s.Unkept.Load(); limits != nil {
		return limits.past(), nil
	}
	file, err := s.File()
	if err != nil {
		return Limits{}, nil
	}
	text, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Limits{}, nil
	}
	return Kept(text), err
}

// Keep writes limits to the file, or else has them in Unkept.
func (s *Store) Keep(limits Limits) error {
	// A file has the time on the wall alone. The other clock that Go has stands still while a Mac
	// sleeps, and what is in Unkept would not grow old.
	limits.At, limits.Looked = limits.At.Round(0), limits.Looked.Round(0)
	file, err := s.File()
	if err == nil {
		err = Keep(file, limits)
	}
	if err != nil {
		s.Unkept.Store(&limits)
	} else {
		s.Unkept.Store(nil)
	}
	return err
}
