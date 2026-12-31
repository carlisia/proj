package usage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

// wallMoved returns a time as it is to a program after the clock on the wall moved by so many whole
// seconds and the one that Go counts on did not: forth as while a Mac sleeps, or back as when somebody
// sets it.
func wallMoved(at time.Time, by time.Duration) time.Time {
	if at.String() == at.Round(0).String() { // it has the time on the wall alone
		return at.Add(-by)
	}
	// The first word of a time.Time that has both clocks: the seconds on the wall start at bit 30.
	*(*uint64)(unsafe.Pointer(&at)) -= uint64(int64(by/time.Second)) << 30
	return at
}

// Limits that no file could be written for grow old by the clock on the wall, as those in a file do.
func TestUnkeptLimitsGrowOldInASleep(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	if err := os.WriteFile(home, nil, 0o600); err != nil { // so there can be no cache folder in it
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	for name, tt := range map[string]struct {
		moved, age time.Duration
		known      bool
	}{
		"nothing happened":       {0, 0, true},
		"the Mac slept":          {8 * time.Hour, 8 * time.Hour, true},
		"it slept for two days":  {48 * time.Hour, 0, false},
		"the clock was set back": {-2 * time.Hour, 0, false},
	} {
		s := &Store{Name: "made-up"}
		err := s.Refresh(t.Context(), time.Second, func(context.Context) (Limits, error) {
			return Limits{Balance: "$5", At: time.Now()}, nil
		})
		if err == nil || s.Unkept.Load() == nil {
			t.Fatalf("%s: the limits were written: %v", name, errors.Unwrap(err))
		}
		kept := *s.Unkept.Load()
		kept.At, kept.Looked = wallMoved(kept.At, tt.moved), wallMoved(kept.Looked, tt.moved)
		s.Unkept.Store(&kept)
		got := s.Recent()
		if got.Known() != tt.known {
			t.Errorf("%s: limits are %+v", name, got)
		}
		if age := time.Since(got.At).Round(time.Minute); got.Known() && age != tt.age {
			t.Errorf("%s: they are %s old, want %s", name, age, tt.age)
		}
		if time.Since(got.Looked) < 0 {
			t.Errorf("%s: they were looked for at a time to come, %s", name, got.Looked)
		}
	}
}
