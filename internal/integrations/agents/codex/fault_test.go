package codex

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

// ofBefore keeps limits that were given, and last asked for, this long ago.
func ofBefore(t *testing.T, at, looked time.Duration, used int) {
	t.Helper()
	now := time.Now()
	limits := usage.Limits{At: now.Add(-at), Looked: now.Add(-looked), Each: []usage.Limit{{Name: "All models", Used: used}}}
	if err := store.Keep(limits); err != nil {
		t.Fatal(err)
	}
}

// An answer that names no limit is no reason to drop those of before.
func TestAnAnswerWithoutLimitsKeepsTheLastOnes(t *testing.T) {
	run, _ := fakeCodex(t)
	ofBefore(t, time.Hour, time.Hour, 7)
	run(talk(`{"id":0,"result":{}}` + "\n" + `{"id":1,"result":{"rateLimits":{"primary":null,"credits":null}}}`))
	if err := RefreshLimits(t.Context()); err != nil {
		t.Error(err)
	}
	limits := ReadLimits(time.Hour)
	if len(limits.Each) != 1 || limits.Unknown != "Codex names no limit" || time.Since(limits.At) < time.Hour || time.Since(limits.Looked) > time.Minute {
		t.Errorf("an hour later: %+v", limits)
	}
	age(t, 24*time.Hour)
	if limits = ReadLimits(time.Hour); limits.Known() || limits.Unknown != "Codex names no limit" {
		t.Errorf("a day later: %+v", limits)
	}
}

// A time that is still to come, as after the clock was set back, gives no age: its limits do not
// pass for new ones, and new ones are asked for.
func TestLimitsOfAClockThatWasAhead(t *testing.T) {
	const week = 7 * 24 * time.Hour
	for what, at := range map[string]time.Duration{"told": -week, "only asked": time.Hour} {
		run, _ := fakeCodex(t)
		run(talk(recorded(t, "limits.jsonl")))
		ofBefore(t, at, -week, 7)
		if limits := ReadLimits(time.Hour); limits.Known() != (at > 0) || !limits.Looked.IsZero() {
			t.Errorf("%s a week from now: %+v", what, limits)
		}
		if err := RefreshLimits(t.Context()); err != nil {
			t.Error(err)
		}
		if limits := ReadLimits(time.Hour); len(limits.Each) != 1 || limits.Each[0].Used != 9 {
			t.Errorf("%s a week from now, and asked again: %+v", what, limits)
		}
	}
}

// A reset that is no date, such as one in milliseconds, is not known, and the limit still is.
func TestAResetThatIsNoDate(t *testing.T) {
	run, _ := fakeCodex(t)
	run(talk(`{"id":0,"result":{}}` + "\n" + `{"id":1,"result":{"rateLimits":{"primary":{"usedPercent":44,"windowDurationMins":10080,"resetsAt":1799816547000}}}}`))
	if err := RefreshLimits(t.Context()); err != nil {
		t.Error(err)
	}
	limits := ReadLimits(time.Hour)
	if len(limits.Each) != 1 || limits.Each[0].Used != 44 || !limits.Each[0].Resets.IsZero() {
		t.Errorf("limits are %+v", limits)
	}
}

// The board draws a share as a part of a bar, so one that cannot be must not reach it.
func TestAKeptShareIsAPercentage(t *testing.T) {
	fakeCodex(t)
	for used, want := range map[int]int{500: 100, -500: 0} {
		ofBefore(t, time.Minute, time.Minute, used)
		if limits := ReadLimits(time.Hour); len(limits.Each) != 1 || limits.Each[0].Used != want {
			t.Errorf("a kept share of %d: %+v, want %d", used, limits, want)
		}
	}
}

// Limits that cannot be written are shown by the board that asked for them.
func TestLimitsThatCannotBeKeptAreShown(t *testing.T) {
	run, _ := fakeCodex(t)
	run(talk(recorded(t, "limits.jsonl")))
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
	if limits := ReadLimits(time.Hour); len(limits.Each) != 1 || time.Since(limits.Looked) > time.Minute {
		t.Fatalf("limits are %+v", limits)
	}
	// Once the folder can be written the file counts again.
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	store.Unkept.Load().Looked = time.Time{}
	if err := RefreshLimits(t.Context()); err != nil || store.Unkept.Load() != nil {
		t.Errorf("once it can be written: %v, %+v", err, store.Unkept.Load())
	}
}

// A refresh that ends with its board keeps nothing, in the file or in memory, and ends what Codex
// started.
func TestACancelledRefreshKeepsNothing(t *testing.T) {
	for _, mode := range []os.FileMode{0o755, 0o555} {
		run, got := fakeCodex(t)
		child := filepath.Join(t.TempDir(), "child")
		run("sleep 20 &\necho $! > '" + child + "'\nwait\n")
		ofBefore(t, time.Hour, time.Hour, 7)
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
