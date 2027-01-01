package claude

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// standIn starts a process that only has to be there, and ends it with the test.
func standIn(t *testing.T, command ...string) *exec.Cmd {
	t.Helper()
	process := exec.Command(command[0], command[1:]...)
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = process.Process.Kill()
		_ = process.Wait()
	})
	return process
}

// beganAt returns when a process began as a record of Claude Code writes it, moved by some seconds.
func beganAt(t *testing.T, pid int, moved time.Duration) string {
	t.Helper()
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		t.Fatal(err)
	}
	return time.Unix(info.Proc.P_starttime.Sec, 0).Add(moved).UTC().Format(heldSince)
}

func TestHolderOf(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if holder, held := HolderOf("alive"); held {
		t.Errorf("without the folder of the records: %+v", holder)
	}
	alive, ended, gone := standIn(t, "/bin/sleep", "60"), standIn(t, "/usr/bin/true"), exec.Command("/usr/bin/true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	// A process that has ended stays, with its ID, until its parent asks how it ended.
	for began := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if _, _, _, there := liveProcess(ended.Process.Pid); !there {
			break
		} else if time.Since(began) > 10*time.Second {
			t.Fatal("the process that was to end is still alive")
		}
	}
	record := func(name string, pid int, session, rest string) {
		t.Helper()
		text := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"cwd":"/work/tides","kind":"interactive"%s}`, pid, session, rest)
		if err := os.MkdirAll(filepath.Join(config, "sessions"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(config, "sessions", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	since := func(pid int, moved time.Duration) string {
		return fmt.Sprintf(`,"procStart":%q`, beganAt(t, pid, moved))
	}
	pid := alive.Process.Pid
	own := fmt.Sprintf("%d.json", pid)
	for name, tt := range map[string]struct {
		file    string
		pid     int
		rest    string
		session string // the one that is asked for
		held    bool
	}{
		"a live process":                          {own, pid, since(pid, 0), "the one", true},
		"another session":                         {own, pid, since(pid, 0), "another", false},
		"no session":                              {own, pid, since(pid, 0), "", false},
		"an ID that another program has now":      {own, pid, since(pid, -10*time.Second), "the one", false},
		"one second off":                          {own, pid, since(pid, time.Second), "the one", false},
		"a record that does not say when":         {own, pid, "", "the one", false},
		"a time that cannot be read":              {own, pid, `,"procStart":"yesterday"`, "the one", false},
		"a time that is no text":                  {own, pid, `,"procStart":1798760000`, "the one", false},
		"the file of another process":             {"1.json", pid, since(pid, 0), "the one", false},
		"a process that has ended":                {fmt.Sprintf("%d.json", ended.Process.Pid), ended.Process.Pid, since(ended.Process.Pid, 0), "the one", false},
		"a process that is gone":                  {fmt.Sprintf("%d.json", gone.Process.Pid), gone.Process.Pid, `,"procStart":"Thu Dec 31 23:36:54 2026"`, "the one", false},
		"no process":                              {"0.json", 0, `,"procStart":"Thu Dec 31 23:36:54 2026"`, "the one", false},
		"a damaged record":                        {own, pid, since(pid, 0) + `,`, "the one", false},
		"a record that is there beside a damaged": {own, pid, since(pid, 0), "the one", true},
	} {
		t.Run(name, func(t *testing.T) {
			files, _ := filepath.Glob(filepath.Join(config, "sessions", "*"))
			for _, file := range files {
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
			}
			record(tt.file, tt.pid, "the one", tt.rest)
			if strings.Contains(name, "beside") {
				record("7.json", 7, "the one", `,`)
				if err := os.Mkdir(filepath.Join(config, "sessions", "8.json"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			holder, held := HolderOf(tt.session)
			if held != tt.held {
				t.Fatalf("held = %v, want %v: %+v", held, tt.held, holder)
			}
			if held && (holder.PID != pid || holder.Dir != "/work/tides" || holder.Stopped) {
				t.Errorf("holder = %+v", holder)
			}
		})
	}
}

// A process that ctrl+z stopped still has its session open.
func TestHolderOfAProcessThatIsStopped(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	stopped := standIn(t, "/bin/sleep", "60")
	if err := stopped.Process.Signal(unix.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf(`{"pid":%d,"sessionId":"s","cwd":"/w","procStart":%q}`, stopped.Process.Pid, beganAt(t, stopped.Process.Pid, 0))
	if err := os.MkdirAll(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "sessions", fmt.Sprintf("%d.json", stopped.Process.Pid)), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for began := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		holder, held := HolderOf("s")
		if held && holder.Stopped {
			return
		}
		if time.Since(began) > 10*time.Second {
			t.Fatalf("held = %v, holder = %+v; want one that is stopped", held, holder)
		}
	}
}

// Two programs that were started in one pane have one terminal, and no other process has it.
func TestHolderSharesTerminal(t *testing.T) {
	const script = "/usr/bin/script"
	if _, err := os.Stat(script); err != nil {
		t.Skip("no command that gives a process a terminal of its own")
	}
	// script runs a shell in a new terminal. The shell prints its own ID and that of a process beside it.
	inOne := exec.Command(script, "-q", "/dev/null", "/bin/sh", "-c", "/bin/sleep 60 & echo $$ $!; wait")
	keys, err := inOne.StdinPipe() // script ends what it runs when it can read no more keys
	if err != nil {
		t.Fatal(err)
	}
	said, err := inOne.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := inOne.Start(); err != nil {
		t.Fatal(err)
	}
	var shell, beside int
	t.Cleanup(func() {
		if beside > 0 {
			_ = unix.Kill(beside, unix.SIGKILL)
		}
		_ = keys.Close()
		_ = inOne.Process.Kill()
		_ = inOne.Wait()
	})
	line, _ := bufio.NewReader(said).ReadString('\n')
	if _, err := fmt.Sscan(line, &shell, &beside); err != nil {
		t.Fatalf("the shell said %q: %v", line, err)
	}
	other := standIn(t, "/bin/sleep", "60")
	_, terminal, _, alive := liveProcess(shell)
	if !alive || terminal <= 0 {
		t.Fatalf("the shell in the terminal: alive = %v, terminal = %d", alive, terminal)
	}
	holder := Holder{PID: shell, terminal: terminal}
	for name, tt := range map[string]struct {
		pid  int
		want bool
	}{
		"a process beside it in the terminal": {beside, true},
		"itself":                              {shell, true},
		"a process elsewhere":                 {other.Process.Pid, false},
		"no process":                          {0, false},
	} {
		if got := holder.SharesTerminal(tt.pid); got != tt.want {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
	// Two processes without a terminal share none.
	_, none, _, _ := liveProcess(other.Process.Pid)
	if (Holder{PID: other.Process.Pid, terminal: none}).SharesTerminal(standIn(t, "/bin/sleep", "60").Process.Pid) && none <= 0 {
		t.Error("two processes that have no terminal share one")
	}
}
