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

// Block is a terminal pane and the Rex session that holds it.
type Block struct{ ID, Session string }

// FindClaude returns the pane in which the given Claude Code session is running, or nil
// when no pane reports it.
func FindClaude(claudeSession string) (*Block, error) {
	var list struct {
		Sessions []struct {
			ID string `json:"session_id"`
		} `json:"sessions"`
	}
	if err := query(&list, "ls", "--json"); err != nil {
		return nil, err
	}
	for _, s := range list.Sessions {
		var blocks struct {
			Blocks []struct {
				ID      string `json:"block_id"`
				Creator string `json:"creator_name"`
			} `json:"blocks"`
		}
		if err := query(&blocks, "block", "ls", "-s", s.ID, "--json"); err != nil {
			return nil, err
		}
		for _, b := range blocks.Blocks {
			if b.Creator != "com.superlogical.terminal" {
				continue
			}
			var resume struct {
				Records []struct {
					Command []string `json:"command"`
				} `json:"records"`
			}
			// A pane that closed after the listing has nothing to find.
			if query(&resume, "block", "call", "-s", s.ID, "-b", b.ID, "program_resume_records") != nil {
				continue
			}
			for _, r := range resume.Records {
				if slices.Contains(r.Command, claudeSession) {
					return &Block{ID: b.ID, Session: s.ID}, nil
				}
			}
		}
	}
	return nil, nil
}

// Focus brings a pane to the front of its session, and shows that session in the Rex app
// when it is not the one this process runs in.
func Focus(b Block) error {
	if _, err := run("focus", "-s", b.Session, b.ID); err != nil {
		return err
	}
	var here struct {
		Session string `json:"session_id"`
	}
	if err := query(&here, "whoami", "--json"); err != nil {
		return err
	}
	if here.Session == b.Session {
		return nil
	}
	if _, err := run("do", "session.select", "session_id="+b.Session); err != nil {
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
