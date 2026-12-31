package board

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/usage"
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

func TestWallMoved(t *testing.T) {
	now := time.Now()
	was := wallMoved(now, 8*time.Hour)
	if ago := now.Sub(was); ago != 0 {
		t.Errorf("by the clock that Go counts on it was %s ago", ago)
	}
	if ago := now.Round(0).Sub(was.Round(0)); ago != 8*time.Hour {
		t.Errorf("by the clock on the wall it was %s ago", ago)
	}
}

// The board asks for limits as soon as they are old by the clock on the wall, whatever a sleep of the
// Mac or a change of that clock did.
func TestLimitsAreAskedForAfterASleep(t *testing.T) {
	for name, tt := range map[string]struct {
		moved time.Duration
		asks  bool
	}{
		"nothing happened":       {0, false},
		"the Mac slept":          {8 * time.Hour, true},
		"the clock was set back": {-2 * time.Hour, true},
	} {
		m := newModel(Options{Providers: []Provider{{Refresh: func(context.Context) error { return nil }}}})
		m = update(m, m.refreshLimits()())
		m.providers[0].limits = weekOf("All models", 59)
		m.providers[0].limits.Looked = m.providers[0].limits.Looked.Add(-time.Hour) // as when that one failed
		m.providers[0].asked = wallMoved(m.providers[0].asked, tt.moved)
		if asks := m.refreshLimits() != nil; asks != tt.asks {
			t.Errorf("%s: the board asks %v", name, asks)
		}
	}
}

// Limits that a provider stops having, as Claude does after a change of accounts, are asked for at the
// next look, and no more often than others after that.
func TestLimitsOfAnotherAccountAreAskedForAtOnce(t *testing.T) {
	calls := 0
	m := newModel(Options{Providers: []Provider{{Name: "Claude", Refresh: func(context.Context) error { calls++; return nil }}}})
	look := func(limits usage.Limits) {
		m.learn([]usage.Limits{limits})
		if ask := m.refreshLimits(); ask != nil {
			m = update(m, ask())
		}
	}
	old := weekOf("All models", 59)
	old.Looked = old.Looked.Add(-refreshAfter)
	look(old)
	look(weekOf("All models", 60))
	if calls != 1 {
		t.Fatalf("asked %d times for limits that were old once", calls)
	}
	for range 3 {
		look(usage.Limits{})
	}
	if calls != 2 {
		t.Errorf("asked %d times, want once more after the change", calls)
	}
}

// When limits reset is in the time zone that the computer is in, also when that changed since the
// board started.
func TestTheHeaderFollowsTheTimeZone(t *testing.T) {
	t.Setenv("TZ", "") // for the end of the test to set it back
	if err := os.Unsetenv("TZ"); err != nil {
		t.Fatal(err)
	}
	was := zoneFile
	zoneFile = filepath.Join(t.TempDir(), "localtime")
	defer func() { zoneFile = was }()

	limits := weekOf("All models", 5)
	m := newModel(Options{
		Sessions:  func() (map[string]sessions.OpenSession, error) { return listLook().sessions, nil },
		Providers: []Provider{{Name: "Claude", Read: func(time.Duration) usage.Limits { return limits }}},
	})
	m.width, m.height, m.loaded = 160, 40, true
	for _, name := range []string{"Asia/Tokyo", "America/New_York", "", "damaged"} {
		zone := time.Local
		switch name {
		case "":
			if err := os.Remove(zoneFile); err != nil {
				t.Fatal(err)
			}
		case "damaged":
			if err := os.WriteFile(zoneFile, []byte("no zone"), 0o644); err != nil {
				t.Fatal(err)
			}
		default:
			var err error
			if zone, err = time.LoadLocation(name); err != nil {
				t.Skip(err)
			}
			data, err := os.ReadFile("/usr/share/zoneinfo/" + name)
			if err != nil {
				t.Skip(err)
			}
			if err := os.WriteFile(zoneFile, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		m = update(m, m.loadSessions()())
		want := "resets " + limits.Each[0].Resets.In(zone).Format("Mon 3 PM")
		if header := ansi.Strip(m.header()); !strings.Contains(header, want) {
			t.Errorf("in %q the header lacks %q:\n%s", name, want, header)
		}
	}
}
