package usage

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
)

// madeUp gives the test a home of its own, and a provider whose command runs a script there. One that
// talks is asked on its input. The function got says what the command was called with, and asked.
func madeUp(t *testing.T, talks bool) (c *Command, run func(script string), got func() string) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	c = &Command{
		Name:     "Madeup",
		Args:     []string{"what", "is used"},
		Refusals: []Refusal{{"not signed in", "signed out"}, {"no route", "Madeup cannot be reached"}},
		Parse: func(answer []byte) (Limits, error) {
			var a struct {
				Name string
				Used *float64
				Bad  string
				Left string
			}
			switch err := json.Unmarshal(answer, &a); {
			case err != nil:
				return Limits{}, err
			case a.Bad != "":
				return Limits{}, Refused(a.Bad)
			case a.Used == nil:
				return Limits{Balance: a.Left}, nil
			}
			return Limits{Balance: a.Left, Each: []Limit{{Name: a.Name, Used: Percent(*a.Used)}}}, nil
		},
	}
	if talks {
		c.Talk = func(in io.Writer, out io.Reader) ([]byte, error) {
			if _, err := io.WriteString(in, "used?\n"); err != nil {
				return nil, err
			}
			return Answer(json.NewDecoder(out).Decode, "1")
		}
	}
	log := filepath.Join(bin, "log")
	run = func(script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "madeup"), []byte("#!/bin/sh\nLOG='"+log+"'\necho \"$*\" >> \"$LOG\"\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return c, run, func() string {
		text, _ := os.ReadFile(log)
		return string(text)
	}
}

// says is a script that answers with this JSON, the way that the provider is asked.
func says(talks bool, answer string) string {
	if talks {
		return "read -r line; echo \"$line\" >> \"$LOG\"\necho '{\"id\":1,\"result\":" + answer + "}'\nwhile read -r line; do :; done\n"
	}
	return "echo '" + answer + "'\n"
}

// give has every provider take this long to answer at most, for one that hangs.
func give(t *testing.T, limit time.Duration) {
	was := askLimit
	t.Cleanup(func() { askLimit = was })
	askLimit = limit
}

// age makes what is kept older, both the limits and the last question.
func age(t *testing.T, c *Command, by time.Duration) {
	t.Helper()
	limits := c.kept().Last()
	limits.At, limits.Looked = limits.At.Add(-by), limits.Looked.Add(-by)
	if err := c.kept().Keep(limits); err != nil {
		t.Fatal(err)
	}
}

// ways names the two ways to ask.
var ways = map[string]bool{"prints": false, "talks": true}

func TestAnAnswerIsKept(t *testing.T) {
	for way, talks := range ways {
		c, run, got := madeUp(t, talks)
		if limits := c.Read(time.Hour); !reflect.DeepEqual(limits, Limits{}) {
			t.Errorf("%s: before the first question: %+v", way, limits)
		}
		run("pwd >> \"$LOG\"\n" + says(talks, `{"Name":"Large","Used":9.8,"Left":"$5"}`))
		if err := c.Refresh(t.Context()); err != nil {
			t.Fatal(way, err)
		}
		limits := c.Read(time.Hour)
		if !reflect.DeepEqual(limits.Each, []Limit{{Name: "Large", Used: 9}}) || limits.Balance != "$5" || limits.Unknown != "" ||
			time.Since(limits.At) > time.Minute || time.Since(limits.Looked) > time.Minute {
			t.Errorf("%s: limits are %+v", way, limits)
		}
		neutral, err := filepath.EvalSymlinks(os.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(got(), "\n")
		at, err := filepath.EvalSymlinks(lines[1])
		if lines[0] != "what is used" || err != nil || at != neutral {
			t.Errorf("%s: called with %q in %s, %v", way, lines[0], at, err)
		}
		if file, err := c.kept().File(); err != nil || filepath.Base(file) != "madeup.json" {
			t.Errorf("%s: kept in %s, %v", way, file, err)
		}
	}
}

func TestReasonWhenThereIsNoAnswer(t *testing.T) {
	const (
		silent   = "sleep 30\n"
		stubborn = "trap '' TERM\nwhile :; do sleep 0.1; done\n"
		left     = "perl -e 'setpgrp(0, 0); sleep 12' &\n"
	)
	for _, tt := range []struct {
		what, script string
		prints       string // the reason of one that prints its answer
		talks        string // and of one that is asked on its input, or "" where that is no other case
	}{
		{"silent", silent, "no answer", "no answer"},
		{"one that ignores that it is to end", stubborn, "no answer", "no answer"},
		{"one that leaves a process behind, and hangs", left + silent, "no answer", "no answer"},
		{"an answer in part, and it hangs", `printf '{"id":1,"result":{"Us'` + "\n" + silent, "no answer", "no answer"},
		{"an answer in part, and it ends", `printf '{"id":1,"result":{"Us'` + "\n", "answer not understood", "no answer"},
		{"a flood without end", "yes '{\"method\":\"news\"}'\n", "no answer", "no answer"},
		{"a flood that ends", "head -c 3000000 /dev/zero\n", "answer not understood", ""},
		{"nothing at all", "", "answer not understood", "no answer"},
		{"an error that is known", "echo 'Error: not signed in as a@example.com' >&2; exit 1\n", "signed out", "no answer"},
		{"another error", "echo oops >&2; exit 3\n", "Madeup gave an error", "no answer"},
		{"an error with a flood", "head -c 3000000 /dev/zero >&2\nexit 1\n", "Madeup gave an error", "no answer"},
		{"no JSON", "echo oops\n", "answer not understood", "answer not understood"},
		{"no command", "-", "not installed", "not installed"},
	} {
		for way, talks := range ways {
			want := tt.prints
			if talks {
				want = tt.talks
			}
			if want == "" {
				continue
			}
			t.Run(tt.what+" "+way, func(t *testing.T) {
				c, run, _ := madeUp(t, talks)
				run("echo $$ > \"$LOG.pid\"\n" + tt.script)
				if tt.script == "-" {
					t.Setenv("PATH", t.TempDir())
				}
				if want == "no answer" { // which it is on a busy computer too
					give(t, time.Second)
				}
				start := time.Now()
				err := c.Refresh(t.Context())
				if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "example.com") {
					t.Errorf("the error is %v", err)
				}
				// A command that ends has all of askLimit to start in, on a computer that is busy.
				if took := time.Since(start); took > max(6*time.Second, askLimit) {
					t.Errorf("it took %s", took)
				}
				limits := c.Read(time.Hour)
				if limits.Known() || limits.Unknown != want || time.Since(limits.Looked) > time.Minute {
					t.Errorf("limits are %+v, want the reason %q", limits, want)
				}
				bin, _, _ := strings.Cut(os.Getenv("PATH"), ":")
				if text, err := os.ReadFile(filepath.Join(bin, "log.pid")); err == nil {
					if pid, _ := strconv.Atoi(strings.TrimSpace(string(text))); pid == 0 || syscall.Kill(pid, 0) == nil {
						t.Errorf("process %d is still there", pid)
					}
				}
			})
		}
	}
}

// What a provider says in place of its limits can come as its answer, too.
func TestAnAnswerThatRefuses(t *testing.T) {
	c, run, _ := madeUp(t, true)
	for said, want := range map[string]string{
		`"error":{"message":"you are not signed in"}`: "signed out",
		`"error":{"message":"503"}`:                   "Madeup gave an error",
		`"error":{}`:                                  "Madeup gave an error",
		`"result":{"Bad":"no route to it"}`:           "Madeup cannot be reached",
		`"result":[]`:                                 "answer not understood",
		`"other":1`:                                   "answer not understood",
	} {
		run("read -r line; echo '{\"id\":1," + said + "}'\n")
		if err := c.Refresh(t.Context()); err == nil || c.Read(time.Hour).Unknown != want {
			t.Errorf("%s gives %+v, %v, want %q", said, c.Read(time.Hour), err, want)
		}
		age(t, c, time.Hour)
	}
}

// A command can answer and leave a process that holds its output open, such as one that updates it,
// or not end by itself.
func TestAnAnswerCountsWhateverGoesOn(t *testing.T) {
	const answer = `{"Name":"Large","Used":9}`
	for what, tt := range map[string]struct {
		talks  bool
		script string
		limit  time.Duration
	}{
		"prints, and leaves a process": {false, "sleep 20 &\n" + says(false, answer), askLimit},
		"talks, and leaves a process":  {true, "sleep 20 &\n" + says(true, answer), askLimit},
		"talks, and does not end":      {true, says(true, answer) + "exec sleep 20\n", 5 * time.Second},
	} {
		c, run, _ := madeUp(t, tt.talks)
		give(t, tt.limit)
		run(tt.script)
		start := time.Now()
		if err := c.Refresh(t.Context()); err != nil {
			t.Error(what, err)
		}
		if limits := c.Read(time.Hour); len(limits.Each) != 1 || time.Since(start) > 15*time.Second {
			t.Errorf("%s: limits are %+v after %s", what, limits, time.Since(start))
		}
	}
}

// A command that stays is ended once it has answered, and the folder that it writes in is gone then.
func TestACommandThatStays(t *testing.T) {
	c, run, got := madeUp(t, true)
	c.Args, c.Stays = []string{"--logs", Folder, "last"}, true
	run("trap '' TERM\ntouch \"$2/log\"\nls \"$2\" >> \"$LOG\"\necho $$ >> \"$LOG\"\n" + says(true, `{"Used":9}`) + "while :; do sleep 0.1; done\n")
	start := time.Now()
	if err := c.Refresh(t.Context()); err != nil || len(c.Read(time.Hour).Each) != 1 || time.Since(start) > 15*time.Second {
		t.Errorf("limits are %+v after %s, %v", c.Read(time.Hour), time.Since(start), err)
	}
	lines := strings.Split(got(), "\n")
	args := strings.Fields(lines[0])
	if len(args) != 3 || args[0] != "--logs" || args[2] != "last" || lines[1] != "log" {
		t.Fatalf("it says %q", lines)
	}
	if _, err := os.Stat(args[1]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is still there: %v", args[1], err)
	}
	if pid, err := strconv.Atoi(lines[2]); err != nil || syscall.Kill(pid, 0) == nil {
		t.Errorf("process %d is still there, %v", pid, err)
	}
	if c.Args[1] != Folder {
		t.Errorf("the next run gets %s", c.Args[1])
	}
}

// Text of a provider moves no cursor and colors nothing, and a limit always has a name.
func TestAnAnswerIsMadePrintable(t *testing.T) {
	c, run, _ := madeUp(t, false)
	for name, want := range map[string]string{
		`Large\u001b[31m\n\u202e\u0007`: "Large[31m",
		`\u001b Large`:                  "Large",
		`\u001b`:                        AllModels,
		``:                              AllModels,
	} {
		run(says(false, strings.ReplaceAll(`{"Name":"`+name+`","Used":101,"Left":"$5`+`\u001b"}`, `\`, `\\`)))
		if err := c.Refresh(t.Context()); err != nil {
			t.Fatal(name, err)
		}
		limits := c.Read(time.Hour)
		if !reflect.DeepEqual(limits.Each, []Limit{{Name: want, Used: 100}}) || limits.Balance != "$5" {
			t.Errorf("%s gives %+v, want %q", name, limits, want)
		}
		age(t, c, time.Hour)
	}
}

// A provider that stops answering keeps its last limits, with their age, for a day. An answer that
// names none is as no answer.
func TestLastLimitsAreKeptForADay(t *testing.T) {
	for why, script := range map[string]string{
		"signed out":            "echo 'not signed in' >&2; exit 1\n",
		"Madeup names no limit": says(false, "{}"),
	} {
		c, run, _ := madeUp(t, false)
		run(says(false, `{"Used":9}`))
		if err := c.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
		age(t, c, time.Hour)
		told := c.kept().Last().At
		run(script)
		if err := c.Refresh(t.Context()); (err != nil) != (why == "signed out") {
			t.Errorf("%s: the error is %v", why, err)
		}
		limits := c.Read(time.Hour)
		if !limits.Known() || limits.Unknown != why || !limits.At.Equal(told) || time.Since(limits.Looked) > time.Minute {
			t.Errorf("%s, an hour later: %+v", why, limits)
		}
		age(t, c, 24*time.Hour)
		if limits = c.Read(time.Hour); limits.Known() || limits.Unknown != why {
			t.Errorf("%s, a day later: %+v", why, limits)
		}
		run(says(false, `{"Used":9}`))
		if err := c.Refresh(t.Context()); err != nil || !c.Read(time.Hour).Known() || c.kept().Last().Unknown != "" {
			t.Errorf("once it tells again: %+v, %v", c.kept().Last(), err)
		}
		file, err := c.kept().File()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(`{"Each":[{"Used":9}],"At":5}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if limits = c.Read(time.Hour); !reflect.DeepEqual(limits, Limits{}) {
			t.Errorf("from a damaged file: %+v", limits)
		}
	}
}

// Boards that find the limits old at the same time ask the provider once.
func TestOneProcessAsks(t *testing.T) {
	c, run, got := madeUp(t, false)
	calls := func() int { return strings.Count(got(), "what is used") }
	run(says(false, `{"Used":9}`))
	turn, err := lock.Try("madeup limits")
	if err != nil || turn == nil {
		t.Fatal(turn, err)
	}
	if err := c.Refresh(t.Context()); err != nil || calls() != 0 {
		t.Errorf("while another asks: %v, asked %d times", err, calls())
	}
	turn.Close()
	for range 2 {
		if err := c.Refresh(t.Context()); err != nil {
			t.Error(err)
		}
	}
	if calls() != 1 {
		t.Errorf("asked %d times in a row, want once", calls())
	}
	age(t, c, askLimit)
	if err := c.Refresh(t.Context()); err != nil || calls() != 2 {
		t.Errorf("not asked again later: %v", err)
	}
}

// A time that is still to come, as after the clock was set back, gives no age: its limits do not
// pass for new ones, and new ones are asked for.
func TestLimitsOfAClockThatWasAhead(t *testing.T) {
	const week = 7 * 24 * time.Hour
	for what, at := range map[string]time.Duration{"told": week, "only asked": -time.Hour} {
		c, run, _ := madeUp(t, false)
		run(says(false, `{"Used":9}`))
		now := time.Now()
		if err := c.kept().Keep(Limits{Balance: "$1", At: now.Add(at), Looked: now.Add(week)}); err != nil {
			t.Fatal(err)
		}
		if limits := c.Read(time.Hour); limits.Known() != (at < 0) || !limits.Looked.IsZero() {
			t.Errorf("%s a week from now: %+v", what, limits)
		}
		if err := c.Refresh(t.Context()); err != nil {
			t.Error(err)
		}
		if limits := c.Read(time.Hour); len(limits.Each) != 1 || limits.Each[0].Used != 9 {
			t.Errorf("%s a week from now, and asked again: %+v", what, limits)
		}
	}
}

// The board draws a share as a part of a bar, so one that cannot be must not reach it.
func TestAKeptShareIsAPercentage(t *testing.T) {
	c, _, _ := madeUp(t, false)
	for used, want := range map[int]int{500: 100, -500: 0} {
		if err := c.kept().Keep(Limits{At: time.Now(), Each: []Limit{{Used: used}}}); err != nil {
			t.Fatal(err)
		}
		if limits := c.Read(time.Hour); len(limits.Each) != 1 || limits.Each[0].Used != want {
			t.Errorf("a kept share of %d: %+v, want %d", used, limits, want)
		}
	}
}

// Limits that cannot be written are shown by the board that asked for them.
func TestLimitsThatCannotBeKeptAreShown(t *testing.T) {
	c, run, _ := madeUp(t, false)
	run(says(false, `{"Used":9}`))
	file, err := c.kept().File()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Dir(file)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	if c.Refresh(t.Context()) == nil {
		t.Error("a folder that cannot be written gives no error")
	}
	if limits := c.Read(time.Hour); len(limits.Each) != 1 || time.Since(limits.Looked) > time.Minute {
		t.Fatalf("limits are %+v", limits)
	}
	// Once the folder can be written the file counts again.
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	c.kept().Unkept.Load().Looked = time.Time{}
	if err := c.Refresh(t.Context()); err != nil || c.kept().Unkept.Load() != nil {
		t.Errorf("once it can be written: %v, %+v", err, c.kept().Unkept.Load())
	}
}

// A board that can open no file cannot read what was kept, and the limits there are not gone for that.
func TestKeptLimitsOutliveALookThatCannotReadThem(t *testing.T) {
	c, run, _ := madeUp(t, false)
	run(says(false, `{"Used":9}`))
	if err := c.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	age(t, c, time.Hour)
	var files syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &files); err != nil {
		t.Fatal(err)
	}
	none := files
	none.Cur = 0
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &none); err != nil {
		t.Fatal(err)
	}
	err := c.Refresh(t.Context()) // the command cannot be started either
	if restored := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &files); restored != nil {
		t.Fatal(restored)
	}
	if err == nil || !strings.Contains(err.Error(), "too many open files") {
		t.Fatalf("a look that can open no file gives the error %v", err)
	}
	if limits := c.Read(time.Hour); len(limits.Each) != 1 || limits.Each[0].Used != 9 {
		t.Errorf("after a look that could open no file: %+v", limits)
	}
	// At the next look the provider gives nothing, and the limits of before are there to keep.
	give(t, time.Second)
	time.Sleep(askLimit)
	run("echo 'no route' >&2; exit 1\n")
	if c.Refresh(t.Context()) == nil {
		t.Error("a provider that cannot be reached gives no error")
	}
	if limits := (&Command{Name: c.Name}).Read(time.Hour); len(limits.Each) != 1 || limits.Unknown == "" {
		t.Errorf("for another board, after the next look: %+v", limits)
	}
}

// A refresh that ends with its board keeps nothing, in the file or in memory. It ends what the
// command started, and the command can finish a file that it is writing.
func TestACancelledRefreshKeepsNothing(t *testing.T) {
	for way, talks := range ways {
		for _, mode := range []os.FileMode{0o755, 0o555} {
			c, run, got := madeUp(t, talks)
			child, finished := filepath.Join(t.TempDir(), "child"), filepath.Join(t.TempDir(), "finished")
			run("trap 'echo x > \"" + finished + "\"; exit' TERM\nsleep 20 &\necho $! > '" + child + "'\nwait\n")
			if err := c.kept().Keep(Limits{Balance: "$1", Looked: time.Now().Add(-time.Hour)}); err != nil {
				t.Fatal(err)
			}
			file, err := c.kept().File()
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(filepath.Dir(file), 0o755) })
			if err := os.Chmod(filepath.Dir(file), mode); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			ended := make(chan error, 1)
			go func() { ended <- c.Refresh(ctx) }()
			pid := 0
			// The command has all of askLimit to start in, on a computer that is busy.
			for ; pid == 0 && len(ended) == 0; time.Sleep(5 * time.Millisecond) {
				text, _ := os.ReadFile(child)
				pid, _ = strconv.Atoi(strings.TrimSpace(string(text)))
			}
			cancel()
			select {
			case err := <-ended:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("%s: the error is %v", way, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal(way, "it goes on")
			}
			for start := time.Now(); pid == 0 || syscall.Kill(pid, 0) == nil; time.Sleep(5 * time.Millisecond) {
				if time.Since(start) > 3*time.Second {
					t.Fatalf("%s: what it started is still there, called with %q", way, got())
				}
			}
			if _, err := os.Stat(finished); err != nil {
				t.Errorf("%s: it could not finish: %v", way, err)
			}
			if after, err := os.ReadFile(file); err != nil || string(after) != string(before) {
				t.Errorf("%s: it kept %s, %v", way, after, err)
			}
			if c.kept().Unkept.Load() != nil {
				t.Errorf("%s: it holds %+v", way, c.kept().Unkept.Load())
			}
		}
	}
}

// The terminal is the board's: a command can neither write on it nor wait for what is typed there, as
// one does that asks for a password. The test runs once more in a terminal of its own.
func TestACommandHasNoTerminal(t *testing.T) {
	if os.Getenv("PROJ_TEST_TERMINAL") == "" {
		again := exec.Command("script", "-q", "/dev/null", os.Args[0], "-test.run=^TestACommandHasNoTerminal$")
		again.Env = append(os.Environ(), "PROJ_TEST_TERMINAL=1")
		out, err := again.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "PASS") || strings.Contains(string(out), "Password") {
			t.Errorf("%v, and the terminal has\n%s", err, out)
		}
		return
	}
	if tty, err := os.Open("/dev/tty"); err != nil {
		t.Fatal("the test has no terminal:", err)
	} else {
		tty.Close()
	}
	for way, talks := range ways {
		c, run, _ := madeUp(t, talks)
		run("(echo Password: > /dev/tty; read -r password < /dev/tty) 2> /dev/null\n" + says(talks, `{"Used":9}`))
		if err := c.Refresh(t.Context()); err != nil || !c.Read(time.Hour).Known() {
			t.Errorf("%s: %+v, %v", way, c.Read(time.Hour), err)
		}
	}
}

// The board's pane is not the command's: one that found Rex's names for it would take itself for the
// program there, and report its state or act on that pane.
func TestACommandDoesNotLearnThePane(t *testing.T) {
	for way, talks := range ways {
		c, run, got := madeUp(t, talks)
		t.Setenv("REX_BLOCK", "block:1")
		t.Setenv("REX_SESSION", "session:1")
		t.Setenv("REX_SERVER", "unix:///made/up")
		t.Setenv("MADEUP_TOKEN", "kept")
		run("env >> \"$LOG\"\n" + says(talks, `{"Used":9}`))
		if err := c.Refresh(t.Context()); err != nil {
			t.Fatal(way, err)
		}
		for line := range strings.SplitSeq(got(), "\n") {
			if strings.HasPrefix(line, "REX_") {
				t.Errorf("%s: the command has %s", way, line)
			}
		}
		if !strings.Contains(got(), "MADEUP_TOKEN=kept\n") {
			t.Errorf("%s: the command lost the rest of the environment:\n%s", way, got())
		}
	}
}

// A command says and asks things by itself before it answers, and answers other requests.
func TestAnswerPassesOverTheRest(t *testing.T) {
	lines := bufio.NewReader(strings.NewReader(`{"method":"news","params":{}}
{"id":1,"method":"may I?"}
{"id":"1","result":"of another"}
{"id":0,"error":{"message":"of the one before"}}
{"id":1,"result":"it"}
`))
	answer, err := Answer(json.NewDecoder(lines).Decode, "1")
	if err != nil || string(answer) != `"it"` {
		t.Errorf("the answer is %s, %v", answer, err)
	}
	if _, err := Answer(json.NewDecoder(lines).Decode, "1"); !errors.Is(err, io.EOF) {
		t.Errorf("without one the error is %v", err)
	}
}

// What a command says is held in memory, so there is an end to it.
func TestTalkHearsNoMoreThanAMiB(t *testing.T) {
	c, run, _ := madeUp(t, true)
	heard := int64(0)
	c.Talk = func(_ io.Writer, out io.Reader) (_ []byte, err error) {
		heard, err = io.Copy(io.Discard, out)
		return []byte("{}"), err
	}
	run("head -c 1050000 /dev/zero\n") // which a pipe holds the rest of
	if err := c.Refresh(t.Context()); err != nil || heard != 1<<20 {
		t.Errorf("it heard %d bytes, %v", heard, err)
	}
}
