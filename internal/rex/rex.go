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
)

// Available reports whether this process runs in a Rex terminal.
func Available() bool { return os.Getenv("REX_BLOCK") != "" }

// Pane is a terminal pane that runs a Claude Code session.
type Pane struct {
	ID      string
	Session string // the Rex session that holds the pane

	// State is what Claude Code reports: idle, working, blocked, done or error. It is empty
	// when there is no report.
	State string
}

// ClaudePanes returns the panes that run Claude Code, keyed by Claude Code session ID.
func ClaudePanes() (map[string]Pane, error) {
	var list struct {
		Sessions []struct {
			ID string `json:"session_id"`
		} `json:"sessions"`
	}
	if err := query(&list, "ls", "--json"); err != nil {
		return nil, err
	}
	panes := map[string]Pane{}
	for _, s := range list.Sessions {
		var blocks struct {
			Blocks []struct {
				ID      string `json:"block_id"`
				Creator string `json:"creator_name"`
			} `json:"blocks"`
		}
		// A session or pane that closed after it was listed has nothing to report.
		if query(&blocks, "block", "ls", "-s", s.ID, "--json") != nil {
			continue
		}
		for _, b := range blocks.Blocks {
			if b.Creator != "com.superlogical.terminal" {
				continue
			}
			if id := claudeSession(s.ID, b.ID); id != "" {
				panes[id] = Pane{ID: b.ID, Session: s.ID, State: claudeState(s.ID, b.ID)}
			}
		}
	}
	return panes, nil
}

// claudeSession returns the Claude Code session running in a pane, or "". It comes from the
// command that Rex would resume the session with.
func claudeSession(session, block string) string {
	var resume struct {
		Records []struct {
			Program string   `json:"program"`
			Command []string `json:"command"`
		} `json:"records"`
	}
	if query(&resume, "block", "call", "-s", session, "-b", block, "program_resume_records") != nil {
		return ""
	}
	for _, r := range resume.Records {
		if i := slices.Index(r.Command, "--resume"); r.Program == "claude" && i >= 0 && i+1 < len(r.Command) {
			return r.Command[i+1]
		}
	}
	return ""
}

func claudeState(session, block string) string {
	var status struct {
		Records []struct {
			State string `json:"state"`
			App   string `json:"effective_app"`
		} `json:"records"`
	}
	if query(&status, "block", "call", "-s", session, "-b", block, "program_status") != nil {
		return ""
	}
	for _, r := range status.Records {
		if r.App == "claude-code" {
			return r.State
		}
	}
	return ""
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

// Float runs a command in a pane that floats over the current tab and closes when the
// command exits.
func Float(label string, command []string, env map[string]string) error {
	args, err := json.Marshal(map[string]any{
		"bounds": []float64{0.05, 0.08, 0.9, 0.84},
		"focus":  true,
		"layout": map[string]any{"block": map[string]any{
			"flavor":  "com.superlogical.terminal.shell",
			"label":   label,
			"options": map[string]any{"command": command, "env": env},
		}},
	})
	if err != nil {
		return err
	}
	_, err = run("api", "call", "-s", os.Getenv("REX_BLOCK"), "session.new_layer", string(args))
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

func run(args ...string) ([]byte, error) {
	out, err := exec.Command("rex", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, fmt.Errorf("rex %s: %s", args[0], strings.TrimSpace(string(exit.Stderr)))
	}
	return out, err
}
