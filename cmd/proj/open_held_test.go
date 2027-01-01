package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// held writes the record that Claude Code keeps of a process which has a session open. moved is
// how far the record is off about when the process began, as it is once another program has the ID.
func (w *world) held(pid int, session string, moved time.Duration) {
	w.t.Helper()
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		w.t.Fatal(err)
	}
	began := time.Unix(info.Proc.P_starttime.Sec, 0).Add(moved).UTC().Format("Mon Jan _2 15:04:05 2006")
	w.write(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "sessions", fmt.Sprintf("%d.json", pid)),
		fmt.Sprintf(`{"pid":%d,"sessionId":%q,"cwd":%q,"procStart":%q,"kind":"interactive"}`, pid, session, w.cwd, began))
}

// holder starts a process that stands in for a Claude Code, in no terminal, and returns its ID.
func (w *world) holder() int {
	w.t.Helper()
	self, err := os.Executable()
	if err != nil {
		w.t.Fatal(err)
	}
	process := exec.Command(self)
	process.Env = append(os.Environ(), asSleeper+"=1")
	process.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := process.Start(); err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() {
		_ = process.Process.Kill()
		_ = process.Wait()
	})
	return process.Process.Pid
}

// Claude Code can take longer to show up in Rex than a new tab gets to start in. Its own record
// says that it has the session, and the tab that was made for it is where it runs.
func TestOpenSwitchesToASessionThatIsSlowToShowUp(t *testing.T) {
	for name, fresh := range map[string]bool{"resumed": false, "fresh": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
			if err := w.open(w.p, fresh); err != nil {
				t.Fatal(err)
			}
			w.age(time.Minute)
			p := w.load(w.p.Dir)
			w.held(w.holder(), p.Session, 0)
			w.write(filepath.Join(w.fake, "active"), "w")
			var out strings.Builder
			if err := open(&out, sessions.OpenSessions, p, false); err != nil || out.String() != "P-001 x is already open; switched to its tab\n" {
				t.Errorf("err = %v, out = %q", err, out.String())
			}
			if tabs := w.tabs(); len(tabs) != 1 || w.read("active") != "w-tab1" || w.load(w.p.Dir).Session != p.Session {
				t.Errorf("tabs = %q, the tab in front is %q, and the session is %q, was %q", tabs, w.read("active"), w.load(w.p.Dir).Session, p.Session)
			}
		})
	}
}

// inOneTerminal starts two processes that have one terminal of their own, as two programs that
// were started in one pane, and returns their IDs.
func inOneTerminal(t *testing.T) (first, second int) {
	t.Helper()
	const script = "/usr/bin/script"
	if _, err := os.Stat(script); err != nil {
		t.Skip("no command that gives a process a terminal of its own")
	}
	// script runs a shell in a new terminal. The shell prints its own ID and that of a process beside it.
	shell := exec.Command(script, "-q", "/dev/null", "/bin/sh", "-c", "/bin/sleep 60 & echo $$ $!; wait")
	keys, err := shell.StdinPipe() // script ends what it runs when it can read no more keys
	if err != nil {
		t.Fatal(err)
	}
	said, err := shell.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := shell.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if second > 0 {
			_ = syscall.Kill(second, syscall.SIGKILL)
		}
		_ = keys.Close()
		_ = shell.Process.Kill()
		_ = shell.Wait()
	})
	line, _ := bufio.NewReader(said).ReadString('\n')
	if _, err := fmt.Sscan(line, &first, &second); err != nil {
		t.Fatalf("the shell said %q: %v", line, err)
	}
	// The second is a copy of the shell until it has become the command, and a signal before that can be lost.
	for began := time.Now(); ; time.Sleep(5 * time.Millisecond) {
		info, err := unix.SysctlKinfoProc("kern.proc.pid", second)
		if err == nil && unix.ByteSliceToString(info.Proc.P_comm[:]) == "sleep" {
			return first, second
		}
		if time.Since(began) > 10*time.Second {
			t.Fatalf("the process beside the shell did not start: %v", err)
		}
	}
}

// After ctrl+z in a session and another "claude" in that pane, Rex lists one session for the
// pane, and the other is alive. To open its project goes to that tab and starts nothing.
func TestOpenSwitchesToTheTabOfASessionThatRexDoesNotList(t *testing.T) {
	for name, stopped := range map[string]bool{"stopped": true, "running": false} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			shown, hidden := inOneTerminal(t)
			if stopped {
				if err := syscall.Kill(hidden, syscall.SIGSTOP); err != nil {
					t.Fatal(err)
				}
			}
			w.held(hidden, old, 0)
			look := func() (map[string]sessions.OpenSession, error) {
				all, err := sessions.OpenSessions()
				for id, open := range all {
					open.PID = shown
					all[id] = open
				}
				return all, err
			}
			// Both get what to do with the process, since the tab in front shows another session.
			want := fmt.Sprintf("P-001 x runs behind another session; switched to that tab\n"+
				"Its process is %d: \"fg\" in that tab brings it back when it is stopped, and \"kill %d\" ends it.\n", hidden, hidden)
			var out strings.Builder
			if err := open(&out, look, w.p, false); err != nil {
				t.Fatal(err)
			}
			if out.String() != want {
				t.Errorf("out = %q, want %q", out.String(), want)
			}
			if tabs := w.tabs(); len(tabs) != 0 || w.read("active") != "w-other" || w.read("screen") != "w-other" {
				t.Errorf("tabs = %q, the tab in front is %q, and the app shows %q", tabs, w.read("active"), w.read("screen"))
			}
		})
	}
}

// Rex lists a pane under the session that it would resume there, also after the Claude Code in it
// went on to another session.
func TestOpenSwitchesToTheTabThatRexListsUnderAnotherSession(t *testing.T) {
	w := newWorld(t)
	pid := w.holder()
	w.held(pid, old, 0)
	look := func() (map[string]sessions.OpenSession, error) {
		all, err := sessions.OpenSessions()
		for id, open := range all {
			open.PID = pid
			all[id] = open
		}
		return all, err
	}
	var out strings.Builder
	if err := open(&out, look, w.p, false); err != nil || out.String() != "P-001 x is already open; switched to its tab\n" {
		t.Errorf("err = %v, out = %q", err, out.String())
	}
	if tabs := w.tabs(); len(tabs) != 0 || w.read("active") != "w-other" {
		t.Errorf("tabs = %q, and the tab in front is %q", tabs, w.read("active"))
	}
}

// A session that runs where Rex cannot tell is not started a second time. The error says what to
// do, and then where its process is: the board shows the start of an error that is too long for
// it. The holder of the test has no terminal, as a Claude Code that an editor or an app started.
func TestOpenSaysWhereASessionRunsThatHasNoTab(t *testing.T) {
	silent := func() look {
		looks := 0
		// The first two looks are the ones that find the session not open.
		return func() (map[string]sessions.OpenSession, error) {
			if looks++; looks > 2 {
				return nil, errors.New("no answer")
			}
			return sessions.OpenSessions()
		}
	}
	for name, tt := range map[string]struct {
		pane, tab, where string
		look             look
	}{
		"in Rex":                            {pane: "here", where: ", and Rex lists no tab for it"},
		"in Rex, and its tab has closed":    {pane: "here", tab: "gone", where: ", and Rex lists no tab for it"},
		"in Rex, and its command has ended": {pane: "here", tab: "/bin/zsh", where: ", and Rex lists no tab for it"},
		"outside Rex":                       {},
		"in Rex, which does not answer":     {pane: "here", where: ", and Rex did not answer, so one of your tabs may have it", look: silent()},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if tt.tab != "" {
				w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
				if err := w.open(w.p, false); err != nil {
					t.Fatal(err)
				}
				w.age(time.Minute)
				w.write(filepath.Join(w.fake, "tab"), tt.tab)
				if tt.tab == "gone" {
					if err := os.Remove(filepath.Join(w.fake, "tab")); err != nil {
						t.Fatal(err)
					}
				}
			}
			before := len(w.tabs())
			t.Setenv("REX_BLOCK", tt.pane)
			pid := w.holder()
			w.held(pid, old, 0)
			want := fmt.Sprintf("P-001 x is already running%s: process %d has no terminal, as one that an editor or an app started, "+
				"so end it there, or with \"kill %d\", and open the project again. Its session is open in %s", tt.where, pid, pid, w.cwd)
			if tt.look == nil {
				tt.look = sessions.OpenSessions
			}
			var out strings.Builder
			if err := open(&out, tt.look, w.load(w.p.Dir), false); err == nil || err.Error() != want || out.Len() > 0 {
				t.Errorf("err = %v, out = %q\nwant %s", err, out.String(), want)
			}
			if tabs := w.tabs(); len(tabs) != before {
				t.Errorf("tabs = %q, want the %d from before", tabs, before)
			}
		})
	}
}

// A holder in a terminal that is not a tab of Rex is one to go to.
func TestOpenSendsToTheTerminalOfASessionThatHasNoTab(t *testing.T) {
	w := newWorld(t)
	_, pid := inOneTerminal(t)
	w.held(pid, old, 0)
	want := fmt.Sprintf("P-001 x is already running, and Rex lists no tab for it: go to the terminal of process %d, "+
		"or end it with \"kill %d\" and open the project again. Its session is open in %s", pid, pid, w.cwd)
	var out strings.Builder
	if err := open(&out, sessions.OpenSessions, w.load(w.p.Dir), false); err == nil || err.Error() != want || out.Len() > 0 {
		t.Errorf("err = %v, out = %q\nwant %s", err, out.String(), want)
	}
}

// The record of a process that ended without taking it away must not keep its session shut, also
// when another program has the ID by now.
func TestOpenResumesASessionWhoseRecordIsLeftBehind(t *testing.T) {
	for name, record := range map[string]func(w *world){
		"another program has the ID": func(w *world) { w.held(w.holder(), old, -time.Hour) },
		"the record does not say when": func(w *world) {
			w.write(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "sessions", fmt.Sprintf("%d.json", os.Getpid())),
				fmt.Sprintf(`{"pid":%d,"sessionId":%q,"cwd":"/w"}`, os.Getpid(), old))
		},
		"the record is of another session": func(w *world) { w.held(w.holder(), "22222222-2222-2222-2222-222222222222", 0) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			record(w)
			if err := w.open(w.p, false); err != nil {
				t.Fatal(err)
			}
			if tabs := w.tabs(); len(tabs) != 1 || !strings.HasSuffix(tabs[0], " "+old) {
				t.Errorf("tabs = %q, want the session resumed in one", tabs)
			}
		})
	}
}
