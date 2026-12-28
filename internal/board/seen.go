package board

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/rex"
)

// finish is what the board knows of the last time a session finished.
type finish struct {
	Since time.Time `json:"since"`          // when it finished
	Left  bool      `json:"left,omitempty"` // its tab was not the one that is up, at a look since
	Seen  bool      `json:"seen,omitempty"` // the user has been to its tab since

	// Cleared is the wait that the user cleared from the board, as waitOf names it. It is
	// empty when there is none. The record then stands for that wait, and Since is when
	// the session reported it.
	Cleared string `json:"cleared,omitempty"`
}

// waitOf names what a session waits for, so that a later wait of the same session has
// another name: one with another state, kind or message, or reported at another time.
func waitOf(pane rex.Pane) string {
	said := []string{pane.State, pane.Kind, pane.Message, pane.Since.UTC().Format(time.RFC3339Nano)}
	sum := sha256.Sum256([]byte(strings.Join(said, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// seen keeps what the user has looked at, and what they cleared, by Claude Code session. With a
// file, every board on this computer shares it, and it outlasts them.
type seen struct {
	file string
	all  map[string]finish
}

// look takes in a look at the panes, and turns each finished session that the user has seen
// into an idle one. A session is seen when its tab is the one that is up after it was not:
// one that finishes in front of the user may do so while they are away. One that offered a
// commit is seen as well, by the time that commit is made.
//
// A session whose wait the user cleared gets the state cleared, for as long as it waits for
// that same thing. Those sessions are returned. One is seen like a finished one, from when
// it was cleared: not while its tab has been the one that is up ever since.
func (s *seen) look(panes map[string]rex.Pane) (set map[string]bool) {
	if s == nil {
		return nil
	}
	set = map[string]bool{}
	s.change(func(all map[string]finish) (changed bool) {
		for session, was := range all {
			pane, open := panes[session]
			if was.Cleared != "" {
				if open && clearable(pane.State) && waitOf(pane) == was.Cleared {
					pane.State = cleared
					panes[session] = pane
					set[session] = true
					continue
				}
				delete(all, session)
				changed = true
				continue
			}
			if over := pane.State == "done" || pane.State == commitReady; !open || !over || !pane.Since.Equal(was.Since) {
				delete(all, session)
				changed = true
			}
		}
		for session, pane := range panes {
			if pane.State != "done" && pane.State != commitReady {
				continue
			}
			was, known := all[session]
			now := finish{Since: pane.Since, Left: was.Left || !pane.Active, Seen: was.Seen || was.Left && pane.Active, Cleared: was.Cleared}
			// Whoever makes the commit that a session offers has read the offer.
			if pane.State == commitReady {
				now.Seen = true
			}
			if all[session] = now; !known || now != was {
				changed = true
			}
			if now.Seen && pane.State == "done" {
				pane.State = "idle"
				panes[session] = pane
			}
		}
		return changed
	})
	return set
}

// clear notes that the user cleared what a session waits for.
func (s *seen) clear(session string, pane rex.Pane) {
	if s == nil {
		return
	}
	s.change(func(all map[string]finish) bool {
		all[session] = finish{Since: pane.Since, Cleared: waitOf(pane)}
		return true
	})
}

// restore takes back that the user cleared what a session waits for.
func (s *seen) restore(session string) {
	if s == nil {
		return
	}
	s.change(func(all map[string]finish) bool {
		if all[session].Cleared == "" {
			return false
		}
		delete(all, session)
		return true
	})
}

// opened notes that the user went to a session's tab from the board.
func (s *seen) opened(session string) {
	if s == nil {
		return
	}
	s.change(func(all map[string]finish) bool {
		was, known := all[session]
		if !known || was.Seen {
			return false
		}
		was.Seen = true
		all[session] = was
		return true
	})
}

// change lets a function change the records, and saves them when it reports that it did.
// Boards take turns. A file that cannot be read or written leaves this board with what it
// knows itself, since a badge is not worth an error.
func (s *seen) change(with func(all map[string]finish) bool) {
	if s.all == nil {
		s.all = map[string]finish{}
	}
	if s.file == "" {
		with(s.all)
		return
	}
	// A look runs between two keys, so a turn that does not come is not waited for.
	turn, err := lock.NamedBriefly("seen")
	if err != nil {
		with(s.all)
		return
	}
	defer turn.Close()
	if data, err := os.ReadFile(s.file); err == nil {
		saved := map[string]finish{}
		if json.Unmarshal(data, &saved) == nil {
			s.all = saved
		}
	}
	if !with(s.all) {
		return
	}
	data, err := json.Marshal(s.all)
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
	_ = os.Rename(tmp, s.file)
}
