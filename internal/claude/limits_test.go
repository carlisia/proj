package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestReadLimits(t *testing.T) {
	config := t.TempDir()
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
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"$1 $2 [$REX_BLOCK$CLAUDECODE]\" > '" + bin + "/called'\nexit \"$STATUS\"\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("REX_BLOCK", "b1")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("STATUS", "0")
	if err := RefreshLimits(); err != nil {
		t.Error(err)
	}
	if got, err := os.ReadFile(filepath.Join(bin, "called")); err != nil || string(got) != "-p /usage []\n" {
		t.Errorf("called with %q, %v", got, err)
	}
	t.Setenv("STATUS", "1")
	if RefreshLimits() == nil {
		t.Error("a command that fails gives no error")
	}
}
