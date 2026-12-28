package rex

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Watcher answers OpenSessions again and again through one rex command that stays up, because
// starting the rex command takes longer than its answer. Whatever goes wrong with that
// command, the look is made by a rex command of its own, as OpenSessions makes it. The zero
// value is ready to use.
type Watcher struct {
	mu      sync.Mutex
	script  string // panesScript when empty
	cmd     *exec.Cmd
	ask     io.WriteCloser
	answers chan []byte // one line for each look, closed when the command has ended
	served  bool        // whether the command has answered since it started
	unfit   bool        // the command ended before its first answer, and is not started again
}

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

// OpenSessions is OpenSessions of the package.
func (w *Watcher) OpenSessions() (map[string]OpenSession, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	script := cmp.Or(w.script, panesScript)
	if found, ok := w.look(script); ok {
		return readSessions(found)
	}
	return findSessions(script)
}

// Close ends the rex command. The Watcher starts another one at its next look.
func (w *Watcher) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.served = true
	w.stop()
}

// look asks the command for one look. It is false when the command has no answer to give, or
// the script failed.
func (w *Watcher) look(script string) (found []byte, ok bool) {
	if w.unfit || w.cmd == nil && !w.start(script) {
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
		w.served = true
		return answer.Found, answer.Found != nil
	case <-limit.C:
		w.stop()
		return nil, false
	}
}

func (w *Watcher) start(script string) bool {
	args, env, err := lookingAtPanes()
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
			answers <- line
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
	w.unfit = w.unfit || !w.served
	_ = w.ask.Close()
	_ = w.cmd.Process.Kill()
	_ = w.cmd.Wait()
	w.cmd, w.ask, w.answers = nil, nil, nil
}
