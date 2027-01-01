package claude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
)

// limitsWorld gives the test a home and a config folder of its own, and a claude command that
// runs a script. It returns a function that keeps usage as Claude Code does, one that saves the
// limits of a status line, and one that says how often the command was called.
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

// A time that is still to come, as after the clock was set back, gives no age: its limits do not
// pass for new ones, and new ones are asked for.
func TestLimitsOfAClockThatWasAhead(t *testing.T) {
	keep, save, called := limitsWorld(t, "")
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
	// The command has all of its limit to start in, on a computer that is busy.
	for ; child == 0 && len(ended) == 0; time.Sleep(5 * time.Millisecond) {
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

// failure is the file where a failed look is kept, in the cache folder of the test.
func failure(t *testing.T) string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(cache, "proj")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	store, _ := limitsFiles()
	return filepath.Join(folder, store.Name+".json")
}

// failedAt keeps a look that failed at a time, as another board does.
func failedAt(t *testing.T, at time.Time, reason string) (text string) {
	t.Helper()
	text = fmt.Sprintf(`{"Unknown":%q,"Looked":%q}`, reason, at.Format(time.RFC3339Nano))
	if err := os.WriteFile(failure(t), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return text
}

const (
	week22   = `{"seven_day":{"utilization":22}}`
	reset22  = `{"seven_day":{"utilization":22,"resets_at":"2026-01-01T00:00:00Z"}}`
	noLimits = `{"five_hour":null,"seven_day":null,"limits":null}`

	// lookWell is a script that keeps new limits as Claude Code does.
	lookWell = `printf '{"cachedUsageUtilization":{"fetchedAtMs":%s000,"utilization":{"seven_day":{"utilization":44}}}}' $(date +%s) > "$CLAUDE_CONFIG_DIR/.claude.json"` + "\n"
)

// refreshHung returns a RefreshLimits that gives Claude Code little time, for one that hangs. On a
// busy computer that can end before Claude Code has come as far as it does, which hung reports.
// It is asked again then, with more time.
func refreshHung(t *testing.T, hung func() bool) func(context.Context) error {
	return func(ctx context.Context) error {
		t.Helper()
		was := refreshLimit
		defer func() { refreshLimit = was }()
		refreshLimit = 2 * time.Second
		err := RefreshLimits(ctx)
		for !hung() && refreshLimit < time.Minute {
			if err := os.Remove(failure(t)); err != nil {
				t.Fatal(err)
			}
			refreshLimit *= 2
			err = RefreshLimits(ctx)
		}
		return err
	}
}

// A look that fails leaves the limits of before with their age, and gives the reason beside them.
// The next process does not ask again at once.
func TestAFailedLookKeepsItsReason(t *testing.T) {
	for _, tt := range []struct {
		what, script, want string
		fails              bool
	}{
		{"signed out", "echo 'Not logged in · Please run /login'; exit 1\n", "signed out", true},
		{"signed out, and it ends well", "echo 'Not logged in · Please run /login'\n", "signed out", false},
		{"a sign-in that ended", "echo 'Failed to authenticate: OAuth session expired and could not be refreshed'; exit 1\n", "signed out", true},
		{"a sign-in that lasted its time", "echo 'Failed to authenticate: this login reached its time limit' >&2; exit 1\n", "signed out", true},
		{"another error", "echo 'API Error: 503' >&2; exit 3\n", "Claude Code gave an error", true},
		{"no new limits", "echo 'Total cost: $0.00'\n", "Claude Code gave no new limits", false},
		{"a command that hangs", "sleep 90\n", "no answer", true},
		{"signed out, and it hangs", "echo 'Not logged in · Please run /login'; sleep 90\n", "signed out", true},
		{"no command", "", "not installed", true},
	} {
		t.Run(tt.what, func(t *testing.T) {
			keep, _, called := limitsWorld(t, tt.script)
			calls := 1
			if tt.script == "" {
				t.Setenv("PATH", t.TempDir())
				calls = 0
			}
			hourAgo := time.UnixMilli(time.Now().Add(-time.Hour).UnixMilli())
			keep(hourAgo, week22)
			refresh := RefreshLimits
			if strings.Contains(tt.script, "sleep") {
				refresh = refreshHung(t, func() bool { return called() > 0 })
			}
			err := refresh(t.Context())
			if (err != nil) != tt.fails {
				t.Errorf("the error is %v", err)
			}
			if got := ReadLimits(10 * time.Minute); used(got) != "All models 22" || got.Unknown != tt.want || !got.At.Equal(hourAgo) || time.Since(got.Looked) > time.Minute {
				t.Errorf("with limits of before: %+v", got)
			}
			for what, usage := range map[string]string{"reset since": reset22, "gone": noLimits} {
				keep(hourAgo, usage)
				if got := ReadLimits(10 * time.Minute); got.Unknown != tt.want || time.Since(got.Looked) > time.Minute {
					t.Errorf("with limits of before that are %s: %+v, want the reason %q", what, got, tt.want)
				}
			}
			if err := RefreshLimits(t.Context()); err != nil || called() != calls {
				t.Errorf("Claude Code was asked %d times, want %d: %v", called(), calls, err)
			}
		})
	}
}

// A look that succeeds clears the reason, whoever looks. A process that Claude Code leaves behind
// does not make it a failure.
func TestALookThatSucceedsClearsTheReason(t *testing.T) {
	for what, script := range map[string]string{"looks well": lookWell, "leaves a process": lookWell + "sleep 5 &\n"} {
		keep, _, called := limitsWorld(t, script)
		hourAgo := time.Now().Add(-time.Hour)
		failedAt(t, hourAgo, "signed out")
		if got := ReadLimits(10 * time.Minute); got.Unknown != "signed out" || !got.Looked.Equal(hourAgo) {
			t.Errorf("kept by another board: %+v", got)
		}
		keep(hourAgo.Add(time.Minute), noLimits)
		if got := ReadLimits(10 * time.Minute); got.Unknown != "" {
			t.Errorf("a session looked since: %+v", got)
		}
		if err := RefreshLimits(t.Context()); err != nil || called() != 1 {
			t.Errorf("%s: Claude Code was asked %d times, want once: %v", what, called(), err)
		}
		if got := ReadLimits(10 * time.Minute); used(got) != "All models 44" || got.Unknown != "" {
			t.Errorf("%s: %+v", what, got)
		}
		if text, err := os.ReadFile(failure(t)); err != nil || strings.Contains(string(text), "signed out") {
			t.Errorf("%s: the file has %s, %v", what, text, err)
		}
	}
}

// A file that is damaged, or from before the clock was set back, is as none.
func TestAFailureThatCannotBeRead(t *testing.T) {
	for _, text := range []string{"", "\x00\x00", `{"Unknown":"signed ou`, `{"Unknown":"signed out","Looked":5}`, `{"Unknown":"signed out"}`, "ahead"} {
		_, _, called := limitsWorld(t, "exit 1\n")
		if text == "ahead" {
			failedAt(t, time.Now().Add(week), "signed out")
		} else if err := os.WriteFile(failure(t), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := ReadLimits(10 * time.Minute); !reflect.DeepEqual(got, Limits{}) {
			t.Errorf("from %q: %+v", text, got)
		}
		if err := RefreshLimits(t.Context()); err == nil || called() != 1 {
			t.Errorf("from %q: Claude Code was asked %d times, want once: %v", text, called(), err)
		}
		if got := ReadLimits(10 * time.Minute); got.Unknown != "Claude Code gave an error" {
			t.Errorf("from %q, and asked again: %+v", text, got)
		}
	}
}

// One folder has signed out. The boards on two others still need their own new limits.
func TestRefreshLimitsPerFolder(t *testing.T) {
	_, _, called := limitsWorld(t, `echo "$CLAUDE_CONFIG_DIR" >> "$BIN/folders"
if [ "$CLAUDE_CONFIG_DIR" = "$OUT" ]; then echo "Not logged in"; exit 1; fi
`+lookWell)
	out := os.Getenv("CLAUDE_CONFIG_DIR")
	t.Setenv("OUT", out)
	if RefreshLimits(t.Context()) == nil {
		t.Fatal("no error when signed out")
	}
	want := out + "\n"
	for _, age := range []time.Duration{6 * time.Minute, 11 * time.Minute} {
		dir := t.TempDir()
		t.Setenv("CLAUDE_CONFIG_DIR", dir)
		at := time.Now().Add(-age).UnixMilli()
		state := fmt.Sprintf(`{"cachedUsageUtilization":{"fetchedAtMs":%d,"utilization":%s}}`, at, week22)
		if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(state), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := ReadLimits(10 * time.Minute); got.Unknown != "" || got.Looked.UnixMilli() != at {
			t.Errorf("limits %s old: %+v", age, got)
		}
		for range 2 {
			if err := RefreshLimits(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if got := ReadLimits(10 * time.Minute); got.Unknown != "" || used(got) != "All models 44" {
			t.Errorf("after asking: %+v", got)
		}
		want += dir + "\n"
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(out, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", link)
	if got := ReadLimits(0); got.Unknown != "signed out" {
		t.Errorf("through the link: %+v", got)
	}
	if err := RefreshLimits(t.Context()); err != nil {
		t.Error(err)
	}
	if got, err := os.ReadFile(filepath.Join(os.Getenv("BIN"), "folders")); err != nil || string(got) != want {
		t.Errorf("asked %d times in %q, want %q: %v", called(), got, want, err)
	}
}

// A board on the default folder can be asking while one on another folder asks.
func TestRefreshLimitsWhileTheDefaultFolderHasItsTurn(t *testing.T) {
	_, _, called := limitsWorld(t, "echo 'Not logged in'\n")
	turn, err := lock.Named("limits")
	if err != nil {
		t.Fatal(err)
	}
	defer turn.Close()
	if err := RefreshLimits(t.Context()); err != nil || called() != 1 {
		t.Errorf("the other folder: asked %d times, %v", called(), err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if err := RefreshLimits(t.Context()); err != nil || called() != 1 {
		t.Errorf("the default folder: asked %d times, %v", called(), err)
	}
	if got := ReadLimits(0); got.Unknown != "" {
		t.Errorf("the default folder has another's failure: %+v", got)
	}
}

func TestDefaultLimitsKeepTheOldName(t *testing.T) {
	limitsWorld(t, "echo 'Not logged in'\n")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	dir := filepath.Join(os.Getenv("HOME"), ".claude")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := RefreshLimits(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "proj", "claude.json")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, link} {
		t.Setenv("CLAUDE_CONFIG_DIR", path)
		if got := ReadLimits(0); got.Unknown != "signed out" {
			t.Errorf("the default folder at %s: %+v", path, got)
		}
	}
}

// A reason that cannot be written is shown by the board that asked.
func TestAFailureThatCannotBeKeptIsShown(t *testing.T) {
	limitsWorld(t, "[ -e \"$BIN/well\" ] || exit 1\n"+lookWell)
	store, _ := limitsFiles()
	t.Cleanup(func() { store.Unkept.Store(nil) })
	folder := filepath.Dir(failure(t))
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	if RefreshLimits(t.Context()) == nil {
		t.Error("a folder that cannot be written gives no error")
	}
	if got := ReadLimits(10 * time.Minute); got.Unknown != "Claude Code gave an error" || time.Since(got.Looked) > time.Minute {
		t.Fatalf("limits are %+v", got)
	}
	t.Run("another folder", func(t *testing.T) {
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		if got := ReadLimits(0); got.Unknown != "" || !got.Looked.IsZero() {
			t.Errorf("it has the failure of another folder: %+v", got)
		}
	})
	// Once the folder can be written the file counts again.
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("BIN"), "well"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	store.Unkept.Load().Looked = time.Time{}
	if err := RefreshLimits(t.Context()); err != nil || store.Unkept.Load() != nil {
		t.Errorf("once it can be written: %v, %+v", err, store.Unkept.Load())
	}
	if got := ReadLimits(10 * time.Minute); used(got) != "All models 44" || got.Unknown != "" {
		t.Errorf("once it can be written: %+v", got)
	}
}

// A refresh that ends with its board keeps nothing, in the file or in memory.
func TestACancelledRefreshKeepsNothing(t *testing.T) {
	for _, mode := range []os.FileMode{0o755, 0o555} {
		_, _, called := limitsWorld(t, "exec sleep 20\n")
		before := failedAt(t, time.Now().Add(-time.Hour), "signed out")
		if err := os.Chmod(filepath.Dir(failure(t)), mode); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan error, 1)
		go func() { ended <- RefreshLimits(ctx) }()
		for start := time.Now(); called() == 0 && time.Since(start) < 10*time.Second; {
			time.Sleep(5 * time.Millisecond)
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
		if after, err := os.ReadFile(failure(t)); err != nil || string(after) != before {
			t.Errorf("it kept %s, %v", after, err)
		}
		store, _ := limitsFiles()
		if store.Unkept.Load() != nil {
			t.Errorf("it holds %+v", store.Unkept.Load())
			store.Unkept.Store(nil)
		}
	}
}
