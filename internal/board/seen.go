package board

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// lastTurn is what the board knows of the end of a session's last turn.
type lastTurn struct {
	Since time.Time `json:"since"`          // when it ended
	Left  bool      `json:"left,omitempty"` // its tab was not the one that is up, at a look since
	Seen  bool      `json:"seen,omitempty"` // the user has seen that, see look

	// Cleared is the wait that the user cleared from the board, as waitOf names it. It is
	// empty when there is none. The record then stands for that wait, and Since is when
	// the session reported it.
	Cleared string `json:"cleared,omitempty"`

	// ClearedAt is when the user did that, or in a record after markRecord when they marked the
	// session. It is zero in a record of a board that does not keep it.
	ClearedAt time.Time `json:"cleared_at,omitzero"`

	unknown string // the fields of the record that this version does not know, as JSON, or empty
}

// knownTurn is a lastTurn without its methods, for the fields that this version knows.
type knownTurn lastTurn

func (t *lastTurn) UnmarshalJSON(record []byte) error {
	var turn knownTurn
	var fields, known map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(record, &turn), json.Unmarshal(record, &fields)); err != nil {
		return err
	}
	*t = lastTurn(turn)
	data, err := json.Marshal(turn)
	if err := errors.Join(err, json.Unmarshal(data, &known)); err != nil {
		return err
	}
	maps.DeleteFunc(fields, func(name string, _ json.RawMessage) bool { return known[name] != nil })
	if len(fields) == 0 {
		return nil
	}
	data, err = json.Marshal(fields)
	t.unknown = string(data)
	return err
}

func (t lastTurn) MarshalJSON() ([]byte, error) {
	record, err := json.Marshal(knownTurn(t))
	if err != nil || t.unknown == "" {
		return record, err
	}
	var fields map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal([]byte(t.unknown), &fields), json.Unmarshal(record, &fields)); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

// clearedAt is ClearedAt, or zero for a time to come: that is from a clock which was ahead, and says
// nothing about what came before it.
func (t lastTurn) clearedAt() time.Time {
	if t.ClearedAt.After(time.Now()) {
		return time.Time{}
	}
	return t.ClearedAt
}

// A session has a record under its ID. One whose ready commit the user cleared has a record of
// that under its ID after commitRecord. Where the message asks something too and the user cleared
// that as well while the commit was ready, the record of that is under the ID after questionRecord.
// The Since of these is when the user cleared it.
//
// What the user marked a session as is under its ID after markRecord: read when that is Seen, and
// else unread. Since is then the time of the report that the session had. For as long as this
// record is there it goes before the one under the ID.
//
// A board that clears nothing but what a session asks can share the file. It drops a clearing
// under the ID of a session that has a commit ready, and marks that one as seen. It leaves these
// records alone, as those of sessions that it does not find.
const (
	commitRecord   = "commit:"
	questionRecord = "question:"
	markRecord     = "mark:"
)

// owner is the ID of the session that a record is of.
func owner(record string) string {
	for _, kind := range []string{commitRecord, questionRecord, markRecord} {
		if id, is := strings.CutPrefix(record, kind); is {
			return id
		}
	}
	return record
}

// clearing is the key of the record that says that the user cleared what a session waits for.
func (s session) clearing() string {
	switch {
	case s.offer != nil:
		return questionRecord + s.id
	case s.reported == stateCommit:
		return commitRecord + s.id
	}
	return s.id
}

// waitOf names what a session waits for, so that a later wait of the same session has
// another name: one with another state, kind or message, or reported at another time.
//
// A commit goes by when Claude offered it, where the transcript says so. The time of the report
// changes when the session is resumed, and there is none where Rex has no report.
func waitOf(s session) string {
	at := s.since
	if s.reported == stateCommit && !s.did.Commit.At.IsZero() {
		at = s.did.Commit.At
	}
	said := []string{string(s.reported), s.kind, s.message, at.UTC().Format(time.RFC3339Nano)}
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

	// sights has what the looks of this board say about the panes, by session. One of a session
	// that no look had before starts as unmet.
	sights map[string]sight
	unmet  sight

	latest use       // of the look that is being taken in, and the zero one between two looks
	began  time.Time // when the board asked Rex for that look, or zero as well
}

// sight is when the pane of a session was in sight: when it showed in a tab in front.
type sight struct {
	from time.Time // the first look that found it so after it was not, or zero
	last time.Time // the last look that found it so, or zero
	lost bool      // it was not so at the last look
}

// use is when a look was made, and when the user last used Rex, as in Options.Used. The zero one
// says nothing.
type use struct{ at, last time.Time }

// readAfter is how long what a session said has to be in sight before a key or the mouse is a
// sign that the user read it. One that comes sooner can be from before they saw it.
const readAfter = 3 * time.Second

func newSeen(opts Options) *seen {
	s := &seen{file: opts.SeenFile, sights: map[string]sight{}}
	// The key that opens a floating board is pressed in the tab that the board then covers.
	if opts.Hide != nil {
		s.unmet.last = time.Now()
	}
	return s
}

// mayBeRead reports whether when the user last used Rex can show that they read a session that
// a look found. The other value is that session as the board knows it from the look before.
func mayBeRead(open sessions.OpenSession, known session) bool {
	switch now := state(open.State); {
	case !open.Front:
		return false
	case now == stateUnread:
		return known.state != stateIdle || known.reported != now || !known.since.Equal(open.Since)
	case now == stateIdle:
		return known.state == stateUnread
	}
	return false
}

// read reports whether the user used Rex with a session in sight, readAfter or more after its
// turn ended or they marked it, which is the end: byHand is whether it was the second. It takes
// in whether the session is in sight now. An end that is not known is zero, and nothing is after
// it.
//
// Under a floating pane, such as a board, or a zoomed one, a session is out of sight, and keys
// that go there say nothing about it. But a key or the mouse brought that pane up, with the session
// still in sight. So a use after the last look that found it in sight counts as one at that look.
//
// The keys on a board beside a session that was marked say nothing about it either: the user goes
// on with the board there.
func (s *seen) read(one session, end time.Time, byHand bool) bool {
	now := s.latest
	if now.at.IsZero() {
		return false
	}
	was, met := s.sights[one.id]
	if !met {
		was = s.unmet
	}
	if one.front && !one.hidden && (!byHand || !one.onBoard) {
		if was.lost {
			was.from = now.at
		}
		was.last, was.lost = now.at, false
	} else {
		was.lost = true
	}
	s.sights[one.id] = was
	if !one.front || end.IsZero() {
		return false
	}
	if was.from.After(end) {
		end = was.from
	}
	due := end.Add(readAfter)
	return !now.last.Before(due) && !was.last.Before(due)
}

// keepClosed is how long the record of a session outlasts it, from its Since or its ClearedAt.
// A look can miss a session that is open, and a board of another Rex server has other ones.
const keepClosed = 30 * 24 * time.Hour

// look takes in the open sessions, and turns each unread session that the user has seen
// into an idle one. A session is seen when its tab is the one that is up after it was not:
// one whose turn ends in front of the user may do so while they are away. It is seen there too
// once they use Rex, see read. One that offered a commit is seen as well, by the time that
// commit is made.
//
// A session whose wait the user cleared gets the state idle, for as long as it waits for that
// same thing, and is marked as cleared. One that the user marked as unread has that state whether
// it reports the end of a turn or that it is idle. It is seen like any unread one, by what the
// user did since they marked it.
func (s *seen) look(sessions map[string]session) {
	defer func() { s.latest, s.began = use{}, time.Time{} }()
	// A look can take a while to come in, and the user can clear a wait on another board
	// meanwhile. What such a look found can be from before that wait, so it settles nothing.
	late := func(was lastTurn) bool { return !s.began.IsZero() && s.began.Before(was.clearedAt()) }
	s.change(func(all map[string]lastTurn) (changed bool) {
		for id, one := range sessions {
			if one.state != stateUnknown {
				changed = clearOffer(all, &one, late) || changed
				sessions[id] = one
			}
		}
		for id, was := range all {
			now, open := sessions[owner(id)]
			if !open {
				if time.Since(was.Since) > keepClosed && time.Since(was.clearedAt()) > keepClosed {
					delete(all, id)
					changed = true
				}
				continue
			}
			// Rex could not tell the state of this one, which says nothing new.
			if now.state == stateUnknown {
				continue
			}
			if strings.HasPrefix(id, markRecord) {
				if marksNoMore(was, now, late(was)) {
					delete(all, id)
					changed = true
				}
				continue
			}
			if owner(id) != id {
				// Another turn of the session ends what was said before it.
				if now.busy() && !late(was) {
					delete(all, id)
					changed = true
				}
				continue
			}
			if was.Cleared != "" {
				if now.state.clearable() && waitOf(now) == was.Cleared {
					now.state, now.cleared = stateIdle, true
					sessions[id] = now
					continue
				}
				if late(was) {
					continue
				}
				delete(all, id)
				changed = true
				continue
			}
			if over := now.state == stateUnread || now.state == stateCommit || now.cleared; !over || !now.since.Equal(was.Since) {
				delete(all, id)
				changed = true
			}
		}
		for id, one := range sessions {
			at, end := id, one.since
			mark, marked := all[markRecord+id]
			// A session that waits for the user, or works, shows that whatever it was marked as.
			marked = marked && (one.state == stateUnread || one.state == stateIdle) && !one.cleared
			if marked {
				at, end = markRecord+id, mark.ClearedAt
				if one.state = stateUnread; mark.Seen {
					one.state = stateIdle
				}
				sessions[id] = one
			}
			read := s.read(one, end, marked)
			if one.state != stateUnread && one.state != stateCommit {
				continue
			}
			was, known := all[at]
			if late(was) {
				continue
			}
			now := lastTurn{Since: one.since, Left: was.Left || !one.active, Seen: was.Seen || was.Left && one.active || read, ClearedAt: was.ClearedAt, unknown: was.unknown}
			if at != id {
				now.Since = was.Since
			}
			// Whoever makes the commit that a session offers has read the offer.
			if one.state == stateCommit {
				now.Seen = true
			}
			if all[at] = now; !known || now != was {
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

// marksNoMore reports whether what the user marked a session as is over: the session has begun
// another turn, or ended one. A report that it is idle is no such sign, whatever its time. What a
// look found that began before the user marked the session can be from before the turn that they
// marked, so only a turn that ended after that one counts there.
func marksNoMore(mark lastTurn, now session, late bool) bool {
	switch now.reported {
	case stateIdle, stateUnknown:
		return false
	case stateUnread:
		return !now.since.Equal(mark.Since) && (!late || now.since.After(mark.Since))
	}
	// What a session started can run while its own turn is over.
	return !late && (now.reported != stateWorking || now.busy())
}

// clearOffer takes in what the records say of the commit that a session has ready. One that was
// cleared leaves the session idle, or asking what its message asks beside it, which can be
// cleared as well. The record of that question goes under the ID of the session once the commit is
// made, and back should the commit be ready again. It reports whether it changed the records.
func clearOffer(all map[string]lastTurn, one *session, late func(lastTurn) bool) (changed bool) {
	commit, question := commitRecord+one.id, questionRecord+one.id
	from, to := question, one.id
	if one.state == stateCommit {
		was, known := all[commit]
		switch {
		case !known:
			return false
		case was.Cleared != waitOf(*one):
			if late(was) {
				return false
			}
			delete(all, commit)
			delete(all, question)
			return true
		}
		if !one.did.Asks {
			// Whoever cleared the commit has read the offer, which counts once it is made.
			if last := all[one.id]; !last.Since.Equal(one.since) {
				all[one.id] = lastTurn{Since: one.since, Seen: true}
				changed = true
			} else if !last.Seen {
				all[one.id] = lastTurn{Since: one.since, Seen: true, unknown: last.unknown}
				changed = true
			}
			one.state, one.cleared = stateIdle, true
			return changed
		}
		*one = one.behind()
		from, to = to, from
	}
	if one.state != stateAsks {
		return changed
	}
	if was := all[from]; was.Cleared == waitOf(*one) {
		all[to] = was
		delete(all, from)
		changed = true
	}
	if one.offer != nil && all[question].Cleared == waitOf(*one) {
		one.state, one.cleared = stateIdle, true
	}
	return changed
}

// clear notes that the user cleared what a session waits for.
func (s *seen) clear(what session) {
	at := time.Now()
	// Seen is for a board that takes a clearing for unread without it.
	now := lastTurn{Since: what.since, Seen: true, Cleared: waitOf(what), ClearedAt: at}
	if what.clearing() != what.id {
		now.Since = at // a board that does not find the session keeps the record for that long
	}
	s.act(func(all map[string]lastTurn) bool {
		all[what.clearing()] = now
		return true
	})
}

// restore takes back a clearing; that of a commit goes with its question.
func (s *seen) restore(what session) {
	keys := []string{what.id}
	if what.clearing() != what.id {
		keys = []string{commitRecord + what.id, questionRecord + what.id}
	}
	s.act(func(all map[string]lastTurn) (changed bool) {
		for _, key := range keys {
			if all[key].Cleared != "" {
				delete(all, key)
				changed = true
			}
		}
		return changed
	})
}

// mark notes that the user marked a session as read or as unread.
func (s *seen) mark(what session, read bool) {
	now := lastTurn{Since: what.since, Seen: read, ClearedAt: time.Now()}
	s.act(func(all map[string]lastTurn) bool {
		// One that is on record already has what was seen since.
		if !all[markRecord+what.id].clearedAt().Before(now.ClearedAt) {
			return false
		}
		now.unknown = all[markRecord+what.id].unknown
		all[markRecord+what.id] = now
		return true
	})
}

// opened notes that the user went to a session's tab from the board.
func (s *seen) opened(what session) {
	s.change(func(all map[string]lastTurn) bool {
		id := what.id
		if _, marked := all[markRecord+id]; marked {
			id = markRecord + id
		}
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
	// A file that is gone, as from a cache folder that was emptied, is written again with what
	// this board knows, before another board starts one without it.
	gone := err != nil && len(s.all) > 0
	if !apply() && !gone {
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
