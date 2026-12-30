package codex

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

const month = 30 * 24 * time.Hour

// recorded has what the real command answered, without what identifies the account.
func recorded(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// fakeCodex gives the test a home of its own and a codex command there, which runs a script. It
// returns a function that says what the command was called with and got on its input.
func fakeCodex(t *testing.T) (run func(script string), got func() string) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	log := filepath.Join(bin, "log")
	run = func(script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\nLOG='"+log+"'\necho \"$*\" >> \"$LOG\"\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return run, func() string {
		text, _ := os.ReadFile(log)
		return string(text)
	}
}

// talk is a script that answers as the app server does: the handshake with all lines of a
// conversation but the last, and the question with that one.
func talk(conversation string) string {
	lines := strings.SplitAfter(strings.TrimSpace(conversation), "\n")
	last := len(lines) - 1
	return "hear() { read -r line && echo \"$line\" >> \"$LOG\"; }\n" +
		"hear\ncat <<'END'\n" + strings.Join(lines[:last], "") + "END\n" +
		"hear; hear\ncat <<'END'\n" + lines[last] + "\nEND\n" +
		"while read -r line; do :; done\n"
}

// age makes what is kept older, both the limits and the last question.
func age(t *testing.T, by time.Duration) {
	t.Helper()
	limits := store.Last()
	limits.At, limits.Looked = limits.At.Add(-by), limits.Looked.Add(-by)
	if err := store.Keep(limits); err != nil {
		t.Fatal(err)
	}
}

func TestLimitsOfARecordedAnswer(t *testing.T) {
	run, got := fakeCodex(t)
	if limits := ReadLimits(time.Hour); !reflect.DeepEqual(limits, usage.Limits{}) {
		t.Errorf("before the first question: %+v", limits)
	}
	run(talk(recorded(t, "limits.jsonl")))
	if err := RefreshLimits(t.Context()); err != nil {
		t.Fatal(err)
	}
	limits := ReadLimits(time.Hour)
	want := usage.Limit{Name: "All models", Used: 9, Resets: time.Unix(1799816547, 0), Window: month}
	if len(limits.Each) != 1 || !limits.Each[0].Resets.Equal(want.Resets) {
		t.Fatalf("limits are %+v", limits)
	}
	limits.Each[0].Resets = want.Resets
	if limits.Each[0] != want || limits.Balance != "" || limits.Unknown != "" ||
		time.Since(limits.At) > time.Minute || time.Since(limits.Looked) > time.Minute {
		t.Errorf("limits are %+v", limits)
	}
	asked := got()
	for _, part := range []string{"app-server\n", `"method":"initialize"`, `"method":"initialized"`, `"method":"account/rateLimits/read"`} {
		_, after, found := strings.Cut(asked, part)
		if !found {
			t.Fatalf("%s is missing, or out of order, in\n%s", part, got())
		}
		asked = after
	}
}

func TestReasonWhenThereAreNoLimits(t *testing.T) {
	was := askLimit
	t.Cleanup(func() { askLimit = was })
	handshake := `{"id":0,"result":{}}` + "\n"
	for _, tt := range []struct{ what, script, want string }{
		{"signed out", talk(recorded(t, "signed-out.jsonl")), "signed out"},
		{"an API key", talk(handshake + `{"id":1,"error":{"message":"chatgpt authentication required to read rate limits"}}`), "signed in without a ChatGPT plan"},
		{"another refusal", talk(handshake + `{"id":1,"error":{"message":"failed to fetch codex rate limits: 503"}}`), "Codex gave an error"},
		{"a handshake refused", talk(`{"id":0,"error":{"message":"no"}}` + "\n{}"), "Codex gave an error"},
		{"no JSON", talk(handshake + "oops"), "answer not understood"},
		{"another form", talk(handshake + `{"id":1,"result":{"rateLimits":[]}}`), "answer not understood"},
		{"another answer", talk(handshake + `{"id":1,"result":{}}`), "answer not understood"},
		{"a command that does not know app-server", "echo 'unrecognized subcommand' >&2; exit 2\n", "no answer"},
		{"a command that hangs", "sleep 30\n", "no answer"},
		{"one that leaves a process behind", "perl -e 'setpgrp(0, 0); sleep 12' &\nsleep 30\n", "no answer"},
		{"no command", "", "not installed"},
	} {
		t.Run(tt.what, func(t *testing.T) {
			run, _ := fakeCodex(t)
			run(tt.script)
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

// A provider that stops answering keeps its last limits, with their age, for a day.
func TestLastLimitsAreKeptForADay(t *testing.T) {
	run, _ := fakeCodex(t)
	run(talk(recorded(t, "limits.jsonl")))
	if err := RefreshLimits(t.Context()); err != nil {
		t.Fatal(err)
	}
	age(t, time.Hour)
	told := store.Last().At
	run(talk(recorded(t, "signed-out.jsonl")))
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
	run(talk(recorded(t, "limits.jsonl")))
	if err := RefreshLimits(t.Context()); err != nil || !ReadLimits(time.Hour).Known() || store.Last().Unknown != "" {
		t.Errorf("once it tells again: %+v, %v", store.Last(), err)
	}
	file, err := store.File()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"Each":[{"Used":9}],"At":5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if limits = ReadLimits(time.Hour); !reflect.DeepEqual(limits, usage.Limits{}) {
		t.Errorf("from a damaged file: %+v", limits)
	}
}

// Boards that find the limits old at the same time ask Codex once.
func TestOneProcessAsks(t *testing.T) {
	run, got := fakeCodex(t)
	run(talk(recorded(t, "limits.jsonl")))
	turn, err := lock.Try("codex limits")
	if err != nil || turn == nil {
		t.Fatal(turn, err)
	}
	if err := RefreshLimits(t.Context()); err != nil || got() != "" {
		t.Errorf("while another asks: %v, asked %q", err, got())
	}
	turn.Close()
	for range 2 {
		if err := RefreshLimits(t.Context()); err != nil {
			t.Error(err)
		}
	}
	if n := strings.Count(got(), "app-server"); n != 1 {
		t.Errorf("asked %d times in a row, want once", n)
	}
	age(t, askLimit)
	if err := RefreshLimits(t.Context()); err != nil || strings.Count(got(), "app-server") != 2 {
		t.Errorf("not asked again later: %v", err)
	}
}

func TestParse(t *testing.T) {
	at := time.Unix(1799816547, 0)
	for _, tt := range []struct {
		what, answer     string
		want             []usage.Limit
		balance, unknown string
	}{
		{"two windows, and a model with its own", `{
			"rateLimits":{"limitId":"codex","primary":{"usedPercent":42,"windowDurationMins":300,"resetsAt":1799816547},
				"secondary":{"usedPercent":101,"windowDurationMins":10080,"resetsAt":1799816547},
				"credits":{"hasCredits":true,"unlimited":false,"balance":"12.75"}},
			"rateLimitsByLimitId":{
				"spark":{"limitId":"spark","limitName":"Spark\u001b","primary":{"usedPercent":-1,"windowDurationMins":90,"resetsAt":null},
					"secondary":{"usedPercent":7.9,"windowDurationMins":10080}},
				"codex":{"limitId":"codex","primary":{"usedPercent":42,"windowDurationMins":300,"resetsAt":1799816547}}}}`,
			[]usage.Limit{
				{Name: "5h", Used: 42, Resets: at, Window: 5 * time.Hour},
				{Name: "All models", Used: 100, Resets: at, Window: 7 * 24 * time.Hour},
				{Name: "Spark 90m", Used: 0, Window: 90 * time.Minute},
				{Name: "Spark", Used: 7, Window: 7 * 24 * time.Hour},
			}, "credits left: 12", ""},
		{"a window of no known length", `{"rateLimits":{"primary":{"usedPercent":3}}}`,
			[]usage.Limit{{Name: "All models", Used: 3}}, "", ""},
		{"credits without end", `{"rateLimits":{"credits":{"hasCredits":true,"unlimited":true}}}`, nil, "unlimited credits", ""},
		{"nothing", `{"rateLimits":{"primary":null,"credits":null}}`, nil, "", "Codex names no limit"},
	} {
		got, err := parse([]byte(tt.answer))
		if err != nil || !reflect.DeepEqual(got.Each, tt.want) || got.Balance != tt.balance || got.Unknown != tt.unknown || got.At.IsZero() {
			t.Errorf("%s:\n got %+v, %v\nwant %+v, %q, %q", tt.what, got, err, tt.want, tt.balance, tt.unknown)
		}
	}
}
