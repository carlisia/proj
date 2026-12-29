// Package worker keeps the work that a Claude Code session has handed to a process outside of
// it, such as a script in tmux, for the board to show in that session's row.
package worker

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/lock"
)

// The environment of a worker names the session that it works for, and the worker itself.
const (
	ParentEnv = "PROJ_WORKER_PARENT"
	IDEnv     = "PROJ_WORKER_ID"
)

// The states of a worker.
const (
	Working = "working" // in a turn
	Blocked = "blocked" // waits for an answer
	Idle    = "idle"    // rests between two turns
)

// States lists the states, for a message that names them.
const States = Working + ", " + Blocked + " or " + Idle

// IsState reports whether a word names a state.
func IsState(word string) bool { return word == Working || word == Blocked || word == Idle }

// ErrNone is the error for a worker that is not on record, or is over.
var ErrNone = errors.New("no such worker")

// Parent names the Claude Code session that a worker belongs to. The session ID is the same
// wherever the session is resumed, but a new one takes its place when the user clears the
// conversation. The pane and the process stay the same then, so the two together name the
// session as well, for as long as that Claude Code runs.
type Parent struct {
	Session string `json:"session,omitempty"` // Claude Code session ID
	Block   string `json:"block,omitempty"`   // Rex pane, without the "block:" that leads its ID
	PID     int    `json:"pid,omitempty"`     // the Claude Code process

	// Born is when that process started, as process gives it. It keeps a later process that
	// got the same ID from passing for this one. It is empty when it could not be known.
	Born string `json:"born,omitempty"`
}

// blockPrefix leads the ID of a pane where Rex gives one, as in REX_BLOCK.
const blockPrefix = "block:"

// In reports whether the parent is the Claude Code that runs in a pane as a process.
func (p Parent) In(block string, pid int) bool {
	if p.Block == "" || p.Block != strings.TrimPrefix(block, blockPrefix) || p.PID <= 0 || p.PID != pid {
		return false
	}
	if p.Born == "" {
		return true
	}
	// Another process can have the ID by now. It started at another time.
	born, runs := process(pid)
	return runs && (born == "" || born == p.Born)
}

// Moved returns the parent as it is once its session is found under an ID in a pane, as a
// process. A pane whose process is not known leaves the pane and the process as they were.
func (p Parent) Moved(session, block string, pid int) Parent {
	p.Session = session
	if pid > 0 {
		p.Block, p.PID = strings.TrimPrefix(block, blockPrefix), pid
		p.Born, _ = process(pid)
	}
	return p
}

// String is the form that ParentEnv holds: "session:ID,block:PANE,pid:PROCESS", without the
// parts that are not known.
func (p Parent) String() string {
	var parts []string
	if p.Session != "" {
		parts = append(parts, "session:"+p.Session)
	}
	if p.Block != "" {
		parts = append(parts, blockPrefix+p.Block)
	}
	if p.PID > 0 {
		parts = append(parts, "pid:"+strconv.Itoa(p.PID))
	}
	return strings.Join(parts, ",")
}

// ParseParent reads what String wrote.
func ParseParent(text string) (Parent, error) {
	var p Parent
	for part := range strings.SplitSeq(text, ",") {
		kind, value, _ := strings.Cut(strings.TrimSpace(part), ":")
		switch {
		case kind == "session" && value != "":
			p.Session = value
		case kind == "block" && value != "":
			p.Block = value
		case kind == "pid":
			pid, err := strconv.Atoi(value)
			if err != nil || pid <= 0 {
				return Parent{}, fmt.Errorf("%q in %q is no process ID", value, text)
			}
			p.PID = pid
		case kind != "" || value != "":
			return Parent{}, fmt.Errorf("%q in %q names neither a session, a pane nor a process; write session:ID, or block:PANE,pid:PROCESS", part, text)
		}
	}
	p, ok := p.known()
	if !ok {
		return Parent{}, fmt.Errorf("%q names no session: it takes a session ID, or a pane and a process", text)
	}
	return p, nil
}

// known returns the parent with when its process started. It is false for one that names no
// session: neither by an ID, nor by a pane and a process together.
func (p Parent) known() (Parent, bool) {
	if p.Session == "" && (p.Block == "" || p.PID <= 0) {
		return Parent{}, false
	}
	if p.PID > 0 {
		p.Born, _ = process(p.PID)
	}
	return p, true
}

// ParentHere is the session that this process works for: the one that is named, or else the
// one that ParentEnv names, or else the Claude Code session that runs this process.
func ParentHere(named string) (Parent, error) {
	if named != "" {
		return ParseParent(named)
	}
	if named = os.Getenv(ParentEnv); named != "" {
		p, err := ParseParent(named)
		if err != nil {
			return p, fmt.Errorf("%s: %w", ParentEnv, err)
		}
		return p.followed(), nil
	}
	p := Parent{Session: os.Getenv("CLAUDE_CODE_SESSION_ID"), Block: strings.TrimPrefix(os.Getenv("REX_BLOCK"), blockPrefix)}
	p.PID, _ = strconv.Atoi(os.Getenv("CLAUDE_PID"))
	if p, ok := p.known(); ok {
		return p, nil
	}
	return Parent{}, errors.New("no session to report to: run this from Claude Code, " +
		"or pass what \"proj worker parent\" prints there as --parent or in " + ParentEnv)
}

// followed returns the parent that ParentEnv names as the worker around this process, which
// IDEnv names, has it on record. The environment keeps the parent from when that worker was
// started, and the record follows the session through a clear and a resume. A parent of
// another Claude Code that runs is one that somebody else named, and stays as it is.
func (p Parent) followed() Parent {
	store, err := Open()
	if err != nil || p.PID <= 0 {
		return p
	}
	around, err := store.read(store.path(os.Getenv(IDEnv)))
	if err != nil || !around.Alive(time.Now()) {
		return p
	}
	same := around.Parent.Block == p.Block && around.Parent.PID == p.PID
	if _, runs := process(p.PID); runs && !same {
		return p
	}
	return around.Parent
}

// Worker is one piece of handed-off work.
type Worker struct {
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	State  string `json:"state"`
	Note   string `json:"note,omitempty"` // what it does, or what it waits for
	Parent Parent `json:"parent"`

	// Model is the model that it runs on, by the name to show, such as "Opus 5.6". It is
	// empty when whoever reported the worker named none.
	Model string `json:"model,omitempty"`

	// PID is the process whose life is the worker's, and Born is when it started, as process
	// gives it. Without a PID no process ends the worker.
	PID  int    `json:"pid,omitempty"`
	Born string `json:"born,omitempty"`

	// Until is when the worker ends without anyone saying so. The zero time is never.
	Until time.Time `json:"until,omitzero"`

	Since time.Time `json:"since"` // when it was reported

	// Changed is when it came to its state. The zero time is not known.
	Changed time.Time `json:"changed,omitzero"`

	// unknown has the fields of its record that this version of proj does not know, as a JSON
	// object, or is empty. A board can be older than the proj that reports, and what it writes
	// back has them still. It is a text so that two workers can be compared.
	unknown string
}

// Name is what the worker is called where it is shown.
func (w Worker) Name() string {
	if w.Title != "" {
		return w.Title
	}
	return w.ID
}

// Bound ties the worker's life to a process. It fails when the process does not run, since a
// worker that is over the moment it is reported says nothing.
func (w Worker) Bound(pid int) (Worker, error) {
	born, runs := process(pid)
	if pid <= 0 || !runs {
		return w, fmt.Errorf("process %d does not run", pid)
	}
	w.PID, w.Born = pid, born
	return w, nil
}

// Alive reports whether the worker still runs.
func (w Worker) Alive(now time.Time) bool {
	if !w.Until.IsZero() && !now.Before(w.Until) {
		return false
	}
	if w.PID <= 0 {
		return true
	}
	born, runs := process(w.PID)
	// Another process can have the ID by now. It started at another time.
	return runs && (w.Born == "" || born == "" || born == w.Born)
}

// maxID is how long an ID can be, in bytes.
const maxID = 200

// CheckID says why a text cannot be the ID of a worker.
func CheckID(id string) error {
	switch {
	case id == "":
		return errors.New("a worker needs an ID")
	case len(id) > maxID:
		return fmt.Errorf("the ID of a worker has %d bytes at most", maxID)
	case id != clean(id):
		return fmt.Errorf("%q cannot be the ID of a worker: it has a control character, a mark that reorders text, or spaces at an end or in a row", id)
	}
	return nil
}

// clean makes a text one line that is safe to print: without escape sequences and control
// characters, with single spaces, and without the marks that reorder text, which can make a
// command read as another one.
func clean(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return ' '
		case unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, ansi.Strip(text))
	return strings.Join(strings.Fields(text), " ")
}

// gone reports whether no process has an ID.
func gone(pid int) bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

// Store is the folder that holds the workers, each in a file of its own. A worker is read
// without a lock, because its file is put in place whole. Whatever changes one takes turns.
type Store struct{ dir string }

// Open returns the store of this user.
func Open() (Store, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return Store{}, err
	}
	dir := filepath.Join(cache, "proj", "workers")
	// Records of the same form can be in a folder that is named after "proj task", the command
	// that wrote them. It moves whole, and stays as it is where dir holds something already.
	_ = os.Rename(filepath.Join(cache, "proj", "tasks"), dir)
	return Store{dir}, nil
}

// suffix ends the name of a worker's file.
const suffix = ".json"

// path is the file of the worker with an ID. An ID names one worker on this computer, whatever
// session it belongs to, so that whoever ends or changes a worker need not know its parent.
func (s Store) path(id string) string {
	return filepath.Join(s.dir, fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:32]+suffix)
}

// turn waits for this caller's turn to change the store, as long as take does: lock.On, or
// lock.OnBriefly for a caller that a person waits for. Closing the result ends it.
func (s Store) turn(take func(path string) (*os.File, error)) (*os.File, error) {
	// A title or a note can quote what a session works on, so the folder is the user's alone.
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	return take(s.dir)
}

// Put writes a worker, in place of the one that has the same ID.
func (s Store) Put(w Worker) error {
	if err := CheckID(w.ID); err != nil {
		return err
	}
	turn, err := s.turn(lock.On)
	if err != nil {
		return err
	}
	defer turn.Close()
	return s.write(w)
}

// Report puts a worker on record, and returns the one that had its ID and still runs, or the
// zero Worker. In the same turn, so that it waits for one alone, it clears away the workers
// that are over. With follow, the parent is one that its Claude Code has now, and the workers
// that the same Claude Code reported under an earlier session ID get that one.
func (s Store) Report(w Worker, follow bool) (before Worker, err error) {
	if err := CheckID(w.ID); err != nil {
		return Worker{}, err
	}
	turn, err := s.turn(lock.On)
	if err != nil {
		return Worker{}, err
	}
	defer turn.Close()
	// Neither is worth failing a report for: the next one does them again.
	_ = s.sweep()
	if follow {
		_ = s.follow(w.Parent)
	}
	if had, err := s.read(s.path(w.ID)); err == nil && had.Alive(time.Now()) {
		before = had
	}
	return before, s.write(w)
}

// Undo takes back the report of a worker, and puts the one that Report returned in its place
// again. A worker that was reported under the ID in the meantime stays.
func (s Store) Undo(w, before Worker) error {
	turn, err := s.turn(lock.On)
	if err != nil {
		return err
	}
	defer turn.Close()
	switch now, err := s.read(s.path(w.ID)); {
	case errors.Is(err, ErrNone):
		return nil
	case err != nil:
		return err
	case now.PID != w.PID || now.Born != w.Born:
		return nil
	case before.ID == "":
		return os.Remove(s.path(w.ID))
	}
	return s.write(before)
}

// unknownIn returns the fields in the record of a worker that the worker has no place for, as
// Worker.unknown keeps them.
func unknownIn(record []byte, w Worker) string {
	var fields, known map[string]json.RawMessage
	data, err := json.Marshal(w)
	if err != nil || json.Unmarshal(data, &known) != nil || json.Unmarshal(record, &fields) != nil {
		return ""
	}
	maps.DeleteFunc(fields, func(name string, _ json.RawMessage) bool { return known[name] != nil })
	if len(fields) == 0 {
		return ""
	}
	data, _ = json.Marshal(fields)
	return string(data)
}

func (s Store) write(w Worker) error {
	data, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if w.unknown != "" {
		var fields map[string]json.RawMessage
		if err := errors.Join(json.Unmarshal([]byte(w.unknown), &fields), json.Unmarshal(data, &fields)); err != nil {
			return err
		}
		if data, err = json.Marshal(fields); err != nil {
			return err
		}
	}
	// A reader sees the old worker or the new one, and never half of one.
	tmp, err := os.CreateTemp(s.dir, ".put-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	// A computer that loses its power can keep the new name and not the data, unless the data
	// is on the disk first. An empty record is no worker, and a worker without a process here,
	// such as one on another host, is still at work then.
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path(w.ID))
}

// read returns the worker in a file, with its texts made safe to print. The error is ErrNone
// when there is no file, or one that holds no worker of the store. Any other error says that
// the file could not be read, and so nothing about the worker, which can be running.
func (s Store) read(file string) (Worker, error) {
	var w Worker
	data, err := os.ReadFile(file)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return Worker{}, ErrNone
	case err != nil:
		return Worker{}, fmt.Errorf("a worker on record cannot be read: %w", err)
	case json.Unmarshal(data, &w) != nil || CheckID(w.ID) != nil || s.path(w.ID) != file:
		return Worker{}, ErrNone
	}
	w.unknown = unknownIn(data, w)
	w.Title, w.Note, w.State, w.Model = clean(w.Title), clean(w.Note), clean(w.State), clean(w.Model)
	w.Parent.Session, w.Parent.Block = clean(w.Parent.Session), clean(w.Parent.Block)
	return w, nil
}

// Change makes a change to a worker that still runs, and returns the worker as it is then. It
// reads the worker and writes it in one turn, so that of two changes at once neither is lost.
func (s Store) Change(id string, change func(*Worker)) (Worker, error) {
	turn, err := s.turn(lock.On)
	if err != nil {
		return Worker{}, err
	}
	defer turn.Close()
	return s.change(id, change)
}

// change is Change, for a caller whose turn it is.
func (s Store) change(id string, change func(*Worker)) (Worker, error) {
	w, err := s.read(s.path(id))
	if err != nil {
		return Worker{}, err
	}
	if !w.Alive(time.Now()) {
		return Worker{}, ErrNone
	}
	change(&w)
	w.ID = id
	return w, s.write(w)
}

// Drop removes a worker. One that is not there is no error.
func (s Store) Drop(id string) error {
	turn, err := s.turn(lock.On)
	if err != nil {
		return err
	}
	defer turn.Close()
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// List reads every worker that still runs, oldest first. It changes nothing, so any number of
// readers can run at once. With an error it returns the workers that it could read.
func (s Store) List() ([]Worker, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	now := time.Now()
	var workers []Worker
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != suffix {
			continue
		}
		w, unread := s.read(filepath.Join(s.dir, entry.Name()))
		switch {
		case unread == nil && w.Alive(now):
			workers = append(workers, w)
		// A file can be removed after it was listed, and what keeps one from being read can keep
		// them all from it, so the first error says enough.
		case unread != nil && !errors.Is(unread, ErrNone) && err == nil:
			err = unread
		}
	}
	slices.SortStableFunc(workers, func(a, b Worker) int {
		if order := a.Since.Compare(b.Since); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return workers, err
}

// Rehome gives a worker another parent, unless its parent has changed since the caller read
// it as was. A worker that is gone is no error. It waits briefly for its turn, for a board
// that shows nothing new until it returns and does it again at its next look.
func (s Store) Rehome(id string, was, now Parent) error {
	if was == now {
		return nil
	}
	turn, err := s.turn(lock.OnBriefly)
	if err != nil {
		return err
	}
	defer turn.Close()
	return s.rehome(id, was, now)
}

// rehome is Rehome, for a caller whose turn it is.
func (s Store) rehome(id string, was, now Parent) error {
	_, err := s.change(id, func(w *Worker) {
		if w.Parent == was {
			w.Parent = now
		}
	})
	if errors.Is(err, ErrNone) {
		return nil
	}
	return err
}

// follow gives the workers of a Claude Code the session ID that it has now. It has another
// one after the user clears the conversation, and its workers stay with it. The caller has
// the turn.
func (s Store) follow(p Parent) error {
	if p.Session == "" {
		return nil
	}
	workers, err := s.List()
	for _, w := range workers {
		if w.Parent.Session != p.Session && w.Parent.In(p.Block, p.PID) {
			err = errors.Join(err, s.rehome(w.ID, w.Parent, w.Parent.Moved(p.Session, p.Block, p.PID)))
		}
	}
	return err
}

// stale is how old a file that holds no worker has to be before sweep removes it. A file that
// is being written is younger.
const stale = time.Minute

// sweep removes the workers that are over, and what a writer that was stopped left behind. A
// file that cannot be read stays, since its worker can be running. The caller has the turn.
func (s Store) sweep() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, entry := range entries {
		file := filepath.Join(s.dir, entry.Name())
		w, unread := s.read(file)
		switch info, err := entry.Info(); {
		case err != nil || entry.IsDir():
		case unread == nil && !w.Alive(now), errors.Is(unread, ErrNone) && now.Sub(info.ModTime()) > stale:
			os.Remove(file)
		}
	}
	return nil
}
