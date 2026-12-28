package board

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
)

// lastTurn is what the board knows of the end of a session's last turn.
type lastTurn struct {
	Since time.Time `json:"since"`          // when it ended
	Left  bool      `json:"left,omitempty"` // its tab was not the one that is up, at a look since
	Seen  bool      `json:"seen,omitempty"` // the user has been to its tab since

	// Cleared is the wait that the user cleared from the board, as waitOf names it. It is
	// empty when there is none. The record then stands for that wait, and Since is when
	// the session reported it.
	Cleared string `json:"cleared,omitempty"`
}

// waitOf names what a session waits for, so that a later wait of the same session has
// another name: one with another state, kind or message, or reported at another time.
func waitOf(s session) string {
	said := []string{string(s.reported), s.kind, s.message, s.since.UTC().Format(time.RFC3339Nano)}
	sum := sha256.Sum256([]byte(strings.Join(said, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// seen keeps what the user has looked at, and what they cleared, by Claude Code session. With a
// file, every board on this computer shares it, and it outlasts them.
type seen struct {
	file string
	all  map[string]lastTurn

	// owed are the changes that the user made and that the file lacks, since it could not be
	// read or written then. They are made again at every change until the file has them.
	owed []func(all map[string]lastTurn) bool
}

// keepClosed is how long the record of a session outlasts it, counted from the record's Since.
// A look can miss a session that is open, and a board of another Rex server has other ones.
const keepClosed = 30 * 24 * time.Hour

// look takes in the open sessions, and turns each unread session that the user has seen
// into an idle one. A session is seen when its tab is the one that is up after it was not:
// one whose turn ends in front of the user may do so while they are away. One that offered a
// commit is seen as well, by the time that commit is made.
//
// A session whose wait the user cleared gets the state unread, for as long as it waits for
// that same thing, and is marked as cleared. It is seen like any unread one, from when
// it was cleared: not while its tab has been the one that is up ever since.
func (s *seen) look(sessions map[string]session) {
	if s == nil {
		return
	}
	s.change(func(all map[string]lastTurn) (changed bool) {
		for id, was := range all {
			now, open := sessions[id]
			if !open {
				if time.Since(was.Since) > keepClosed {
					delete(all, id)
					changed = true
				}
				continue
			}
			// Rex could not tell the state of this one, which says nothing new.
			if now.state == stateUnknown {
				continue
			}
			if was.Cleared != "" {
				if now.state.clearable() && waitOf(now) == was.Cleared {
					now.state, now.cleared = stateUnread, true
					sessions[id] = now
					continue
				}
				delete(all, id)
				changed = true
				continue
			}
			if over := now.state == stateUnread || now.state == stateCommit; !over || !now.since.Equal(was.Since) {
				delete(all, id)
				changed = true
			}
		}
		for id, one := range sessions {
			if one.state != stateUnread && one.state != stateCommit {
				continue
			}
			was, known := all[id]
			now := lastTurn{Since: one.since, Left: was.Left || !one.active, Seen: was.Seen || was.Left && one.active, Cleared: was.Cleared}
			// Whoever makes the commit that a session offers has read the offer.
			if one.state == stateCommit {
				now.Seen = true
			}
			if all[id] = now; !known || now != was {
				changed = true
			}
			if now.Seen && one.state == stateUnread {
				one.state = stateIdle
				sessions[id] = one
			}
		}
		return changed
	})
}

// clear notes that the user cleared what a session waits for.
func (s *seen) clear(what session) {
	if s == nil {
		return
	}
	s.act(func(all map[string]lastTurn) bool {
		all[what.id] = lastTurn{Since: what.since, Cleared: waitOf(what)}
		return true
	})
}

// restore takes back that the user cleared what a session waits for.
func (s *seen) restore(id string) {
	if s == nil {
		return
	}
	s.act(func(all map[string]lastTurn) bool {
		if all[id].Cleared == "" {
			return false
		}
		delete(all, id)
		return true
	})
}

// opened notes that the user went to a session's tab from the board.
func (s *seen) opened(id string) {
	if s == nil {
		return
	}
	s.change(func(all map[string]lastTurn) bool {
		was, known := all[id]
		if !known || was.Seen {
			return false
		}
		was.Seen = true
		all[id] = was
		return true
	})
}

// act is change for what the user did, which is not lost when the file cannot be read or
// written.
func (s *seen) act(does func(all map[string]lastTurn) bool) {
	s.owed = append(s.owed, does)
	s.change(func(map[string]lastTurn) bool { return false })
}

// change lets a function change the records, and saves them when it reports that it did.
// Boards take turns. A file that cannot be read or written leaves this board with what it
// knows itself, since a badge is not worth an error.
func (s *seen) change(with func(all map[string]lastTurn) bool) {
	if s.all == nil {
		s.all = map[string]lastTurn{}
	}
	apply := func() (changed bool) {
		for _, does := range s.owed {
			changed = does(s.all) || changed
		}
		return with(s.all) || changed
	}
	if s.file == "" {
		apply()
		s.owed = nil
		return
	}
	// A look runs between two keys, so a turn that does not come is not waited for.
	turn, err := lock.NamedBriefly("seen")
	if err != nil {
		apply()
		return
	}
	defer turn.Close()
	data, err := os.ReadFile(s.file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		// What the file holds is not known, so it is not written over.
		apply()
		return
	}
	var saved map[string]lastTurn
	if err == nil && json.Unmarshal(data, &saved) == nil && saved != nil {
		s.all = saved
	}
	if !apply() {
		s.owed = nil
		return
	}
	data, err = json.Marshal(s.all)
	if err != nil {
		return
	}
	tmp := s.file + ".tmp"
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if os.Rename(tmp, s.file) == nil {
		s.owed = nil
	}
}
