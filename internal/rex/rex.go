// Package rex drives the Rex terminal multiplexer through its command-line tool.
package rex

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/lock"
)

// errNotFound means that Rex knows no such session or pane.
var errNotFound = errors.New("not found")

// Available reports whether this process runs in a Rex terminal.
func Available() bool { return os.Getenv("REX_BLOCK") != "" }

// Pane is a terminal pane that runs a Claude Code session.
type Pane struct {
	ID      string
	Session string // the Rex session that holds the pane
	Label   string

	// State is what Claude Code reports: idle, working, blocked, done or error. It is empty
	// when there is no report.
	State string

	// Message goes with the state. For a blocked session it is what Claude Code asks for,
	// such as "approve Bash: go test".
	Message string

	Since time.Time // when the state was reported
}

// ClaudePanes returns the panes that run Claude Code, keyed by Claude Code session ID. It
// fails when it cannot look into every pane, because a session that is left out looks like
// one that is not open.
func ClaudePanes() (map[string]Pane, error) {
	var list struct {
		Sessions []struct {
			ID string `json:"session_id"`
		} `json:"sessions"`
	}
	if err := query(&list, "ls", "--json"); err != nil {
		return nil, err
	}
	if len(list.Sessions) == 0 {
		return nil, errors.New("rex ls: no sessions, not even the one this runs in")
	}
	panes := map[string]Pane{}
	for _, s := range list.Sessions {
		var blocks struct {
			Blocks []struct {
				ID      string `json:"block_id"`
				Creator string `json:"creator_name"`
				Label   string `json:"label"`
			} `json:"blocks"`
		}
		// A session or pane that closed after it was listed has nothing to report.
		err := query(&blocks, "block", "ls", "-s", s.ID, "--json")
		if errors.Is(err, errNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, b := range blocks.Blocks {
			if b.Creator != "com.superlogical.terminal" {
				continue
			}
			id, err := claudeSession(s.ID, b.ID)
			if err != nil && !errors.Is(err, errNotFound) {
				return nil, err
			}
			if id != "" {
				pane := Pane{ID: b.ID, Session: s.ID, Label: strings.Join(strings.Fields(ansi.Strip(b.Label)), " ")}
				pane.readStatus()
				panes[id] = pane
			}
		}
	}
	return panes, nil
}

// claudeSession returns the Claude Code session running in a pane, or "". It comes from the
// command that Rex would resume the session with.
func claudeSession(session, block string) (string, error) {
	var resume struct {
		Records []struct {
			Program string   `json:"program"`
			Command []string `json:"command"`
		} `json:"records"`
	}
	if err := query(&resume, "block", "call", "-s", session, "-b", block, "program_resume_records"); err != nil {
		return "", err
	}
	for _, r := range resume.Records {
		if i := slices.Index(r.Command, "--resume"); r.Program == "claude" && i >= 0 && i+1 < len(r.Command) {
			return r.Command[i+1], nil
		}
	}
	return "", nil
}

// readStatus fills in what Claude Code reports, if anything.
func (p *Pane) readStatus() {
	var status struct {
		Records []struct {
			State   string    `json:"state"`
			Message string    `json:"msg"`
			App     string    `json:"effective_app"`
			Updated time.Time `json:"updated_at"`
		} `json:"records"`
	}
	if query(&status, "block", "call", "-s", p.Session, "-b", p.ID, "program_status") != nil {
		return
	}
	for _, r := range status.Records {
		if r.App == "claude-code" {
			p.State, p.Since = r.State, r.Updated
			p.Message = strings.Join(strings.Fields(ansi.Strip(r.Message)), " ")
			return
		}
	}
}

// Focus brings a pane to the front of its session, and shows that session in the Rex app
// when it is not the one this process runs in.
func Focus(p Pane) error {
	if _, err := run("focus", "-s", p.Session, p.ID); err != nil {
		return err
	}
	var here struct {
		Session string `json:"session_id"`
	}
	if err := query(&here, "whoami", "--json"); err != nil {
		return err
	}
	if here.Session == p.Session {
		return nil
	}
	if _, err := run("do", "session.select", "session_id="+p.Session); err != nil {
		return fmt.Errorf("the tab is focused in another Rex session, which could not be shown: %w", err)
	}
	return nil
}

// OpenTab runs a command in a new tab. The tab drops to the user's shell when the command
// exits.
func OpenTab(label, cwd string, command []string) error {
	args := []string{
		"window", "new", label, "-c", cwd, "--",
		"/bin/sh", "-c", `"$@"; exec "${SHELL:-/bin/sh}" -l`, "sh",
	}
	_, err := run(append(args, command...)...)
	return err
}

// Float shows or hides a floating pane, known by its label. The pane runs a command and
// closes when the command exits. A session has one such pane at most: when it belongs to
// another tab, it is closed and a new one opens over the current tab. Calls take turns, so
// that each one sees the pane that the one before it opened.
func Float(label string, command []string, env map[string]string) error {
	turn, err := lock.Named("float " + label)
	if err != nil {
		return err
	}
	defer turn.Close()
	var view struct {
		Active  string `json:"active_window_id"`
		Windows []struct {
			ID     string  `json:"window_id"`
			Layers []layer `json:"layers"`
		} `json:"windows"`
	}
	session := os.Getenv("REX_BLOCK")
	if err := query(&view, "api", "call", "-s", session, "session.view"); err != nil {
		return err
	}
	for _, w := range view.Windows {
		for _, l := range w.Layers {
			if !l.floats(label) {
				continue
			}
			if w.ID != view.Active {
				if err := call("session.close_layer", map[string]any{"layer_id": l.ID}); err != nil {
					return err
				}
				continue
			}
			state := map[string]any{"layer_id": l.ID, "state": "minimized"}
			if l.State == "minimized" {
				state["state"], state["focus"] = "normal", true
			}
			return call("session.set_layer_state", state)
		}
	}
	return call("session.new_layer", map[string]any{
		"bounds": []float64{0.05, 0.08, 0.9, 0.84},
		"focus":  true,
		"layout": map[string]any{"block": map[string]any{
			"flavor":  "com.superlogical.terminal.shell",
			"label":   label,
			"options": map[string]any{"command": command, "env": env},
		}},
	})
}

type layer struct {
	ID     string `json:"layer_id"`
	Kind   string `json:"kind"`
	State  string `json:"state"` // "minimized", or empty
	Blocks []struct {
		Label string `json:"label"`
	} `json:"blocks"`
}

// floats reports whether the layer is a floating pane with a label. Rex configurations can
// put a prefix such as "A2 - " before the label.
func (l layer) floats(label string) bool {
	return l.Kind == "floating" && len(l.Blocks) == 1 &&
		(l.Blocks[0].Label == label || strings.HasSuffix(l.Blocks[0].Label, " - "+label))
}

// call runs a method of Rex's API on the current session.
func call(method string, input map[string]any) error {
	args, err := json.Marshal(input)
	if err != nil {
		return err
	}
	_, err = run("api", "call", "-s", os.Getenv("REX_BLOCK"), method, string(args))
	return err
}

func query(into any, args ...string) error {
	out, err := run(args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, into); err != nil {
		return fmt.Errorf("rex %s: %w", args[0], err)
	}
	return nil
}

// exitNotFound is the exit code of the rex command for a target that does not exist.
const exitNotFound = 3

func run(args ...string) ([]byte, error) {
	out, err := exec.Command("rex", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if exit.ExitCode() == exitNotFound {
			return nil, fmt.Errorf("rex %s: %w", args[0], errNotFound)
		}
		return nil, fmt.Errorf("rex %s: %s", args[0], strings.TrimSpace(string(exit.Stderr)))
	}
	return out, err
}
