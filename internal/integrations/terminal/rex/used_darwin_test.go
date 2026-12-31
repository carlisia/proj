package rex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// usedWorld puts scripts in the place of the commands that LastUse runs.
func usedWorld(t *testing.T, front, idle string) {
	t.Helper()
	dir, wasFront, wasIdle, wasLimit := t.TempDir(), lsappinfo, ioreg, useLimit
	t.Cleanup(func() { lsappinfo, ioreg, useLimit = wasFront, wasIdle, wasLimit })
	// Only what hangs is to run into the limit, however busy the computer is.
	if useLimit = 20 * time.Second; strings.Contains(front+idle, "sleep") {
		useLimit = time.Second
	}
	lsappinfo, ioreg = filepath.Join(dir, "lsappinfo"), filepath.Join(dir, "ioreg")
	for name, script := range map[string]string{lsappinfo: front, ioreg: idle} {
		if script == "" {
			continue
		}
		if err := os.WriteFile(name, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	inFront = `[ "$1" = front ] && echo ASN:0x0-0x1: && exit
[ "$*" = "info -only bundleid ASN:0x0-0x1:" ] && echo '"CFBundleIdentifier"="com.superlogical.rex"'`
	twoSeconds = `echo '+-o IOHIDSystem  <class IOHIDSystem>
  |   "HIDScrollCountMaxTimeDeltaBetween" = 600
  |   "HIDIdleTime" = 2000000000
  |   "HIDServiceSupport" = Yes'`
)

// LastUse goes back from now by what ioreg counts, when Rex is the app in front.
func TestLastUse(t *testing.T) {
	usedWorld(t, inFront, twoSeconds)
	before := time.Now()
	used := LastUse()
	if early, late := before.Add(-2*time.Second), time.Now().Add(-2*time.Second); used.Before(early) || used.After(late) {
		t.Errorf("used at %v, want from %v to %v", used, early, late)
	}
}

// A use is at no later time than LastUse was asked at, however late macOS answers: a later one could
// be of another app, and count as a sign that the user read what they had no time to.
func TestLastUseOfASlowMac(t *testing.T) {
	usedWorld(t, inFront, twoSeconds+"\nexec /bin/sleep 0.5")
	useLimit = 20 * time.Second
	asked := time.Now()
	if used := LastUse(); used.IsZero() || used.After(asked.Add(-1900*time.Millisecond)) {
		t.Errorf("used %v before it was asked, want 2 s", asked.Sub(used))
	}
}

// Whatever keeps LastUse from knowing gives the zero time, and soon.
func TestLastUseThatCannotBeTold(t *testing.T) {
	woke, err := unix.SysctlTimeval("kern.waketime")
	if err != nil {
		t.Fatal(err)
	}
	asleep := fmt.Sprintf(`echo '"HIDIdleTime" = %d'`, (time.Since(time.Unix(woke.Unix())) + time.Hour).Nanoseconds())
	for what, tt := range map[string]struct{ front, idle string }{
		"another app is in front":              {`[ "$1" = front ] && echo ASN:0x0-0x1: || echo '"CFBundleIdentifier"="com.apple.Safari"'`, twoSeconds},
		"an app like Rex is in front":          {`[ "$1" = front ] && echo ASN:0x0-0x1: || echo '"CFBundleIdentifier"="com.superlogical.rexx"'`, twoSeconds},
		"no app is in front":                   {"exit 0", twoSeconds},
		"lsappinfo fails":                      {"exit 1", twoSeconds},
		"lsappinfo is missing":                 {"", twoSeconds},
		"lsappinfo hangs":                      {"sleep 30", twoSeconds},
		"ioreg fails":                          {inFront, twoSeconds + "\nexit 1"},
		"ioreg is missing":                     {inFront, ""},
		"ioreg hangs":                          {inFront, "sleep 30"},
		"ioreg says nothing":                   {inFront, "exit 0"},
		"ioreg says something else":            {inFront, `echo '"HIDIdleTime" = Yes'`},
		"ioreg counts past all sense":          {inFront, `echo '"HIDIdleTime" = 99999999999999999999'`},
		"the use is from before the Mac slept": {inFront, asleep},
	} {
		t.Run(what, func(t *testing.T) {
			usedWorld(t, tt.front, tt.idle)
			began := time.Now()
			if used := LastUse(); !used.IsZero() {
				t.Errorf("used at %v, want the zero time", used)
			}
			if took := time.Since(began); took > 5*time.Second && useLimit == time.Second {
				t.Errorf("it took %v", took)
			}
		})
	}
}
