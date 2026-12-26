// Package claude reads what Claude Code keeps of its sessions and the plan's limits.
package claude

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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

// configDir returns the folder where Claude Code keeps its settings and transcripts.
func configDir() (string, error) {
	if config := os.Getenv("CLAUDE_CONFIG_DIR"); config != "" {
		return config, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

// stateFile returns the file where Claude Code keeps its own state. It is inside
// CLAUDE_CONFIG_DIR, but beside the default folder.
func stateFile() (string, error) {
	if config := os.Getenv("CLAUDE_CONFIG_DIR"); config != "" {
		return filepath.Join(config, ".claude.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude.json"), nil
}

func transcript(session string) (string, error) {
	config, err := configDir()
	if err != nil {
		return "", err
	}
	projects := filepath.Join(config, "projects")
	folders, err := os.ReadDir(projects)
	if errors.Is(err, fs.ErrNotExist) {
		// Claude Code makes the folder for its first transcript. Without the one around it,
		// the setting may be wrong, which says nothing about the session.
		if _, err := os.Stat(config); err == nil {
			return "", ErrNoTranscript
		}
	}
	if err != nil {
		return "", fmt.Errorf("look for the transcript: %w", err)
	}
	// A folder that cannot be read may hold the transcript, so it does not count as gone.
	missing := ErrNoTranscript
	for _, folder := range folders {
		path := filepath.Join(projects, folder.Name(), session+".jsonl")
		_, err := os.Stat(path)
		if err == nil {
			return path, nil
		}
		if errors.Is(err, fs.ErrPermission) {
			missing = fmt.Errorf("look for the transcript: %w", err)
		}
	}
	return "", missing
}

// startDir reads a transcript's entries for the directory it is filed under. An entry's
// cwd follows the session's cd commands, and the transcript's folder is named after the
// start directory with every non-alphanumeric character replaced by "-", so the entry
// whose cwd encodes to that name is the one. When none does, the first cwd is returned.
// Damaged lines are skipped, as is a last line that a running session left half written.
func startDir(transcript string) (string, error) {
	f, err := os.Open(transcript)
	if err != nil {
		return "", err
	}
	defer f.Close()

	folder := filepath.Base(filepath.Dir(transcript))
	first := ""
	lines := bufio.NewReader(f)
	for {
		line, readErr := lines.ReadBytes('\n')
		if readErr != nil && readErr != io.EOF {
			return "", readErr
		}
		var entry struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(line, &entry) == nil && entry.Cwd != "" {
			if nonAlphanumeric.ReplaceAllString(entry.Cwd, "-") == folder {
				return entry.Cwd, nil
			}
			first = cmp.Or(first, entry.Cwd)
		}
		if readErr == io.EOF {
			return first, nil
		}
	}
}
