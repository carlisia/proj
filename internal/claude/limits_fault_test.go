package claude

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// limitsWorld gives the test a home and a config folder of its own, and a claude command that
// runs a script. It returns a function that keeps usage as Claude Code does, one that saves the
// limits of a status line, and one that tells how often the command was called.
func limitsWorld(t *testing.T, script string) (keep func(at time.Time, usage string), save func(at time.Time), called func() int) {
	t.Helper()
	config, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("BIN", bin)
	write := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "claude"), "#!/bin/sh\necho x >> \"$BIN/calls\"\n"+script, 0o755)
	keep = func(at time.Time, usage string) {
		t.Helper()
		write(filepath.Join(config, ".claude.json"), fmt.Sprintf(`{"cachedUsageUtilization":{"fetchedAtMs":%d,"utilization":%s}}`, at.UnixMilli(), usage), 0o644)
	}
	save = func(at time.Time) {
		t.Helper()
		path := filepath.Join(config, "state", "rate-limits.json")
		write(path, `{"seven_day":{"used_percentage":99,"resets_at":1800000000}}`, 0o644)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	return keep, save, func() int {
		out, _ := os.ReadFile(filepath.Join(bin, "calls"))
		return strings.Count(string(out), "x")
	}
}

// used returns the names and shares of limits, such as "5h 7, All models 22".
func used(limits Limits) string {
	var all []string
	for _, l := range limits.Each {
		all = append(all, fmt.Sprintf("%s %d", l.Name, l.Used))
	}
	return strings.Join(all, ", ")
}

// A time that is still to come, as after the clock was set back, tells no age: its limits do not
// pass for new ones, and new ones are asked for.
func TestLimitsOfAClockThatWasAhead(t *testing.T) {
	keep, save, called := limitsWorld(t, "")
	const week22 = `{"seven_day":{"utilization":22}}`
	ahead, hourAgo := time.Now().Add(week), time.Now().Add(-time.Hour)
	keep(ahead, week22)
	if got := ReadLimits(10 * time.Minute); got.Known() || !got.Looked.IsZero() {
		t.Errorf("kept a week from now: %+v", got)
	}
	if err := RefreshLimits(t.Context()); err != nil || called() != 1 {
		t.Errorf("Claude Code was asked %d times, want once: %v", called(), err)
	}
	save(hourAgo)
	if got := ReadLimits(10 * time.Minute); used(got) != "All models 99" {
		t.Errorf("with saved ones of a known age: %+v", got)
	}
	keep(hourAgo, week22)
	save(ahead)
	if got := ReadLimits(10 * time.Minute); used(got) != "All models 22" {
		t.Errorf("saved a week from now: %+v", got)
	}
}

// Claude Code can change the form of one limit. That one is left out, and no other.
func TestLimitsWithOneOfAnotherForm(t *testing.T) {
	keep, _, _ := limitsWorld(t, "")
	const good = `{"five_hour":{"utilization":7,"resets_at":"2027-01-15T08:00:00Z"},"seven_day":{"utilization":22},
		"limits":[{"group":"weekly","percent":33,"resets_at":"2027-01-15T08:00:00Z","scope":{"model":{"display_name":"Fable"}}}]}`
	for _, tt := range []struct{ what, was, is, want string }{
		{"none", "", "", "5h 7, All models 22, Fable 33"},
		{"a share in words", `"percent":33`, `"percent":"33"`, "5h 7, All models 22"},
		{"a share in words of the first", `"utilization":7`, `"utilization":"7"`, "All models 22, Fable 33"},
		{"a window that is a list", `{"utilization":22}`, `[22]`, "5h 7, Fable 33"},
		{"a reset that is no time", `"percent":33,"resets_at":"2027-01-15T08:00:00Z"`, `"percent":33,"resets_at":"soon"`, "5h 7, All models 22, Fable 33"},
		{"a reset in seconds", `"percent":33,"resets_at":"2027-01-15T08:00:00Z"`, `"percent":33,"resets_at":1800000000`, "5h 7, All models 22, Fable 33"},
	} {
		keep(time.Now(), strings.Replace(good, tt.was, tt.is, 1))
		if got := ReadLimits(time.Hour); used(got) != tt.want {
			t.Errorf("%s: limits are %q, want %q", tt.what, used(got), tt.want)
		}
	}
	config, err := ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, ".claude.json"), []byte(`{"cachedUsageUtilization":{"fetchedAtMs":"now","utilization":`+good+`}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ReadLimits(time.Hour); got.Known() {
		t.Errorf("limits of no known age: %+v", got)
	}
}

// What a hung Claude Code started ends with it, and it can finish a file that it is writing.
func TestRefreshLimitsEndsWhatAHungClaudeStarted(t *testing.T) {
	limitsWorld(t, "trap 'echo x > \"$BIN/finished\"; exit' TERM\nsleep 20 &\necho $! > \"$BIN/child\"\nwait\n")
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- RefreshLimits(ctx) }()
	child := 0
	for start := time.Now(); child == 0 && time.Since(start) < 10*time.Second; time.Sleep(5 * time.Millisecond) {
		text, _ := os.ReadFile(filepath.Join(os.Getenv("BIN"), "child"))
		child, _ = strconv.Atoi(strings.TrimSpace(string(text)))
	}
	cancel()
	select {
	case err := <-ended:
		if err == nil {
			t.Error("one that did not end by itself gives no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("BIN"), "finished")); err != nil {
		t.Error("it could not finish:", err)
	}
	for start := time.Now(); child == 0 || syscall.Kill(child, 0) == nil; time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > 3*time.Second {
			t.Fatal("what it started is still there")
		}
	}
}
