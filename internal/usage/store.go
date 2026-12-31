package usage

import (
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
	if limits := s.Unkept.Load(); limits != nil {
		return limits.past()
	}
	file, err := s.File()
	if err != nil {
		return Limits{}
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return Limits{}
	}
	return Kept(text)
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
