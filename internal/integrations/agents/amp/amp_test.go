package amp

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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
	for _, tt := range []struct{ what, script, want string }{
		{"signed out", recorded(t, "signed-out.txt") + "exit 1\n", "signed out"},
		{"no sign-in", "echo 'Error: You must be logged in to view usage. Run `amp login` first.' >&2; exit 1\n", "signed out"},
		{"a sign-in that has ended", "echo \"Error: Access token expired. Run 'amp login' to refresh.\" >&2; exit 1\n", "signed out"},
		{"offline", recorded(t, "offline.txt") + "exit 1\n", "Amp cannot be reached"},
		{"another error", "echo oops >&2; exit 3\n", "Amp gave an error"},
		{"a line that is not known", "echo 'Workspace credits: $9.10/$10 remaining'\n", "answer not understood"},
	} {
		t.Run(tt.what, func(t *testing.T) {
			run, _ := fakeAmp(t)
			// Amp writes its errors apart from its answers.
			run(strings.Replace(tt.script, "cat <<", "cat >&2 <<", 1))
			if err := RefreshLimits(t.Context()); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the error is %v", err)
			}
			limits := ReadLimits(time.Hour)
			if limits.Known() || limits.Unknown != tt.want || time.Since(limits.Looked) > time.Minute {
				t.Errorf("limits are %+v, want the reason %q", limits, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"Individual credits: $1,234.50 remaining":              "$1,234.50 of credit left",
		"Individual credits: -$0.32 remaining (add credits)":   "-$0.32 of credit left",
		"Signed in as a (b)\nIndividual credits: $0 remaining": "$0 of credit left",
		// As with FORCE_COLOR set.
		"\x1b[1mIndividual credits:\x1b[22m\x1b[2m \x1b[22m\x1b[1m\x1b[32m$17.46\x1b[39m\x1b[22m\x1b[2m remaining\x1b[22m": "$17.46 of credit left",
		"Amp Free: $8.50/$10 remaining":                                 "",
		"Individual credits: 12 remaining":                              "",
		"Signed in as Individual credits: $5 remaining@example.com (x)": "",
		"": "",
	} {
		if got, err := parse([]byte(text)); got.Balance != want || (err == nil) != (want != "") {
			t.Errorf("%q gives %+v, %v, want %q", text, got, err, want)
		}
	}
}
