package amp

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/usage"
)

// recorded returns a script that writes what the real command wrote, without what identifies the
// account.
func recorded(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return "cat <<'END'\n" + string(text) + "END\n"
}

// fakeAmp gives the test a home of its own and an amp command there, which runs a script. It
// returns a function that says what the command was called with.
func fakeAmp(t *testing.T) (run func(script string), got func() string) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	log := filepath.Join(bin, "log")
	run = func(script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "amp"), []byte("#!/bin/sh\necho \"$*\" >> '"+log+"'\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return run, func() string {
		text, _ := os.ReadFile(log)
		return string(text)
	}
}

// age makes what is kept older, both the balance and the last question.
func age(t *testing.T, by time.Duration) {
	t.Helper()
	limits := store.Last()
	limits.At, limits.Looked = limits.At.Add(-by), limits.Looked.Add(-by)
	if err := store.Keep(limits); err != nil {
		t.Fatal(err)
	}
}

func TestBalanceOfARecordedAnswer(t *testing.T) {
	run, got := fakeAmp(t)
	if limits := ReadLimits(time.Hour); !reflect.DeepEqual(limits, usage.Limits{}) {
		t.Errorf("before the first question: %+v", limits)
	}
	run(recorded(t, "usage.txt"))
	if err := RefreshLimits(t.Context()); err != nil {
		t.Fatal(err)
	}
	limits := ReadLimits(time.Hour)
	if limits.Balance != "$17.46 of credit left" || limits.Each != nil || limits.Unknown != "" ||
		time.Since(limits.At) > time.Minute || time.Since(limits.Looked) > time.Minute {
		t.Errorf("limits are %+v", limits)
	}
	if got() != "usage\n" {
		t.Errorf("called with %q", got())
	}
}

func TestReasonWhenThereIsNoBalance(t *testing.T) {
	was := askLimit
	t.Cleanup(func() { askLimit = was })
	for _, tt := range []struct{ what, script, want string }{
		{"signed out", recorded(t, "signed-out.txt") + "exit 1\n", "signed out"},
		{"offline", recorded(t, "offline.txt") + "exit 1\n", "Amp cannot be reached"},
		{"another error", "echo oops >&2; exit 3\n", "Amp gave an error"},
		{"a line that is not known", "echo 'Workspace credits: $9.10/$10 remaining'\n", "answer not understood"},
		{"a command that hangs", "sleep 30\n", "no answer"},
		{"one that leaves a process behind", "perl -e 'setpgrp(0, 0); sleep 12' &\nsleep 30\n", "no answer"},
		{"no command", "", "not installed"},
	} {
		t.Run(tt.what, func(t *testing.T) {
			run, _ := fakeAmp(t)
			// Amp writes its errors apart from its answers.
			run(strings.Replace(tt.script, "cat <<", "cat >&2 <<", 1))
			if tt.script == "" {
				t.Setenv("PATH", t.TempDir())
			}
			askLimit = was
			if strings.Contains(tt.script, "sleep") {
				// Time enough for the command to have started what it starts.
				askLimit = 2 * time.Second
			}
			start := time.Now()
			if err := RefreshLimits(t.Context()); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the error is %v", err)
			}
			if took := time.Since(start); took > 6*time.Second {
				t.Errorf("it took %s", took)
			}
			limits := ReadLimits(time.Hour)
			if limits.Known() || limits.Unknown != tt.want || time.Since(limits.Looked) > time.Minute {
				t.Errorf("limits are %+v, want the reason %q", limits, tt.want)
			}
		})
	}
}

// A provider that stops answering keeps its last balance, with its age, for a day.
func TestLastBalanceIsKeptForADay(t *testing.T) {
	run, _ := fakeAmp(t)
	run(recorded(t, "usage.txt"))
	if err := RefreshLimits(t.Context()); err != nil {
		t.Fatal(err)
	}
	age(t, time.Hour)
	told := store.Last().At
	run("echo 'Error: Invalid or missing API key.' >&2; exit 1\n")
	if RefreshLimits(t.Context()) == nil {
		t.Error("a refusal gives no error")
	}
	limits := ReadLimits(time.Hour)
	if !limits.Known() || limits.Unknown != "signed out" || !limits.At.Equal(told) || time.Since(limits.Looked) > time.Minute {
		t.Errorf("an hour later: %+v", limits)
	}
	age(t, 24*time.Hour)
	if limits = ReadLimits(time.Hour); limits.Known() || limits.Unknown != "signed out" {
		t.Errorf("a day later: %+v", limits)
	}
	run(recorded(t, "usage.txt"))
	if err := RefreshLimits(t.Context()); err != nil || !ReadLimits(time.Hour).Known() || store.Last().Unknown != "" {
		t.Errorf("once it tells again: %+v, %v", store.Last(), err)
	}
	file, err := store.File()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"Balance":"$1","At":5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if limits = ReadLimits(time.Hour); !reflect.DeepEqual(limits, usage.Limits{}) {
		t.Errorf("from a damaged file: %+v", limits)
	}
}

// Boards that find the balance old at the same time ask Amp once.
func TestOneProcessAsks(t *testing.T) {
	run, got := fakeAmp(t)
	run(recorded(t, "usage.txt"))
	turn, err := lock.Try("amp limits")
	if err != nil || turn == nil {
		t.Fatal(turn, err)
	}
	if err := RefreshLimits(t.Context()); err != nil || got() != "" {
		t.Errorf("while another asks: %v, called with %q", err, got())
	}
	turn.Close()
	for range 2 {
		if err := RefreshLimits(t.Context()); err != nil {
			t.Error(err)
		}
	}
	if got() != "usage\n" {
		t.Errorf("called with %q in a row, want once", got())
	}
	age(t, askLimit)
	if err := RefreshLimits(t.Context()); err != nil || got() != "usage\nusage\n" {
		t.Errorf("not asked again later: %v", err)
	}
}

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"Individual credits: $1,234.50 remaining":                       "$1,234.50 of credit left",
		"Individual credits: -$0.32 remaining (add credits)":            "-$0.32 of credit left",
		"Signed in as a (b)\nIndividual credits: $0 remaining":          "$0 of credit left",
		"Amp Free: $8.50/$10 remaining":                                 "",
		"Individual credits: 12 remaining":                              "",
		"Signed in as Individual credits: $5 remaining@example.com (x)": "",
		"": "",
	} {
		if got, err := parse(text); got.Balance != want || (err == nil) != (want != "") {
			t.Errorf("%q gives %+v, %v, want %q", text, got, err, want)
		}
	}
}
