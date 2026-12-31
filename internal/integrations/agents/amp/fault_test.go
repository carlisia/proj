package amp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/usage"
)

// A time that is still to come, as after the clock was set back, gives no age: its balance does
// not pass for a new one, and a new one is asked for.
func TestBalanceOfAClockThatWasAhead(t *testing.T) {
	const week = 7 * 24 * time.Hour
	for what, at := range map[string]time.Duration{"told": week, "only asked": -time.Hour} {
		run, _ := fakeAmp(t)
		run(recorded(t, "usage.txt"))
		now := time.Now()
		if err := store.Keep(usage.Limits{Balance: "$1 of credit left", At: now.Add(at), Looked: now.Add(week)}); err != nil {
			t.Fatal(err)
		}
		if limits := ReadLimits(time.Hour); limits.Known() != (at < 0) || !limits.Looked.IsZero() {
			t.Errorf("%s a week from now: %+v", what, limits)
		}
		if err := RefreshLimits(t.Context()); err != nil {
			t.Error(err)
		}
		if limits := ReadLimits(time.Hour); limits.Balance != "$17.46 of credit left" {
			t.Errorf("%s a week from now, and asked again: %+v", what, limits)
		}
	}
}

// Amp can answer and leave a process that holds its output open, such as one that updates it.
func TestAnAnswerCountsWhateverAmpLeavesBehind(t *testing.T) {
	run, _ := fakeAmp(t)
	run("sleep 5 &\n" + recorded(t, "usage.txt"))
	if err := RefreshLimits(t.Context()); err != nil {
		t.Error(err)
	}
	if limits := ReadLimits(time.Hour); limits.Balance != "$17.46 of credit left" {
		t.Errorf("limits are %+v", limits)
	}
}

// What Amp writes is held in memory, so what follows the first MiB of it is not.
func TestAmpThatWritesWithoutEnd(t *testing.T) {
	const flood = "head -c 3000000 /dev/zero"
	for script, known := range map[string]bool{flood + "\necho\n": false, flood + " >&2\n": true} {
		run, _ := fakeAmp(t)
		run(script + recorded(t, "usage.txt"))
		if err := RefreshLimits(t.Context()); (err == nil) != known || ReadLimits(time.Hour).Known() != known {
			t.Errorf("after %q: %+v, %v", script, ReadLimits(time.Hour), err)
		}
	}
}

// A balance that cannot be written is shown by the board that asked for it.
func TestABalanceThatCannotBeKeptIsShown(t *testing.T) {
	run, _ := fakeAmp(t)
	run(recorded(t, "usage.txt"))
	file, err := store.File()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Dir(file)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	if RefreshLimits(t.Context()) == nil {
		t.Error("a folder that cannot be written gives no error")
	}
	if limits := ReadLimits(time.Hour); !limits.Known() || time.Since(limits.Looked) > time.Minute {
		t.Fatalf("limits are %+v", limits)
	}
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	store.Unkept.Load().Looked = time.Time{}
	if err := RefreshLimits(t.Context()); err != nil || store.Unkept.Load() != nil {
		t.Errorf("once it can be written: %v, %+v", err, store.Unkept.Load())
	}
}

// A refresh that ends with its board keeps nothing, in the file or in memory, and ends what Amp
// started.
func TestACancelledRefreshKeepsNothing(t *testing.T) {
	for _, mode := range []os.FileMode{0o755, 0o555} {
		run, got := fakeAmp(t)
		child := filepath.Join(t.TempDir(), "child")
		run("sleep 20 &\necho $! > '" + child + "'\nwait\n")
		if err := store.Keep(usage.Limits{Balance: "$1 of credit left", Looked: time.Now().Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
		file, err := store.File()
		if err != nil {
			t.Fatal(err)
		}
		before, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(file), 0o755) })
		if err := os.Chmod(filepath.Dir(file), mode); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan error, 1)
		go func() { ended <- RefreshLimits(ctx) }()
		pid := 0
		for start := time.Now(); pid == 0 && time.Since(start) < 10*time.Second; time.Sleep(5 * time.Millisecond) {
			text, _ := os.ReadFile(child)
			pid, _ = strconv.Atoi(strings.TrimSpace(string(text)))
		}
		cancel()
		select {
		case err := <-ended:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("the error is %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("it goes on")
		}
		for start := time.Now(); pid == 0 || syscall.Kill(pid, 0) == nil; time.Sleep(5 * time.Millisecond) {
			if time.Since(start) > 3*time.Second {
				t.Fatalf("what it started is still there, called with %q", got())
			}
		}
		if after, err := os.ReadFile(file); err != nil || string(after) != string(before) {
			t.Errorf("it kept %s, %v", after, err)
		}
		if store.Unkept.Load() != nil {
			t.Errorf("it holds %+v", store.Unkept.Load())
			store.Unkept.Store(nil)
		}
	}
}
