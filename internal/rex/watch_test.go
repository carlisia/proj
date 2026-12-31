package rex

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// watched is a made-up rex command for a Watcher. The command that stays up does at each look
// what the file "mode" says: it serves, it fails, it hangs, it ends, or it has much to say. One that started
// before the file "server" changed has lost its server, and fails.
type watched struct {
	t   *testing.T
	dir string
}

func watchedWorld(t *testing.T) watched {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
cd "` + dir + `" || exit
echo "$2" >>starts
server=$(cat server)
if [ "$2" = --json ]; then
  [ ! -e hangs ] || exec sleep 30
  echo '{"sessions":1,"panes":[{"claude":"id1"}]}'
  exit
fi
while read -r _; do
  mode=$(cat mode)
  [ "$server" = "$(cat server)" ] || mode=fail
  case $mode in
  serve) echo '{"found":{"sessions":1,"panes":[{"claude":"id1"}]}}' ;;
  fail) echo '{"failed":"the connection is lost"}' ;;
  hang) exec sleep 30 ;;
  end) exit 1 ;;
  chat) printf 'a warning\n\nof many\nlines\n'; exec sleep 30 ;;
  esac
done
`
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	w := watched{t, dir}
	w.set("mode", "serve")
	w.set("server", "1")
	return w
}

func (w watched) set(file, text string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.dir, file), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// look makes one look, which has to find the session, and returns the commands that it started:
// "--args" for the one that stays up, and "--json" for one of the look's own.
func (w watched) look(watcher *Watcher) string {
	w.t.Helper()
	w.set("starts", "")
	if got, err := watcher.OpenSessions(); err != nil || len(got) != 1 {
		w.t.Fatalf("got %+v, %v; want one session", got, err)
	}
	starts, err := os.ReadFile(filepath.Join(w.dir, "starts"))
	if err != nil {
		w.t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(starts)), " ")
}

// A command whose server has ended goes on to answer, and fails at every look. Another one
// takes its place.
func TestWatcherAfterTheServerRestarts(t *testing.T) {
	world, watcher := watchedWorld(t), new(Watcher)
	defer watcher.Close()
	for i, want := range []string{"--args", "", "--json", "--args", ""} {
		if i == 2 {
			world.set("server", "2")
		}
		if got := world.look(watcher); got != want {
			t.Errorf("look %d started %q, want %q", i, got, want)
		}
	}
}

// A command that ends or fails before it has found anything is not started at every look, and
// not given up for good.
func TestWatcherTriesAgain(t *testing.T) {
	was := leastRest
	t.Cleanup(func() { leastRest = was })
	for _, mode := range []string{"end", "fail"} {
		t.Run(mode, func(t *testing.T) {
			leastRest = time.Hour
			world, watcher := watchedWorld(t), new(Watcher)
			defer watcher.Close()
			world.set("mode", mode)
			if got := world.look(watcher); got != "--args --json" {
				t.Errorf("the first look started %q", got)
			}
			if got := world.look(watcher); got != "--json" {
				t.Errorf("the look after it started %q, want only a command of its own", got)
			}
			watcher.again = time.Now()
			if got := world.look(watcher); got != "--args --json" || watcher.rest != 2*time.Hour {
				t.Errorf("after the wait: started %q and waits %v, want another try and twice the wait", got, watcher.rest)
			}
			watcher.again = time.Now()
			world.set("mode", "serve")
			if got := world.look(watcher); got != "--args" {
				t.Errorf("once the command works, the look started %q", got)
			}
			if got := world.look(watcher); got != "" {
				t.Errorf("the look after that started %q, want nothing", got)
			}
		})
	}
}

// A command that says more than its one answer is ended, and what read it ends too.
func TestWatcherLeavesNoReader(t *testing.T) {
	was := leastRest
	t.Cleanup(func() { leastRest = was })
	leastRest = 0
	world, watcher := watchedWorld(t), new(Watcher)
	defer watcher.Close()
	world.set("mode", "chat")
	before := runtime.NumGoroutine()
	for range 5 {
		if got := world.look(watcher); got != "--args --json" {
			t.Fatalf("the look started %q", got)
		}
	}
	for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d goroutines, and %d before the looks", runtime.NumGoroutine(), before)
		}
	}
}

// Close does not wait for a Rex that hangs, whichever command the look waits for, nor for a look
// that has not had its turn.
func TestCloseEndsALookThatHangs(t *testing.T) {
	for _, mode := range []string{"hang", "end"} {
		t.Run(mode, func(t *testing.T) {
			world, watcher := watchedWorld(t), new(Watcher)
			world.look(watcher)
			world.set("mode", mode)
			world.set("hangs", "")
			looked := make(chan error, 2)
			for range 2 {
				go func() { _, err := watcher.OpenSessions(); looked <- err }()
				time.Sleep(300 * time.Millisecond)
			}
			began := time.Now()
			watcher.Close()
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("Close took %v", took)
			}
			for range 2 {
				if err := <-looked; err == nil {
					t.Error("a look that was ended has no error")
				}
			}
			if watcher.cmd != nil {
				t.Error("the command is still there")
			}
		})
	}
}
