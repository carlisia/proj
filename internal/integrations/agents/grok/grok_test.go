package grok

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/usage"
)

// fakeGrok gives the test a home of its own and a grok command there, which notes what it was called
// with and runs a script.
func fakeGrok(t *testing.T, script string) (called func() string) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	log := filepath.Join(bin, "log")
	if err := os.WriteFile(filepath.Join(bin, "grok"), []byte("#!/bin/sh\necho \"$*\" >> '"+log+"'\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return func() string {
		text, _ := os.ReadFile(log)
		return string(text)
	}
}

func TestLimitOfARecordedAnswer(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("testdata", "usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	called := fakeGrok(t, "cat <<'END'\n"+string(text)+"\nEND")
	if err := RefreshLimits(t.Context()); err != nil {
		t.Fatal(err)
	}
	limits := ReadLimits(time.Hour)
	want := []usage.Limit{{Name: "All models", Resets: time.Date(2027, 1, 28, 7, 3, 45, 0, time.UTC)}}
	if !reflect.DeepEqual(limits.Each, want) || limits.Balance != "" || limits.Unknown != "" {
		t.Errorf("limits are %+v", limits)
	}
	if called() != "usage --json\n" {
		t.Errorf("called with %q", called())
	}
}

func TestReasonWhenThereIsNoLimit(t *testing.T) {
	for _, tt := range []struct{ what, script, want string }{
		{"signed out", "echo 'Error: Not signed in. Sign in first.' >&2; exit 1", "signed out"},
		{"another error", "echo oops >&2; exit 2", "Grok gave an error"},
		{"another status", `echo '{"status":"unavailable","usedPercent":3}'`, "Grok gave an error"},
		{"a login without a plan", `echo '{"status":"apiKey"}'`, "Grok names no limit"},
		{"a team that has the limits", `echo '{"status":"managedByTeam"}'`, "Grok names no limit"},
		{"a model endpoint of the user's own", `echo '{"status":"modelEndpoint"}'`, "Grok names no limit"},
		{"a deployment that counts by itself", `echo '{"status":"selfMetered"}'`, "Grok names no limit"},
		{"no billing data", `echo '{"status":"noBillingData"}'`, "Grok names no limit"},
		{"a share that Grok could not read", `echo '{"status":"ok","usedPercent":null,"partialFailure":"usage"}'`, "Grok gave an error"},
		{"no share", `echo '{"status":"ok","plan":"Free"}'`, "Grok names no limit"},
		{"a share that is null", `echo '{"status":"ok","usedPercent":null,"resetsAt":null}'`, "Grok names no limit"},
		{"an answer in part", `printf '{"status":"ok","usedPer'`, "answer not understood"},
		{"a share in words", `echo '{"status":"ok","usedPercent":"3"}'`, "answer not understood"},
		{"JSON of another program", `echo '{"matches":[]}'`, "answer not understood"},
		{"text of another program", "echo 'Usage: grok PATTERN FILE'", "answer not understood"},
	} {
		t.Run(tt.what, func(t *testing.T) {
			fakeGrok(t, tt.script)
			names := strings.Contains(tt.want, "names no limit")
			if err := RefreshLimits(t.Context()); (err == nil) != names {
				t.Errorf("the error is %v", err)
			}
			if limits := ReadLimits(time.Hour); limits.Known() || limits.Unknown != tt.want {
				t.Errorf("limits are %+v, want the reason %q", limits, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	at := time.Date(2027, 1, 28, 7, 3, 45, 0, time.UTC)
	for answer, want := range map[string]usage.Limit{
		`"usedPercent":41.9,"resetsAt":"2027-01-28T07:03:45Z"`:                         {Used: 41, Resets: at},
		`"usedPercent":41.9,"resetsAt":"2027-01-28T07:03:45Z","period":"weekly"`:       {Used: 41, Resets: at, Window: 7 * 24 * time.Hour},
		`"usedPercent":41.9,"resetsAt":"2027-01-28T07:03:45Z","period":"monthly"`:      {Used: 41, Resets: at, Window: 31 * 24 * time.Hour},
		`"usedPercent":140,"resetsAt":null`:                                            {Used: 100},
		`"usedPercent":7,"resetsAt":"soon"`:                                            {Used: 7},
		`"usedPercent":7,"period":{"type":"month"},"partialFailure":{"reason":"some"}`: {Used: 7},
	} {
		want.Name = usage.AllModels
		if got, err := parse([]byte(`{"status":"ok",` + answer + `}`)); err != nil || !reflect.DeepEqual(got.Each, []usage.Limit{want}) {
			t.Errorf("%s gives %+v, %v, want %+v", answer, got, err, want)
		}
	}
}
