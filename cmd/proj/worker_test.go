package main

import (
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/worker"
)

// Process IDs that no system gives out, for a Claude Code that the tests do not run.
const (
	nobody  = 99999999
	another = 99999998
)

// workersOf gives a test a worker store of its own, and the environment of a Claude Code session
// in a Rex pane. An empty session is an environment that names none.
func workersOf(t *testing.T, session string) worker.Store {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv(worker.ParentEnv, "")
	t.Setenv(worker.IDEnv, "")
	t.Setenv("CLAUDE_CODE_SESSION_ID", session)
	t.Setenv("REX_BLOCK", "")
	t.Setenv("CLAUDE_PID", "")
	if session != "" {
		t.Setenv("REX_BLOCK", "block:b1")
		t.Setenv("CLAUDE_PID", strconv.Itoa(nobody))
	}
	store, err := worker.Open()
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// projWorker runs "proj worker" and returns what it prints.
func projWorker(args ...string) (string, error) {
	cmd := workerCmd()
	var out strings.Builder
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceUsage = true
	err := cmd.Execute()
	return out.String(), err
}

// listed returns the workers on record as "ID state note", in the order of the list.
func listed(t *testing.T, store worker.Store) string {
	t.Helper()
	workers, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, w := range workers {
		all = append(all, strings.TrimSpace(w.ID+" "+w.State+" "+w.Note))
	}
	return strings.Join(all, ", ")
}

// recorded returns the files of the workers on record, over or not.
func recorded(t *testing.T) []string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(cache, "proj", "workers", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// sleeper starts a process for a worker to be bound to.
func sleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("cat")
	if _, err := cmd.StdinPipe(); err != nil { // which closes with this process, however that ends
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd
}

// asProj is set for the process that TestProj runs proj in.
const asProj = "PROJ_TEST_AS_PROJ"

// TestProj is proj itself, with what follows "--" as its arguments, for the tests that need
// it as a process of its own: "proj worker run" puts its command in the place of proj, which
// would end the tests.
func TestProj(t *testing.T) {
	if os.Getenv(asProj) == "" {
		return
	}
	os.Args = append([]string{"proj"}, flag.Args()...)
	main()
	os.Exit(0)
}

// projCmd is proj as a process of its own, not yet started.
func projCmd(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, append([]string{"-test.run=^TestProj$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), asProj+"=1")
	return cmd
}

// A launcher reports its worker by hand: its start, what it does, and its end.
func TestWorkerIsReportedStepByStep(t *testing.T) {
	store := workersOf(t, "s1")
	process := sleeper(t).Process
	must := func(args ...string) string {
		t.Helper()
		out, err := projWorker(args...)
		if err != nil {
			t.Fatalf("proj worker %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	if out := must("list"); out != "no worker runs\n" {
		t.Errorf("an empty list prints %q", out)
	}
	must("start", "fm/api", "--title", "api tests", "--model", "Opus 5.6", "--pid", strconv.Itoa(process.Pid))
	must("start", "fm/docs", "--state", "idle", "--note", "between turns")
	if got := listed(t, store); got != "fm/api working, fm/docs idle between turns" {
		t.Fatalf("on record: %s", got)
	}
	workers, _ := store.List()
	if got := workers[0]; got.Parent.Session != "s1" || got.Parent.Pane != "b1" || got.Parent.PID != nobody || got.PID != process.Pid || got.Born == "" {
		t.Errorf("the record is %+v", got)
	}

	must("set", "fm/api", "--state", "blocked", "--note", "approve Bash: git push")
	if got := listed(t, store); !strings.HasPrefix(got, "fm/api blocked approve Bash: git push,") {
		t.Errorf("after it was set to wait: %s", got)
	}
	// A note goes with its state, and a title stays.
	must("set", "fm/api", "--state", "blocked")
	must("set", "fm/api", "--title", "the api tests")
	if got := listed(t, store); !strings.HasPrefix(got, "fm/api blocked approve Bash: git push,") {
		t.Errorf("after it was set to the state it had: %s", got)
	}
	must("set", "fm/api", "--state", "working")
	if got := listed(t, store); !strings.HasPrefix(got, "fm/api working,") {
		t.Errorf("after it was set to work: %s", got)
	}
	must("set", "fm/api", "--note", "")
	if workers, _ := store.List(); workers[0].Model != "Opus 5.6" || workers[1].Model != "" {
		t.Errorf("a worker that names its model has %q on record, and one that does not %q", workers[0].Model, workers[1].Model)
	}
	out := must("list")
	for _, want := range []string{"ID", "fm/api", "working", "the api tests", "with process " + strconv.Itoa(process.Pid), "session:s1,block:b1,pid:" + strconv.Itoa(nobody), "fm/docs", "when done"} {
		if !strings.Contains(out, want) {
			t.Errorf("the list has no %q:\n%s", want, out)
		}
	}

	// Reported again, a worker is a new one under its ID.
	must("start", "fm/api", "--ttl", "1h")
	if workers, _ := store.List(); len(workers) != 2 || workers[1].ID != "fm/api" || workers[1].Title != "" || workers[1].PID != 0 || workers[1].Until.IsZero() {
		t.Errorf("after it was reported again: %+v", workers)
	}
	must("done", "fm/api")
	must("done", "fm/api")
	must("done", "fm/docs")
	if got := listed(t, store); got != "" {
		t.Errorf("after they were done: %s", got)
	}
}

// The board gets the model that a worker is reported with, on its session.
func TestWorkerModelReachesTheBoard(t *testing.T) {
	store := workersOf(t, "s1")
	for _, args := range [][]string{{"start", "a", "--model", "Opus 5.6"}, {"start", "b"}} {
		if out, err := projWorker(args...); err != nil {
			t.Fatal(err, out)
		}
	}
	sessions, _ := withWorkers(store, map[string]sessions.OpenSession{"s1": {Pane: "block:b1", PID: nobody}})
	if got := sessions["s1"].Workers; len(got) != 2 || got[0].Model != "Opus 5.6" || got[1].Model != "" {
		t.Errorf("the session has %+v", got)
	}
}

// The board gets when a worker came to its state: when it was reported, and then each time
// that "set" gives it another state. No other change counts as one.
func TestWorkerStateChangeReachesTheBoard(t *testing.T) {
	store := workersOf(t, "s1")
	report := func(args ...string) sessions.Worker {
		t.Helper()
		if out, err := projWorker(args...); err != nil {
			t.Fatal(err, out)
		}
		sessions, _ := withWorkers(store, map[string]sessions.OpenSession{"s1": {Pane: "block:b1", PID: nobody}})
		return sessions["s1"].Workers[0]
	}
	first := report("start", "a")
	if first.Changed.IsZero() || !first.Changed.Equal(first.Since) {
		t.Errorf("a worker that was just reported changed at %v, want %v", first.Changed, first.Since)
	}
	idle := report("set", "a", "--state", "idle")
	if !idle.Changed.After(first.Changed) || !idle.Since.Equal(first.Since) {
		t.Errorf("set to idle, the worker is %+v, and was %+v", idle, first)
	}
	for _, same := range [][]string{{"--state", "idle", "--note", "between turns"}, {"--note", "still"}, {"--title", "A"}} {
		if got := report(append([]string{"set", "a"}, same...)...); !got.Changed.Equal(idle.Changed) {
			t.Errorf("after set %q the state changed at %v, want %v", same, got.Changed, idle.Changed)
		}
	}
	if got := report("set", "a", "--state", "blocked"); !got.Changed.After(idle.Changed) {
		t.Errorf("set to wait, the worker changed at %v, and it was idle from %v", got.Changed, idle.Changed)
	}
}

// A worker ends with its process, and with its time, though nobody reports it.
func TestWorkerEndsUnreported(t *testing.T) {
	store := workersOf(t, "s1")
	process := sleeper(t).Process
	if out, err := projWorker("start", "w", "--pid", strconv.Itoa(process.Pid)); err != nil {
		t.Fatal(err, out)
	}
	if out, err := projWorker("start", "remote", "--ttl", "1h"); err != nil {
		t.Fatal(err, out)
	}
	if got := listed(t, store); got != "w working, remote working" {
		t.Fatalf("on record: %s", got)
	}
	// Its time is cut short only now, so that it cannot run out before the list above is read.
	if out, err := projWorker("start", "remote", "--ttl", "1ms"); err != nil {
		t.Fatal(err, out)
	}
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if listed(t, store) == "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := listed(t, store); got != "" {
		t.Errorf("still on record after the process was killed and the time ran out: %s", got)
	}
	if out, err := projWorker("set", "w", "--state", "idle"); err == nil || !strings.Contains(err.Error(), `no worker "w" runs`) {
		t.Errorf("a worker that is over was set: %v\n%s", err, out)
	}
	// The next report clears away what is over.
	if out, err := projWorker("start", "next"); err != nil {
		t.Fatal(err, out)
	}
	if files := recorded(t); len(files) != 1 {
		t.Errorf("%d files on record, want the one of the worker that runs", len(files))
	}
}

func TestWorkerNeedsASessionOnlyToStart(t *testing.T) {
	store := workersOf(t, "")
	for _, args := range [][]string{{"start", "x"}, {"parent"}} {
		if out, err := projWorker(args...); err == nil || !strings.Contains(err.Error(), "no session to report to: run this from Claude Code") || !strings.Contains(err.Error(), `"proj worker parent"`) || !strings.Contains(err.Error(), worker.ParentEnv) {
			t.Errorf("proj worker %s without a session: %v\n%s", args[0], err, out)
		}
	}
	if got := listed(t, store); got != "" {
		t.Fatalf("on record: %s", got)
	}
	// Whoever changes or ends a worker names only the worker.
	if out, err := projWorker("start", "x", "--parent", "session:s9"); err != nil {
		t.Fatal(err, out)
	}
	if out, err := projWorker("set", "x", "--state", "idle"); err != nil || listed(t, store) != "x idle" {
		t.Errorf("set without a session: %v\n%s", err, out)
	}
	if out, err := projWorker("done", "x"); err != nil || listed(t, store) != "" {
		t.Errorf("done without a session: %v\n%s", err, out)
	}
}

// The session is the one that is named, before the one in the environment, before the
// Claude Code that runs the command.
func TestWorkerParent(t *testing.T) {
	store := workersOf(t, "s1")
	claude := "session:s1,block:b1,pid:" + strconv.Itoa(nobody)
	if out, err := projWorker("parent"); err != nil || out != claude+"\n" {
		t.Errorf("from Claude Code: %q, %v", out, err)
	}
	t.Setenv(worker.ParentEnv, "session:s2")
	if out, err := projWorker("parent"); err != nil || out != "session:s2\n" {
		t.Errorf("from %s: %q, %v", worker.ParentEnv, out, err)
	}
	for _, args := range [][]string{{"start", "a"}, {"start", "b", "--parent", claude}} {
		if out, err := projWorker(args...); err != nil {
			t.Fatal(err, out)
		}
	}
	workers, _ := store.List()
	if len(workers) != 2 || workers[0].Parent.Session != "s2" || workers[1].Parent.String() != claude {
		t.Errorf("on record: %+v", workers)
	}
}

func TestWorkerRefusesWhatItCannotRecord(t *testing.T) {
	store := workersOf(t, "s1")
	gone := sleeper(t)
	_ = gone.Process.Kill()
	_ = gone.Wait()
	if out, err := projWorker("start", "ok"); err != nil {
		t.Fatal(err, out)
	}
	for name, tt := range map[string]struct {
		args []string
		want string
	}{
		"a state that is none":       {[]string{"start", "x", "--state", "busy"}, "--state takes working, blocked or idle"},
		"a process that is gone":     {[]string{"start", "x", "--pid", strconv.Itoa(gone.Process.Pid)}, "does not run"},
		"no process":                 {[]string{"start", "x", "--pid", "0"}, "does not run"},
		"a process and a time":       {[]string{"start", "x", "--pid", "1", "--ttl", "1m"}, "--pid or --ttl, not both"},
		"a time that is past":        {[]string{"start", "x", "--ttl", "-1m"}, "--ttl takes a time to come"},
		"an ID of nothing":           {[]string{"start", ""}, "needs an ID"},
		"an ID with a line break":    {[]string{"start", "a\nb"}, "cannot be the ID"},
		"a parent that names none":   {[]string{"start", "x", "--parent", "tab:2"}, "names neither"},
		"no ID":                      {[]string{"start"}, "worker start ID"},
		"an ID in two words":         {[]string{"start", "api", "tests"}, "worker start ID"},
		"a parent without its kind":  {[]string{"start", "x", "--parent", "s1"}, "write session:ID"},
		"a change of nothing":        {[]string{"set", "ok"}, "nothing to change"},
		"a change to no state":       {[]string{"set", "ok", "--state", "done"}, "--state takes working, blocked or idle"},
		"a change to an unknown one": {[]string{"set", "none", "--state", "idle"}, `no worker "none" runs: it is over, or was never reported; "proj worker start" reports it`},
		"a change outside a worker":  {[]string{"set", "", "--state", "idle"}, "$" + worker.IDEnv + " has one only in what \"proj worker run\" started"},
		"a run of nothing":           {[]string{"run"}, "worker run [flags] -- COMMAND..."},
		"a run for no parent":        {[]string{"run", "--parent", "tab:2", "--", "true"}, "names neither"},
		"a run under no ID":          {[]string{"run", "--id", " ", "--", "true"}, "cannot be the ID"},
	} {
		if out, err := projWorker(tt.args...); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want an error with %q\n%s", name, err, tt.want, out)
		}
	}
	if got := listed(t, store); got != "ok working" {
		t.Errorf("on record: %s", got)
	}
}

// running starts "proj worker run" as a process with a group of its own. Its command writes its
// process ID and its environment and then runs a script. What returns is that process, what
// the command wrote, and a wait for how it ended.
func running(t *testing.T, script string, flags ...string) (proj *os.Process, told []string, end func() (string, string)) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TOLD", filepath.Join(dir, "told"))
	t.Setenv("GO", filepath.Join(dir, "go"))
	cmd := projCmd(t, append(append([]string{"worker", "run"}, flags...), "--", "sh", "-c",
		`echo "$$ $`+worker.IDEnv+` $`+worker.ParentEnv+`" >"$TOLD.new" && mv "$TOLD.new" "$TOLD"; `+script)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if _, err := cmd.StdinPipe(); err != nil { // which closes with this process, however that ends
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = cmd.Wait()
	}()
	t.Cleanup(func() {
		// The whole group, or a process that proj started would keep the output open.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	})
	// A busy computer can take seconds to start it.
	for range 3000 {
		if data, readErr := os.ReadFile(filepath.Join(dir, "told")); readErr == nil {
			told = strings.Fields(string(data))
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cmd.Process, told, func() (string, string) {
		t.Helper()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("proj worker run did not end")
		}
		return cmd.ProcessState.String(), out.String()
	}
}

// waitFor is a script that ends with an exit code once the test lets it go or its process is gone.
const waitFor = `while [ ! -e "$GO" ] && kill -0 $PPID 2>/dev/null; do sleep 0.02; done; exit 3`

func TestWorkerRun(t *testing.T) {
	store := workersOf(t, "s1")
	proj, told, end := running(t, waitFor, "--title", "api tests", "--model", "Opus 5.6", "--id", "fm/api")
	parent := "session:s1,block:b1,pid:" + strconv.Itoa(nobody)
	if len(told) != 3 || told[1] != "fm/api" || told[2] != parent {
		t.Fatalf("the command was told %q", told)
	}
	// The command is in the place of proj, so no process stands between it and a signal.
	if told[0] != strconv.Itoa(proj.Pid) {
		t.Errorf("the command is process %s, and what was started as proj is %d", told[0], proj.Pid)
	}
	// On record while it runs, under the command's own process.
	var workers []worker.Worker
	for range 200 {
		if workers, _ = store.List(); len(workers) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(workers) != 1 || !workers[0].Changed.Equal(workers[0].Since) || workers[0].ID != "fm/api" || workers[0].Title != "api tests" || workers[0].Model != "Opus 5.6" || workers[0].State != worker.Working ||
		strconv.Itoa(workers[0].PID) != told[0] || workers[0].Parent.String() != parent {
		t.Fatalf("on record while it runs: %+v", workers)
	}
	if err := os.WriteFile(os.Getenv("GO"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ended, out := end(); ended != "exit status 3" || out != "" {
		t.Errorf("ended with %q and %q, want the command's 3", ended, out)
	}
	// The end of its process is the end of the worker, and the next report clears its file away.
	if got := listed(t, store); got != "" {
		t.Errorf("on record after it ended: %s", got)
	}
	if out, err := projWorker("start", "next"); err != nil {
		t.Fatal(err, out)
	}
	if files := recorded(t); len(files) != 1 {
		t.Errorf("%d files on record after the next report, want the one of the worker that runs", len(files))
	}

	// What the command reports of itself and of what it starts needs no session named.
	t.Setenv(worker.ParentEnv, told[2])
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	_, told, end = running(t, "exit 0")
	if ended, out := end(); ended != "exit status 0" || out != "" || len(told) != 3 || !strings.HasPrefix(told[1], "run-") || told[2] != parent {
		t.Errorf("a run by the name of the command: told %q, ended with %q and %q", told, ended, out)
	}
}

// A command with no session to report to runs all the same.
func TestWorkerRunWithoutASession(t *testing.T) {
	store := workersOf(t, "")
	_, told, end := running(t, waitFor)
	if len(told) != 2 || !strings.HasPrefix(told[1], "run-") {
		t.Errorf("the command was told %q, want its process and an ID alone", told)
	}
	if got := listed(t, store); got != "" {
		t.Errorf("on record: %s", got)
	}
	if err := os.WriteFile(os.Getenv("GO"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ended, out := end(); ended != "exit status 3" || !strings.Contains(out, "sh is not reported: no session to report to") {
		t.Errorf("ended with %q and %q", ended, out)
	}
}

// A command that cannot take the place of proj fails, and leaves nothing on record.
func TestWorkerRunOfNoProgram(t *testing.T) {
	store := workersOf(t, "s1")
	text := filepath.Join(t.TempDir(), "notes")
	if err := os.WriteFile(text, []byte("no program\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]string{
		"no-such-command":  `"no-such-command": executable file not found`,
		"/no/such/command": "/no/such/command: no such file or directory",
		text:               text + ": exec format error",
	} {
		if out, err := projWorker("run", "--", command); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want an error with %q\n%s", command, err, want, out)
		}
	}
	if got, files := listed(t, store), recorded(t); got != "" || len(files) != 0 {
		t.Errorf("on record: %q, in %q", got, files)
	}
}

// The command has each variable once, with the value of its run, whatever proj had.
func TestWorkerRunSetsEachVariableOnce(t *testing.T) {
	workersOf(t, "s1")
	t.Setenv(worker.IDEnv, "stale")
	t.Setenv(worker.ParentEnv, "session:stale")
	out, err := projCmd(t, "worker", "run", "--id", "fresh", "--parent", "session:s2", "--", "env").Output()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, "PROJ_WORKER_") {
			got = append(got, strings.TrimSpace(line))
		}
	}
	slices.Sort(got)
	if want := []string{worker.IDEnv + "=fresh", worker.ParentEnv + "=session:s2"}; !slices.Equal(got, want) {
		t.Errorf("the command has %q, want %q", got, want)
	}
}

// Whoever ends proj ends the worker, and a command that is killed ends its worker.
func TestWorkerRunEndsWithItsCommand(t *testing.T) {
	store := workersOf(t, "s1")
	_, told, end := running(t, "exec cat")
	if len(told) != 3 {
		t.Fatalf("the command was told %q", told)
	}
	pid, _ := strconv.Atoi(told[0])
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	if ended, _ := end(); ended != "signal: killed" {
		t.Errorf("a killed command ends proj with %q", ended)
	}
	if got := listed(t, store); got != "" {
		t.Errorf("on record after the command was killed: %s", got)
	}

	proj, told, end := running(t, "exec cat")
	if len(told) != 3 {
		t.Fatalf("the command was told %q", told)
	}
	if err := proj.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if ended, _ := end(); ended != "signal: terminated" {
		t.Errorf("after proj was told to end, it ended with %q", ended)
	}
	pid, _ = strconv.Atoi(told[0])
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("the command still runs: %v", err)
	}
}

// A terminal sends a Ctrl-C to every process of the group in front, the command among them.
// The command gets that one and no other.
func TestWorkerRunGetsOneCtrlC(t *testing.T) {
	workersOf(t, "s1")
	// The command waits without a process of its own in front of it: a shell that waits for one
	// counts the interrupts that come in the meantime as one.
	proj, told, end := running(t, `trap 'echo >>"$TOLD.int"' INT; : >"$TOLD.trapped"; while [ ! -e "$GO" ] && kill -0 $PPID 2>/dev/null; do :; done; exit 3`)
	if len(told) != 3 {
		t.Fatalf("the command was told %q", told)
	}
	got := func(name string) string {
		data, _ := os.ReadFile(os.Getenv("TOLD") + name)
		return string(data)
	}
	for range 3000 {
		if _, err := os.Stat(os.Getenv("TOLD") + ".trapped"); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := syscall.Kill(-proj.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	for range 500 {
		if got(".int") != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	// An interrupt that something passes on comes a moment after the first. It gets this long.
	time.Sleep(300 * time.Millisecond)
	if err := os.WriteFile(os.Getenv("GO"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ended, out := end(); ended != "exit status 3" {
		t.Errorf("ended with %q and %q", ended, out)
	}
	if n := strings.Count(got(".int"), "\n"); n != 1 {
		t.Errorf("the command got %d interrupts for one Ctrl-C", n)
	}
}

// A report from a Claude Code whose conversation was cleared takes the workers that it
// reported before along to the session ID that it has now. They are then found when the
// session is closed and resumed in another pane, though no board looked in between.
func TestWorkerReportTakesOlderWorkersAlong(t *testing.T) {
	store := workersOf(t, "s1")
	if out, err := projWorker("start", "before"); err != nil {
		t.Fatal(err, out)
	}
	if out, err := projWorker("start", "elsewhere", "--parent", "session:s1,block:b5,pid:"+strconv.Itoa(another)); err != nil {
		t.Fatal(err, out)
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s2")
	_, told, end := running(t, waitFor, "--title", "after")
	if len(told) != 3 {
		t.Fatalf("the command was told %q", told)
	}
	resumed := map[string]sessions.OpenSession{"s2": {Pane: "block:b2", PID: another}}
	if got := workersOn(store, resumed); got != "s2: after working, s2: before working" {
		t.Errorf("on the resumed session: %s", got)
	}
	if err := os.WriteFile(os.Getenv("GO"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	end()
}

func TestWorkerCompletesIDs(t *testing.T) {
	workersOf(t, "s1")
	for _, id := range []string{"fm/a", "fm/b"} {
		if out, err := projWorker("start", id); err != nil {
			t.Fatal(err, out)
		}
	}
	if offers, _ := completeWorker(nil, nil, ""); strings.Join(offers, " ") != "fm/a fm/b" {
		t.Errorf("offers %q", offers)
	}
	if offers, _ := completeWorker(nil, []string{"fm/a"}, ""); len(offers) != 0 {
		t.Errorf("offers %q after the ID", offers)
	}
}

// startWorker reports a worker with a process that runs, and returns the file of its record.
func startWorker(t *testing.T, id string) (file string, pid int) {
	t.Helper()
	had := recorded(t)
	pid = sleeper(t).Process.Pid
	if out, err := projWorker("start", id, "--pid", strconv.Itoa(pid)); err != nil {
		t.Fatal(err, out)
	}
	for _, file := range recorded(t) {
		if !slices.Contains(had, file) {
			return file, pid
		}
	}
	t.Fatalf("no file was written for %s", id)
	return "", 0
}

// unreadable keeps a file or a folder from being read until the test ends or calls back.
func unreadable(t *testing.T, path string) (back func()) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	back = func() { _ = os.Chmod(path, info.Mode().Perm()) }
	t.Cleanup(back)
	if err := os.Chmod(path, 0o300); err != nil {
		t.Fatal(err)
	}
	return back
}

// A list that could not be read whole says so, beside the workers that it could read: an empty
// list means that nothing runs.
func TestWorkerListTellsWhatItCannotRead(t *testing.T) {
	workersOf(t, "s1")
	file, _ := startWorker(t, "hidden")
	startWorker(t, "plain")
	back := unreadable(t, file)
	out, err := projWorker("list")
	if err == nil || !strings.Contains(err.Error(), "a worker on record cannot be read") || !strings.Contains(out, "plain") {
		t.Errorf("with a record that cannot be read: %v\n%s", err, out)
	}
	if out, err := projWorker("set", "hidden", "--state", "idle"); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("a change to it: %v\n%s", err, out)
	}
	back()
	back = unreadable(t, filepath.Dir(file))
	if out, err := projWorker("list"); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("with a folder that cannot be read: %v\n%s", err, out)
	}
	back()
	if out, err := projWorker("list"); err != nil || !strings.Contains(out, "hidden") || !strings.Contains(out, "plain") {
		t.Errorf("once all can be read: %v\n%s", err, out)
	}
}

// A report clears away the workers that are over. One whose record cannot be read may run.
func TestWorkerReportKeepsWhatItCannotRead(t *testing.T) {
	store := workersOf(t, "s1")
	file, _ := startWorker(t, "hidden")
	long := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file, long, long); err != nil {
		t.Fatal(err)
	}
	back := unreadable(t, file)
	startWorker(t, "next")
	back()
	if got := listed(t, store); got != "hidden working, next working" {
		t.Errorf("on record: %s", got)
	}
}

// A run whose command does not start gives its ID back to the worker that had it.
func TestWorkerRunOfNoProgramKeepsTheWorkerBefore(t *testing.T) {
	store := workersOf(t, "s1")
	_, pid := startWorker(t, "fm/api")
	text := filepath.Join(t.TempDir(), "worker.sh")
	if err := os.WriteFile(text, []byte("echo no line that names a shell\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := projWorker("run", "--id", "fm/api", "--", text)
	if err == nil || !strings.Contains(err.Error(), "exec format error") {
		t.Fatalf("the run: %v\n%s", err, out)
	}
	if workers, err := store.List(); err != nil || len(workers) != 1 || workers[0].PID != pid {
		t.Errorf("on record: %+v, %v, want process %d", workers, err, pid)
	}
	if want := "process " + strconv.Itoa(pid) + " is on record as \"fm/api\" again"; !strings.Contains(out, want) {
		t.Errorf("the run does not say %q:\n%s", want, out)
	}
}

// A run that takes the ID of a worker that still runs says so, since that one is then on no
// board. Under an ID that is free it says nothing.
func TestWorkerRunTellsOfTheWorkerItReplaces(t *testing.T) {
	workersOf(t, "s1")
	_, pid := startWorker(t, "fm/api")
	for id, want := range map[string]string{"fm/api": "process " + strconv.Itoa(pid) + " still runs", "free": ""} {
		out, err := projCmd(t, "worker", "run", "--id", id, "--", "true").CombinedOutput()
		if err != nil || !strings.Contains(string(out), want) || want == "" && len(out) > 0 {
			t.Errorf("a run as %s: %v, %q, want %q", id, err, out, want)
		}
	}
}

// A report waits for one turn at the store, however much it does there: whoever takes the
// store next cannot hold it up a second time.
func TestWorkerReportTakesOneTurn(t *testing.T) {
	workersOf(t, "s1")
	file, _ := startWorker(t, "before")
	folder := filepath.Dir(file)
	// Enough to clear away for the turn to be seen.
	for i := range 300 {
		if err := os.WriteFile(filepath.Join(folder, strconv.Itoa(i)+".json"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	next, err := os.Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	reported, waiting := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(waiting)
		for syscall.Flock(int(next.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			_ = syscall.Flock(int(next.Fd()), syscall.LOCK_UN)
			select {
			case <-reported:
				return
			case <-time.After(time.Millisecond):
			}
		}
		_ = syscall.Flock(int(next.Fd()), syscall.LOCK_EX) // and keeps it
	}()
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s2")
	out, err := projWorker("start", "x")
	close(reported)
	<-waiting
	_ = next.Close()
	if err != nil {
		t.Errorf("a report beside one other program that takes the store: %v\n%s", err, out)
	}
}

// A worker reports to the session that its environment names, which can be from before a clear.
// Its reports leave the other workers with the session that the Claude Code has now.
func TestWorkerReportFromBeforeAClearMovesNoOther(t *testing.T) {
	store := workersOf(t, "s1")
	startWorker(t, "orchestrator")
	inherited, err := projWorker("parent")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s2")
	startWorker(t, "fresh")
	t.Setenv(worker.ParentEnv, strings.TrimSpace(inherited))
	startWorker(t, "nested")
	parents := func() string {
		workers, _ := store.List()
		var all []string
		for _, w := range workers {
			all = append(all, w.ID+"="+w.Parent.Session)
		}
		return strings.Join(all, " ")
	}
	if got := parents(); got != "orchestrator=s2 fresh=s2 nested=s1" {
		t.Errorf("after a report with the session from before the clear: %s", got)
	}
	// The next report from the session itself takes the nested one along.
	t.Setenv(worker.ParentEnv, "")
	startWorker(t, "last")
	if got := parents(); got != "orchestrator=s2 fresh=s2 nested=s2 last=s2" {
		t.Errorf("after the next report from the session: %s", got)
	}
}

// A worker whose session was resumed and then cleared starts one of its own. That one is on the
// session too, and so is one that goes to tmux with what "proj worker parent" says.
func TestWorkerOfAWorkerAfterAResumeAndAClear(t *testing.T) {
	store := workersOf(t, "s1")
	startWorker(t, "orchestrator")
	inherited, err := projWorker("parent")
	if err != nil {
		t.Fatal(err)
	}
	claude := sleeper(t).Process.Pid
	look := func(session string) string {
		return workersOn(store, map[string]sessions.OpenSession{session: {Pane: "block:b2", PID: claude, Claude: session}})
	}
	look("s1")
	look("s2")
	t.Setenv(worker.ParentEnv, strings.TrimSpace(inherited))
	t.Setenv(worker.IDEnv, "orchestrator")
	startWorker(t, "nested")
	named, err := projWorker("parent")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(worker.ParentEnv, "")
	t.Setenv(worker.IDEnv, "")
	if out, err := projWorker("start", "tmux", "--parent", strings.TrimSpace(named)); err != nil {
		t.Fatal(err, out)
	}
	if got := look("s2"); got != "s2: nested working, s2: orchestrator working, s2: tmux working" {
		t.Errorf("on the board: %s", got)
	}
}

// The list is one line for each worker, whatever the session that it was reported for is
// called, and has its times in the time zone of whoever reads it.
func TestWorkerListIsSafeToPrintAndLocal(t *testing.T) {
	workersOf(t, "s1")
	if out, err := projWorker("start", "x", "--parent", "session:s\x1b[2J\n1,block:b\x1b]0;t\x07\u202e1"); err != nil {
		t.Fatal(err, out)
	}
	out, err := projWorker("list")
	if err != nil || strings.Count(out, "\n") != 2 || strings.ContainsAny(out, "\x1b\x07\u202e") {
		t.Errorf("the list is %q, %v", out, err)
	}
	now := time.Now()
	_, offset := now.Zone()
	away := now.In(time.FixedZone("away", offset+3*60*60))
	if got, want := ends(worker.Worker{Until: away}), "at "+now.Format(time.TimeOnly); got != want {
		t.Errorf("a worker that was reported in another time zone ends %q, want %q", got, want)
	}
	later := now.Add(90 * time.Hour)
	if got, want := ends(worker.Worker{Until: later}), "at "+later.Format(time.DateTime); got != want {
		t.Errorf("a worker that lasts for days ends %q, want %q", got, want)
	}
}

func TestWorkerCompletesStates(t *testing.T) {
	for _, command := range []string{"start", "set"} {
		if out, err := projWorker("__complete", command, "x", "--state", ""); err != nil || !strings.HasPrefix(out, "working\nblocked\nidle\n:4\n") {
			t.Errorf("%s --state offers %q, %v", command, out, err)
		}
	}
}

// What "proj worker run" takes is a command, which is often a script in the folder.
func TestWorkerRunCompletesItsCommand(t *testing.T) {
	for _, args := range [][]string{{"run", "./run-w"}, {"run", "--title", "x", "--", "./run-w"}, {"run", "--", "make", "./run-w"}} {
		if out, err := projWorker(append([]string{"__complete"}, args...)...); err != nil || !strings.HasPrefix(out, ":0\n") {
			t.Errorf("%q offers %q, %v; want the files of the shell", args, out, err)
		}
	}
}

func TestWorkerFlagsOfferNoFiles(t *testing.T) {
	for command, flags := range map[string]string{
		"run":     "--parent --id --title --model",
		"start x": "--parent --title --note --model --pid --ttl",
		"set x":   "--title --note --ttl",
	} {
		for flag := range strings.FieldsSeq(flags) {
			args := append(append([]string{"__complete"}, strings.Fields(command)...), flag, "")
			if out, err := projWorker(args...); err != nil || !strings.HasPrefix(out, ":4\n") {
				t.Errorf("%s %s offers %q, %v; want nothing", command, flag, out, err)
			}
		}
	}
}

func TestWorkerSetGivesMoreTime(t *testing.T) {
	store := workersOf(t, "s1")
	must := func(args ...string) worker.Worker {
		t.Helper()
		if out, err := projWorker(args...); err != nil {
			t.Fatal(args, err, out)
		}
		w, err := store.Change(args[1], func(*worker.Worker) {})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	was := must("start", "far", "--title", "train", "--state", "blocked", "--note", "a key", "--model", "Opus", "--ttl", "1m")
	now := must("set", "far", "--ttl", "2h")
	if left := time.Until(now.Until); left < 119*time.Minute || left > 2*time.Hour {
		t.Errorf("it lasts %v more", left)
	}
	// The rest stays, unlike with another start.
	now.Until = was.Until
	if now != was {
		t.Errorf("it was %+v and is %+v", was, now)
	}
	if w := must("start", "open"); !w.Until.IsZero() {
		t.Errorf("without a --ttl it ends at %v", w.Until)
	} else if w = must("set", "open", "--ttl", "1h"); w.Until.IsZero() {
		t.Error("one without an end gets none")
	}

	was = must("start", "near", "--pid", strconv.Itoa(os.Getpid()))
	for want, args := range map[string][]string{
		"ends with its process": {"set", "near", "--ttl", "1h", "--note", "x"},
		"a time to come":        {"set", "far", "--ttl", "-1m"},
	} {
		if out, err := projWorker(args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v\n%s", args, err, out)
		}
	}
	if now := must("set", "near", "--title", was.Title); now != was {
		t.Errorf("the refused change left %+v, want %+v", now, was)
	}
}
