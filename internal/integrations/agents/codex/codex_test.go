package codex

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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
	} {
		t.Run(tt.what, func(t *testing.T) {
			run, _ := fakeCodex(t)
			run(tt.script)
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
	at := time.Unix(1799816547, 0)
	for _, tt := range []struct {
		what, answer string
		want         []usage.Limit
		balance      string
	}{
		{"two windows, and a model with its own", `{
			"rateLimits":{"limitId":"codex","primary":{"usedPercent":42,"windowDurationMins":300,"resetsAt":1799816547},
				"secondary":{"usedPercent":101,"windowDurationMins":10080,"resetsAt":1799816547},
				"credits":{"hasCredits":true,"unlimited":false,"balance":"12.75"}},
			"rateLimitsByLimitId":{
				"spark":{"limitId":"spark","limitName":"Spark","primary":{"usedPercent":-1,"windowDurationMins":90,"resetsAt":null},
					"secondary":{"usedPercent":7.9,"windowDurationMins":10080}},
				"codex":{"limitId":"codex","primary":{"usedPercent":42,"windowDurationMins":300,"resetsAt":1799816547}}}}`,
			[]usage.Limit{
				{Name: "5h", Used: 42, Resets: at, Window: 5 * time.Hour},
				{Name: "All models", Used: 100, Resets: at, Window: 7 * 24 * time.Hour},
				{Name: "Spark 90m", Used: 0, Window: 90 * time.Minute},
				{Name: "Spark", Used: 7, Window: 7 * 24 * time.Hour},
			}, "credits left: 12"},
		{"a window of no known length", `{"rateLimits":{"primary":{"usedPercent":3}}}`,
			[]usage.Limit{{Name: "All models", Used: 3}}, ""},
		{"credits without end", `{"rateLimits":{"credits":{"hasCredits":true,"unlimited":true}}}`, nil, "unlimited credits"},
		{"nothing", `{"rateLimits":{"primary":null,"credits":null}}`, nil, ""},
		{"a spend cap that is reached, beside a window that looks free", `{"rateLimits":{"primary":{"usedPercent":3},
			"individualLimit":{"limit":"50","used":"50","remainingPercent":0},"spendControlReached":true,
			"rateLimitReachedType":"workspace_member_usage_limit_reached"}}`,
			[]usage.Limit{{Name: "All models", Used: 3}, {Name: "Spend cap", Used: 100}}, ""},
		{"a workspace that is out of credits", `{"rateLimits":{"primary":{"usedPercent":3},
			"credits":{"hasCredits":false,"unlimited":false,"balance":null},"spendControlReached":false,
			"rateLimitReachedType":"workspace_member_credits_depleted"}}`,
			[]usage.Limit{{Name: "All models", Used: 3}}, "credits left: 0"},
	} {
		got, err := parse([]byte(tt.answer))
		if err != nil || !reflect.DeepEqual(got.Each, tt.want) || got.Balance != tt.balance {
			t.Errorf("%s:\n got %+v, %v\nwant %+v, %q", tt.what, got, err, tt.want, tt.balance)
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
