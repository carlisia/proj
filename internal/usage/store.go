package usage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
)

// keepFor is how old limits may be that Recent returns. Older ones say little about today, and why
// there are no newer ones says more.
const keepFor = 24 * time.Hour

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

// Recent returns the limits of the last day, and the reason when the provider has given none since.
func (s *Store) Recent() Limits {
	last := s.Last()
	if last.Known() && time.Since(last.At) < keepFor {
		return last
	}
	return Limits{Unknown: last.Unknown, Looked: last.Looked}
}

// Refresh asks the provider for its limits and keeps them. When it gives none, those of before stay,
// with the reason. limit is how long an answer may take.
//
// One process asks at a time. While another does, and where one has just done so, it returns
// at once: what that one learns is for all of them. One whose context ends keeps nothing, so
// that the next one asks at once.
func (s *Store) Refresh(ctx context.Context, limit time.Duration, ask func(context.Context) (Limits, error)) error {
	// A lock that cannot be had for another reason is no reason to go without new limits.
	if turn, err := lock.Try(s.Name + " limits"); err == nil {
		if turn == nil {
			return nil
		}
		defer turn.Close()
		if time.Since(s.Last().Looked) < limit {
			return nil
		}
	}
	limits, err := ask(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !limits.Known() {
		reason := limits.Unknown
		limits = s.Last()
		limits.Unknown = reason
	}
	limits.Looked = time.Now()
	return errors.Join(err, s.Keep(limits))
}
