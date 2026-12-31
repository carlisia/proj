package copilot

import (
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

	"github.com/carlisia/rex-proj/internal/usage"
)

// framed is a message as Copilot writes it.
func framed(message string) string {
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(message), message)
}

// recorded is what the real command answered.
func recorded(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "quota.json"))
	if err != nil {
		t.Fatal(err)
	}
	return framed(`{"jsonrpc":"2.0","id":1,"result":` + strings.TrimSpace(string(text)) + `}`)
}

// fakeCopilot gives the test a home of its own and a copilot command there. It reads a request, answers
// with this text, and goes on whatever becomes of its input, until it is ended. Its folder gets its
// arguments, the request, its process ID, and a list of what was in the folder for its log.
func fakeCopilot(t *testing.T, answer string) (folder string) {
	t.Helper()
	folder = t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("PATH", folder+":/usr/bin:/bin")
	script := `#!/usr/bin/perl
use strict;
my $folder = '` + folder + `';
sub note { open(my $f, '>', "$folder/$_[0]") or die; print $f $_[1]; close $f; }
note('pid', $$);
note('args', join("\n", @ARGV));
note('logs', -d $ARGV[-1] ? join(' ', 'there', glob("$ARGV[-1]/*")) : 'missing');
open(my $log, '>', "$ARGV[-1]/process.log"); print $log 'x'; close $log;
$/ = "\r\n\r\n";
my ($length) = <STDIN> =~ /Content-Length: (\d+)/;
read(STDIN, my $request, $length);
note('request', $request);
open(my $f, '<', "$folder/answer") or die;
local $/; $| = 1;
print <$f>;
sleep 60;
`
	for name, text := range map[string]string{"copilot": script, "answer": answer} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

func noted(t *testing.T, folder, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestLimitsOfARecordedAnswer(t *testing.T) {
	folder := fakeCopilot(t, recorded(t))
	start := time.Now()
	if err := RefreshLimits(t.Context()); err != nil {
		t.Fatal(err)
	}
	// It is not waited for once it has answered, and neither are the 30 seconds that it could have.
	if took := time.Since(start); took > 15*time.Second {
		t.Errorf("it took %s", took)
	}
	if pid, err := strconv.Atoi(noted(t, folder, "pid")); err != nil || !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		t.Errorf("process %d is still there, %v", pid, err)
	}
	limits := ReadLimits(time.Hour)
	want := []usage.Limit{
		{Name: "Chat", Used: 0, Resets: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Name: "Completions", Used: 0},
	}
	if !reflect.DeepEqual(limits.Each, want) || limits.Balance != "" || limits.Unknown != "" {
		t.Errorf("limits are %+v", limits)
	}
	if got := noted(t, folder, "request"); got != `{"jsonrpc":"2.0","id":1,"method":"account.getQuota","params":{}}` {
		t.Errorf("it was asked %s", got)
	}
	args := strings.Split(noted(t, folder, "args"), "\n")
	logs := args[len(args)-1]
	if strings.Join(args[:len(args)-1], " ") != "--headless --stdio --no-auto-update --log-dir" || !filepath.IsAbs(logs) {
		t.Errorf("called with %q", args)
	}
	if got := noted(t, folder, "logs"); got != "there" {
		t.Errorf("the folder for its log was %q, want it there and empty", got)
	}
	if _, err := os.Stat(logs); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder for its log is still there: %v", err)
	}
}

func TestWhatComesBeforeTheAnswer(t *testing.T) {
	for what, before := range map[string]string{
		"a notification":        framed(`{"jsonrpc":"2.0","method":"session.event","params":{"id":1}}`),
		"a request of its own":  framed(`{"jsonrpc":"2.0","id":1,"method":"permission.request","params":{}}`),
		"another answer":        framed(`{"jsonrpc":"2.0","id":7,"result":{}}`),
		"another header":        "Content-Type: application/json\r\n",
		"a line that is no one": "a warning\n\n",
	} {
		fakeCopilot(t, before+recorded(t))
		if err := RefreshLimits(t.Context()); err != nil || len(ReadLimits(time.Hour).Each) != 2 {
			t.Errorf("after %s: %+v, %v", what, ReadLimits(time.Hour), err)
		}
	}
}

func TestReasonWhenThereAreNoLimits(t *testing.T) {
	answer := `{"jsonrpc":"2.0","id":1,"result":{}}`
	refused := func(message string) string {
		return framed(`{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"` + message + `"}}`)
	}
	for _, tt := range []struct{ what, answer, want string }{
		{"signed out", refused("Request account.getQuota failed with message: Not authenticated. Please authenticate first."), "signed out"},
		{"another refusal", refused("Request account.getQuota failed with message: 503"), "Copilot gave an error"},
		{"a version without the request", refused("Unhandled method account.getQuota"), "Copilot gave an error"},
		{"another answer", framed(answer), "answer not understood"},
		{"another form", framed(`{"id":1,"result":{"quotaSnapshots":[]}}`), "answer not understood"},
		{"a length that is too short", "Content-Length: 5\r\n\r\n" + answer, "answer not understood"},
		{"a huge length", "Content-Length: 99999999999\r\n\r\n" + answer, "answer not understood"},
		{"a length beyond any number", "Content-Length: 99999999999999999999999\r\n\r\n" + answer, "answer not understood"},
		{"a length below zero", "Content-Length: -1\r\n\r\n" + answer, "answer not understood"},
		{"no number", "Content-Length: ten\r\n\r\n" + answer, "answer not understood"},
	} {
		t.Run(tt.what, func(t *testing.T) {
			fakeCopilot(t, tt.answer)
			start := time.Now()
			if err := RefreshLimits(t.Context()); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the error is %v", err)
			}
			if limits := ReadLimits(time.Hour); limits.Known() || limits.Unknown != tt.want || time.Since(start) > 15*time.Second {
				t.Errorf("limits are %+v after %s, want the reason %q", limits, time.Since(start), tt.want)
			}
		})
	}
}

// A length that is too long has the reader wait for the rest, which ends with the command. One that only
// offers to install the real one asks on its output, and gives up at an answer that it does not know.
func TestACommandThatEndsWithoutAnAnswer(t *testing.T) {
	for what, script := range map[string]string{
		"a length that is too long": `printf 'Content-Length: 999\r\n\r\n{"id":1,"result":{}}'`,
		"an offer to install it":    "printf 'Cannot find GitHub Copilot CLI\nInstall it? [y/N] '\nread -r answer\n[ \"$answer\" = y ] && echo installed > \"$HOME/installed\"\nexit 1",
	} {
		folder := fakeCopilot(t, "")
		if err := os.WriteFile(filepath.Join(folder, "copilot"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := RefreshLimits(t.Context()); err == nil || ReadLimits(time.Hour).Unknown != "no answer" {
			t.Errorf("%s: %+v, %v", what, ReadLimits(time.Hour), err)
		}
		if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "installed")); err == nil {
			t.Errorf("%s: it was told to", what)
		}
	}
}

func TestParse(t *testing.T) {
	const none = `{"hasQuota":false,"remainingPercentage":0}`
	const open = `{"hasQuota":true,"isUnlimitedEntitlement":true,"remainingPercentage":100}`
	for _, tt := range []struct {
		what, quotas string
		want         []usage.Limit
		balance      string
	}{
		{"every kind, in one order", `{"zero_day":{"hasQuota":true,"remainingPercentage":0},"premium_interactions":{"hasQuota":true,"remainingPercentage":57.5,"resetDate":"2027-02-01T00:00:00.000Z"},
			"completions":{"hasQuota":true,"remainingPercentage":-3},"chat":{"hasQuota":true,"remainingPercentage":120}}`,
			[]usage.Limit{{Name: "Chat"}, {Name: "Completions", Used: 100}, {Name: "Premium requests", Used: 42, Resets: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)}, {Name: "Zero day", Used: 100}}, ""},
		{"one that has a limit", `{"chat":` + open + `,"completions":` + none + `,"premium_interactions":{"hasQuota":true,"remainingPercentage":10}}`,
			[]usage.Limit{{Name: "Premium requests", Used: 90}}, ""},
		{"a reset that is no date", `{"chat":{"hasQuota":true,"remainingPercentage":10,"resetDate":"soon"}}`, []usage.Limit{{Name: "Chat", Used: 90}}, ""},
		{"requests that are used up, beside kinds without a limit", `{"chat":` + open + `,"completions":` + open + `,
			"premium_interactions":{"hasQuota":false,"entitlementRequests":1200,"usedRequests":1200,"remainingPercentage":0,"resetDate":"2027-02-01T00:00:00.000Z"}}`,
			[]usage.Limit{{Name: "Premium requests", Used: 100, Resets: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)}}, ""},
		{"a version that does not say hasQuota", `{"chat":{"entitlementRequests":200,"remainingPercentage":40},"premium_interactions":{"entitlementRequests":0,"remainingPercentage":0}}`,
			[]usage.Limit{{Name: "Chat", Used: 60}}, ""},
		{"no share", `{"chat":{"hasQuota":true}}`, nil, ""},
		{"all without a limit", `{"chat":` + open + `,"completions":` + open + `}`, nil, "unlimited requests"},
		{"no quota", `{"chat":` + none + `}`, nil, ""},
		{"no kind", `{}`, nil, ""},
	} {
		for range 5 { // a map has another order each time
			got, err := parse([]byte(`{"quotaSnapshots":` + tt.quotas + `}`))
			if err != nil || !reflect.DeepEqual(got.Each, tt.want) || got.Balance != tt.balance {
				t.Fatalf("%s:\n got %+v, %v\nwant %+v, %q", tt.what, got, err, tt.want, tt.balance)
			}
		}
	}
}
