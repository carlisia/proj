// Package claude reads the transcripts that Claude Code keeps of its sessions.
package claude

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// ErrNoTranscript means Claude Code holds no transcript for a session, so the session
// cannot be resumed.
var ErrNoTranscript = errors.New("no transcript for this session")

var nonAlphanumeric = regexp.MustCompile(`[^A-Za-z0-9]`)

// SessionDir returns the directory a session was started in, which is where Claude Code
// must run to resume it. The result is empty when the transcript does not name one.
func SessionDir(session string) (string, error) {
	path, err := transcript(session)
	if err != nil {
		return "", err
	}
	return startDir(path)
}

func transcript(session string) (string, error) {
	config := os.Getenv("CLAUDE_CONFIG_DIR")
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		config = filepath.Join(home, ".claude")
	}
	found, err := filepath.Glob(filepath.Join(config, "projects", "*", session+".jsonl"))
	if err != nil {
		return "", err
	}
	if len(found) == 0 {
		return "", ErrNoTranscript
	}
	return found[0], nil
}

// startDir reads a transcript's entries for the directory it is filed under. An entry's
// cwd follows the session's cd commands, and the transcript's folder is named after the
// start directory with every non-alphanumeric character replaced by "-", so the entry
// whose cwd encodes to that name is the one. When none does, the first cwd is returned.
func startDir(transcript string) (string, error) {
	f, err := os.Open(transcript)
	if err != nil {
		return "", err
	}
	defer f.Close()

	folder := filepath.Base(filepath.Dir(transcript))
	first := ""
	dec := json.NewDecoder(f)
	for {
		var entry struct {
			Cwd string `json:"cwd"`
		}
		err := dec.Decode(&entry)
		// A session that is still running can leave its last line half written.
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return first, nil
		}
		if err != nil {
			return "", err
		}
		if entry.Cwd == "" {
			continue
		}
		if nonAlphanumeric.ReplaceAllString(entry.Cwd, "-") == folder {
			return entry.Cwd, nil
		}
		if first == "" {
			first = entry.Cwd
		}
	}
}
