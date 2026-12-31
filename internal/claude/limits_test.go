package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReadLimits(t *testing.T) {
	config := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if got := ReadLimits(time.Hour); !reflect.DeepEqual(got, Limits{}) {
		t.Errorf("without a file: %+v", got)
	}
	write := func(text string, at time.Time, path ...string) {
		t.Helper()
		file := filepath.Join(append([]string{config}, path...)...)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
	}
	resets := time.Unix(1_800_000_000, 0)
	now := time.UnixMilli(time.Now().UnixMilli())
	keep := func(at time.Time, usage string) {
		write(fmt.Sprintf(`{"cachedUsageUtilization":{"fetchedAtMs":%d,"utilization":%s}}`, at.UnixMilli(), usage), now, ".claude.json")
	}
	check := func(what string, at time.Time, want ...Limit) {
		t.Helper()
		got := ReadLimits(time.Hour)
		for i := range got.Each {
			got.Each[i].Resets = got.Each[i].Resets.Local()
		}
		if !reflect.DeepEqual(got.Each, want) || len(want) > 0 && !got.At.Equal(at) {
			t.Errorf("%s:\n got %+v\nwant %+v at %v", what, got, want, at)
		}
	}
	date := resets.UTC().Format(time.RFC3339)
	full := `{"five_hour":{"utilization":7.9,"resets_at":"` + date + `"},"seven_day":{"utilization":22,"resets_at":"` + date + `"},"seven_day_opus":null,
		"limits":[{"group":"weekly","percent":22,"resets_at":"` + date + `"},
			{"group":"weekly","percent":27,"resets_at":"` + date + `","scope":{"model":{"display_name":"Fable"}}}]}`
	all := []Limit{
		{Name: "5h", Used: 7, Resets: resets, Window: fiveHours},
		{Name: "All models", Used: 22, Resets: resets, Window: week},
		{Name: "Fable", Used: 27, Resets: resets, Window: week},
	}
	keep(now, full)
	check("all that Claude Code keeps", now, all...)
	keep(now, `{"five_hour":null,"seven_day":null,"limits":null}`)
	check("no limits", now)

	saved := now.Add(-2 * time.Hour).Truncate(time.Second)
	write(`{"five_hour":{"used_percentage":-1,"resets_at":1800000000},"seven_day":{"used_percentage":104,"resets_at":1800000000}}`, saved, "state", "rate-limits.json")
	fallback := []Limit{
		{Name: "5h", Used: 0, Resets: resets, Window: fiveHours},
		{Name: "All models", Used: 100, Resets: resets, Window: week},
	}
	keep(now, full)
	check("new ones and older saved ones", now, all...)
	keep(now.Add(-3*time.Hour), full)
	check("old ones and newer saved ones", saved, fallback...)
	none := time.Time{}.Local()
	noTime := []Limit{{Name: "5h", Used: 9, Resets: none, Window: fiveHours}, {Name: "All models", Used: 8, Resets: none, Window: week}}
	write(`{"five_hour":{"used_percentage":9},"seven_day":{"used_percentage":8,"resets_at":1e12}}`, saved, "state", "rate-limits.json")
	check("saved ones without a reset", saved, noTime...)
	write(`{"five_hour":{"used_percentage":-1,"resets_at":1800000000},"seven_day":{"used_percentage":104,"resets_at":1800000000}}`, saved, "state", "rate-limits.json")
	if got := ReadLimits(time.Hour).Looked; !got.Equal(now.Add(-3 * time.Hour)) {
		t.Errorf("with saved ones, the last look at all limits was at %v", got)
	}
	keep(now.Add(-150*time.Minute), full)
	write(`{"seven_day":{"used_percentage":"41"}}`, saved, "state", "rate-limits.json")
	check("old ones and damaged saved ones", now.Add(-150*time.Minute), all...)
	write(`{"cachedUsageUtilization":{"fetchedAtMs":5,"utilization":[]}}`, now, ".claude.json")
	check("a format that is not known", now)
}

// The real command is replaced by one that notes how it was called.
func TestRefreshLimits(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"$1 $2 [$REX_BLOCK$CLAUDECODE]\" > '" + bin + "/called'\nexit \"$STATUS\"\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("REX_BLOCK", "b1")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("STATUS", "0")
	if err := RefreshLimits(t.Context()); err != nil {
		t.Error(err)
	}
	if got, err := os.ReadFile(filepath.Join(bin, "called")); err != nil || string(got) != "-p /usage []\n" {
		t.Errorf("called with %q, %v", got, err)
	}
	// In a home of its own, no look was a moment ago.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("STATUS", "1")
	if RefreshLimits(t.Context()) == nil {
		t.Error("a command that fails gives no error")
	}
}

// Boards that find the limits old at the same time have Claude Code look at them once.
func TestRefreshLimitsAsksOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	config, bin := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	state, calls := filepath.Join(config, ".claude.json"), filepath.Join(bin, "calls")
	// The command stays until each of the others has had its answer, or this process is gone.
	script := "#!/bin/sh\necho x >> '" + calls + "'\nwhile [ ! -e '" + bin + "/end' ] && kill -0 $PPID 2>/dev/null; do sleep 0.01; done\n" +
		"echo \"{\\\"cachedUsageUtilization\\\":{\\\"fetchedAtMs\\\":$(date +%s)000}}\" > '" + state + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	asked := func() int {
		out, _ := os.ReadFile(calls)
		return strings.Count(string(out), "x")
	}
	first := make(chan error, 1)
	go func() { first <- RefreshLimits(t.Context()) }()
	for start := time.Now(); asked() == 0 && time.Since(start) < 10*time.Second; {
		time.Sleep(5 * time.Millisecond)
	}
	others := make(chan error, 2)
	for range 2 {
		go func() { others <- RefreshLimits(t.Context()) }()
	}
	for range 2 {
		select {
		case err := <-others:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(2 * time.Second):
			t.Error("one asks too, or waits, while another asks")
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "end"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Error(err)
	}
	// One that saw the old limits just before the new ones came does not ask again.
	if err := RefreshLimits(t.Context()); err != nil || asked() != 1 {
		t.Errorf("Claude Code was asked %d times, want once: %v", asked(), err)
	}
	// Once those are old it is asked again.
	if err := os.WriteFile(state, []byte(`{"cachedUsageUtilization":{"fetchedAtMs":5}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RefreshLimits(t.Context()); err != nil || asked() != 2 {
		t.Errorf("with old limits again, Claude Code was asked %d times, want twice: %v", asked(), err)
	}
}
