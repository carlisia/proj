package rex

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Watcher answers Panes again and again through one rex command that it keeps running, because
// starting the rex command takes longer than its answer. Whatever goes wrong with that
// command, the look is made by a rex command of its own, as Panes makes it. It is ready to
// use with a Program.
type Watcher struct {
	Program Program // set before the first look, and left as it is

	mu      sync.Mutex
	script  string // panesScript when empty
	cmd     *exec.Cmd
	ask     io.WriteCloser
	answers chan []byte // one line for each look, closed when the command has ended
	served  bool        // whether the command has found anything since it started

	// A command that ends before it has found anything is not started again until a time, and
	// each one after it that does so makes the wait twice as long.
	again time.Time
	rest  time.Duration

	ending sync.Mutex         // guards looks and end, and is held for a moment alone
	looks  context.Context    // that of every look which began since the last Close; nil before one
	end    context.CancelFunc // ends looks
}

// leastRest is how long the Watcher goes without a command the first time that one ended
// before it had found anything.
var leastRest = time.Minute

// watching wraps a script that returns what it found, so that it runs once for each line it
// is sent and answers with one line: what it found, or how it failed.
const watching = `
local encode, read, write = rex.json.encode, io.read, io.write
local function look()
%s
end
while read("*l") do
  local ok, found = pcall(look)
  write(encode(ok and {found = found} or {failed = tostring(found)}), "\n")
  io.stdout:flush()
end
`

// Panes is Panes of the package, for its Program.
func (w *Watcher) Panes() ([]Pane, error) {
	// Taken before the turn, so that Close ends a look that still waits for that.
	ctx := w.begin()
	w.mu.Lock()
	defer w.mu.Unlock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	script := cmp.Or(w.script, panesScript)
	if found, ok := w.look(ctx, script); ok {
		return readPanes(found, w.Program)
	}
	panes, err := findPanesWithin(ctx, w.Program, script)
	if err == nil {
		// The command failed where another one does not. One whose server has ended does so at
		// every look, also when there is a server again.
		w.stop()
	}
	return panes, err
}

// begin returns the context of a look that begins now.
func (w *Watcher) begin() context.Context {
	w.ending.Lock()
	defer w.ending.Unlock()
	if w.looks == nil {
		w.looks, w.end = context.WithCancel(context.Background())
	}
	return w.looks
}

// Close ends the rex command, and every look that waits for an answer or for its turn. The
// Watcher starts another command at its next look.
func (w *Watcher) Close() {
	w.ending.Lock()
	if w.end != nil {
		w.end()
	}
	w.looks, w.end = nil, nil
	w.ending.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.served = true
	w.stop()
}

// look asks the command for one look. It is false when the command has no answer to give, or
// the script failed.
func (w *Watcher) look(ctx context.Context, script string) (found []byte, ok bool) {
	if w.cmd == nil && (time.Now().Before(w.again) || !w.start(script)) {
		return nil, false
	}
	if _, err := io.WriteString(w.ask, "\n"); err != nil {
		w.stop()
		return nil, false
	}
	limit := time.NewTimer(callLimit)
	defer limit.Stop()
	select {
	case line, open := <-w.answers:
		var answer struct {
			Found  json.RawMessage `json:"found"`
			Failed *string         `json:"failed"`
		}
		if !open || json.Unmarshal(line, &answer) != nil || answer.Found == nil && answer.Failed == nil {
			w.stop()
			return nil, false
		}
		w.served = w.served || answer.Found != nil
		return answer.Found, answer.Found != nil
	case <-limit.C:
		w.stop()
		return nil, false
	case <-ctx.Done(): // Close stops the command
		return nil, false
	}
}

func (w *Watcher) start(script string) bool {
	args, env, err := lookingAtPanes(w.Program)
	if err != nil {
		return false
	}
	cmd := exec.Command("rex", "do", "--args", args, "-e", fmt.Sprintf(watching, script))
	cmd.Env = env
	ask, err := cmd.StdinPipe()
	if err != nil {
		return false
	}
	out, in, err := os.Pipe()
	if err != nil {
		return false
	}
	cmd.Stdout = in
	err = cmd.Start()
	_ = in.Close()
	if err != nil {
		_ = out.Close()
		return false
	}
	answers := make(chan []byte, 1)
	go func() {
		defer close(answers)
		defer out.Close()
		lines := bufio.NewReader(out)
		for {
			line, err := lines.ReadBytes('\n')
			if err != nil {
				return
			}
			select {
			case answers <- line:
			default: // more lines than looks, so none of them can be told to be the answer
				return
			}
		}
	}()
	w.cmd, w.ask, w.answers, w.served = cmd, ask, answers, false
	return true
}

// stop ends the command, if there is one.
func (w *Watcher) stop() {
	if w.cmd == nil {
		return
	}
	if w.served {
		w.rest = 0
	} else {
		w.rest = max(leastRest, 2*w.rest)
		w.again = time.Now().Add(w.rest)
	}
	_ = w.ask.Close()
	_ = w.cmd.Process.Kill()
	_ = w.cmd.Wait()
	w.cmd, w.ask, w.answers = nil, nil, nil
}
