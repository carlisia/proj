package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// talk is one rex command that calls methods of Rex's API, one after another, on the Rex session
// that it was started for or on the one that the input of a call names, because starting the rex
// command takes longer than all of their answers.
type talk struct {
	ask     *json.Encoder
	answers *json.Decoder
}

// calling is the script of a talk: each line that it is sent names a method, and it answers with
// what the method returned, or how it failed. The methods for clients take no Rex session, or go by
// one to leave clients out.
const calling = `
for line in io.lines() do
  local ask = rex.json.decode(line)
  if not ask.method:find("^client%.") then ask.input.session_id = ask.input.session_id or rex.session_id end
  local found, err = rex.call(ask.method, ask.input)
  io.write(rex.json.encode(err and {failed = err} or {found = found}), "\n")
  io.stdout:flush()
end
`

// errSilent is the error of a call that got no answer, because the rex command has ended.
var errSilent = errors.New("no answer")

// call calls a method, and reads what it returns into a value unless that is nil.
func (t *talk) call(method string, input map[string]any, into any) error {
	var answer struct {
		Found  json.RawMessage `json:"found"`
		Failed string          `json:"failed"`
	}
	// A command that has ended takes no question and gives no answer: talking says why.
	if t.ask.Encode(map[string]any{"method": method, "input": input}) != nil {
		return errSilent
	}
	if err := t.answers.Decode(&answer); errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) {
		return errSilent
	} else if err != nil {
		return fmt.Errorf("rex api: %w", err)
	}
	switch {
	case strings.Contains(answer.Failed, "code=not_found"), strings.Contains(answer.Failed, "code=session_not_found"):
		return fmt.Errorf("rex api: %w", errNotFound)
	case answer.Failed != "":
		return fmt.Errorf("rex api: Error: %s", answer.Failed)
	case into == nil || answer.Found == nil:
		return nil
	}
	if err := json.Unmarshal(answer.Found, into); err != nil {
		return fmt.Errorf("rex api: %w", err)
	}
	return nil
}

// talking starts a talk with the current Rex session for a function, and ends it at callLimit or
// once the function returns.
func talking(does func(*talk) error) error { return talkingTo(os.Getenv("REX_BLOCK"), does) }

// talkingTo is talking with another Rex session, by its ID or that of a pane in it.
func talkingTo(session string, does func(*talk) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), callLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "rex", "do", "-s", session, "-e", calling)
	cmd.WaitDelay = time.Second
	var said bytes.Buffer
	cmd.Stderr = &said
	ask, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	answers, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// What rex started can hold its output open after rex itself is ended.
	defer context.AfterFunc(ctx, func() { _ = answers.Close() })()
	err = does(&talk{json.NewEncoder(ask), json.NewDecoder(answers)})
	late := ctx.Err() != nil
	_ = ask.Close()
	ended := cmd.Wait()
	if !errors.Is(err, errSilent) {
		return err
	}
	if late {
		return fmt.Errorf("rex api: no answer in %s", callLimit)
	}
	if exit, ok := errors.AsType[*exec.ExitError](ended); ok {
		return failure("api", exit, said.Bytes())
	}
	return fmt.Errorf("rex api: %w", err)
}
