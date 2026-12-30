package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"time"
)

// given is where a notice stands that a board gives or gave.
type given struct {
	At   time.Time
	Over bool // whether its command has ended well, and not only begun
}

// notices is the record that the boards share of what was given, by the ID of each notice. The
// board that has the turn writes it, and the others read it.
type notices map[string]given

// keepGiven is how long a notice stays on record. That is far longer than another board takes to
// ask for it, which it does at each look.
const keepGiven = 24 * time.Hour

func noticesFile() (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "proj", "notices.json"), err
}

// givenNotices reads the record. One that cannot be read counts as empty: a notice that comes
// twice is better than one that never does.
func givenNotices() notices {
	all := notices{}
	if file, err := noticesFile(); err == nil {
		if text, err := os.ReadFile(file); err == nil && json.Unmarshal(text, &all) != nil || all == nil {
			return notices{}
		}
	}
	return all
}

// keep puts the record in the place of the last one. A failure costs no more than a notice that
// comes twice.
func (n notices) keep() {
	maps.DeleteFunc(n, func(_ string, one given) bool { return time.Since(one.At) > keepGiven })
	file, err := noticesFile()
	if err != nil {
		return
	}
	text, err := json.Marshal(n)
	if err != nil {
		return
	}
	if os.WriteFile(file+".tmp", text, 0o600) == nil {
		_ = os.Rename(file+".tmp", file)
	}
}
