package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

// DefaultRetention is how many days Claude Code keeps a conversation when no setting says.
const DefaultRetention = 30

// retentionKey is the setting of how many days Claude Code keeps a conversation.
const retentionKey = "cleanupPeriodDays"

// Retention is what the settings files of Claude Code say about how long it keeps a
// conversation before it deletes it. With no Days, Unset and Org it is not known: a file that
// counts cannot be read, or has a value that is no number of days, which Claude Code refuses.
type Retention struct {
	Days  int    // what a file of the user's sets, or zero
	File  string // the file that sets Days, and else the user's own settings file, where to set it
	Unset bool   // whether no file sets it, so that DefaultRetention holds
	Org   string // the file of an organization that names the setting or cannot be read, or empty
}

// managed are the places where an organization puts settings on a Mac: the files of the
// system, and the profiles of a device management. They come before every file of the user's.
var managed = []string{
	"/Library/Application Support/ClaudeCode/managed-settings.json",
	"/Library/Application Support/ClaudeCode/managed-settings.d",
	"/Library/Managed Preferences/com.anthropic.claudecode.plist",
	filepath.Join("/Library/Managed Preferences", os.Getenv("USER"), "com.anthropic.claudecode.plist"),
}

// RetentionIn returns the Retention of a session that runs in dir. root is the main folder of
// the repository that dir is in, or empty outside one. The files count in the order in which
// Claude Code reads them, and the first that names the setting decides: those of an
// organization, which include the ones that Claude Code fetched for the account, then the local
// settings of the repository and of dir, the shared ones of dir, and the user's own. Which of
// an organization's files Claude Code goes by is not told here, so one that names the setting
// is returned as Org, without its value.
func RetentionIn(dir, root string) Retention {
	config, err := ConfigDir()
	if err != nil {
		return Retention{File: "~/.claude/settings.json"}
	}
	own := Retention{File: filepath.Join(config, "settings.json")}
	for _, place := range append([]string{filepath.Join(config, "remote-settings.json")}, managed...) {
		files := []string{place}
		if parts, err := os.ReadDir(place); err == nil {
			files = files[:0]
			for _, part := range parts {
				files = append(files, filepath.Join(place, part.Name()))
			}
		}
		for _, file := range files {
			text, err := os.ReadFile(file)
			if err != nil && !errors.Is(err, fs.ErrNotExist) || bytes.Contains(text, []byte(retentionKey)) {
				own.Org = file
				return own
			}
		}
	}
	files := []string{filepath.Join(dir, ".claude", "settings.local.json"), filepath.Join(dir, ".claude", "settings.json"), own.File}
	// Claude Code keeps the local settings of a repository in its main folder, unless that is the home.
	if home, _ := os.UserHomeDir(); root != "" && root != home {
		files = append([]string{filepath.Join(root, ".claude", "settings.local.json")}, files...)
	}
	for _, file := range files {
		switch days, err := retentionOf(file); {
		case err != nil:
			return own
		case days > 0:
			return Retention{Days: days, File: file}
		}
	}
	own.Unset = true
	return own
}

// retentionOf reads how many days a settings file sets, which is zero for a file that does not
// name the setting or is not there. Claude Code takes a whole number from 1 on, and nothing else.
func retentionOf(file string) (days int, err error) {
	text, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	var settings map[string]json.RawMessage
	if err == nil {
		err = json.Unmarshal(text, &settings)
	}
	set, named := settings[retentionKey]
	if err != nil || !named {
		return 0, err
	}
	var number float64
	if err := json.Unmarshal(set, &number); err != nil || number < 1 || number > math.MaxInt32 || number != math.Trunc(number) {
		return 0, fmt.Errorf("%s: %s is %s, which is no number of days", file, retentionKey, set)
	}
	return int(number), nil
}
