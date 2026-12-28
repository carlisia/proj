// Package task keeps the work that a Claude Code session has handed to a process outside of
// it, such as a worker in tmux, for the board to show on that session's card.
package task

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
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
	ParentEnv = "PROJ_TASK_PARENT"
	IDEnv     = "PROJ_TASK_ID"
)

// The states of a task.
const (
	Working = "working" // in a turn
	Blocked = "blocked" // waits for an answer
	Idle    = "idle"    // rests between two turns
)

// States lists the states, for a message that names them.
const States = Working + ", " + Blocked + " or " + Idle

// IsState reports whether a word names a state.
func IsState(word string) bool { return word == Working || word == Blocked || word == Idle }

// ErrNone is the error for a task that is not on record, or is over.
var ErrNone = errors.New("no such task")

// Parent names the Claude Code session that a task belongs to. The session ID is the same
// wherever the session is resumed, but a new one takes its place when the user clears the
// conversation. The pane and the process stay the same then, so the two together name the
// session as well, for as long as that Claude Code runs.
type Parent struct {
	Session string `json:"session,omitempty"` // Claude Code session ID
	Block   string `json:"block,omitempty"`   // Rex pane, without the "block:" that leads its ID
	PID     int    `json:"pid,omitempty"`     // the Claude Code process

	// Born is when that process started, as process tells it. It keeps a later process that
	// got the same ID from passing for this one. It is empty when it could not be told.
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
			return Parent{}, fmt.Errorf("%q in %q names neither a session, a pane nor a process", part, text)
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
		return p, nil
	}
	p := Parent{Session: os.Getenv("CLAUDE_CODE_SESSION_ID"), Block: strings.TrimPrefix(os.Getenv("REX_BLOCK"), blockPrefix)}
	p.PID, _ = strconv.Atoi(os.Getenv("CLAUDE_PID"))
	if p, ok := p.known(); ok {
		return p, nil
	}
	return Parent{}, errors.New("no session to report to: pass --parent, set " + ParentEnv + ", or run this from Claude Code")
}

// Task is one piece of handed-off work.
type Task struct {
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	State  string `json:"state"`
	Note   string `json:"note,omitempty"` // what it does, or what it waits for
	Parent Parent `json:"parent"`

	// Model is the model that it runs on, by the name to show, such as "Opus 5.6". It is
	// empty when whoever reported the task named none.
	Model string `json:"model,omitempty"`

	// PID is the process whose life is the task's, and Born is when it started, as process
	// tells it. Without a PID no process ends the task.
	PID  int    `json:"pid,omitempty"`
	Born string `json:"born,omitempty"`

	// Until is when the task ends without anyone saying so. The zero time is never.
	Until time.Time `json:"until,omitzero"`

	Since time.Time `json:"since"` // when it was reported
}

// Name is what the task is called where it is shown.
func (t Task) Name() string {
	if t.Title != "" {
		return t.Title
	}
	return t.ID
}

// Bound ties the task's life to a process. It fails when the process does not run, since a
// task that is over the moment it is reported says nothing.
func (t Task) Bound(pid int) (Task, error) {
	born, runs := process(pid)
	if pid <= 0 || !runs {
		return t, fmt.Errorf("process %d does not run", pid)
	}
	t.PID, t.Born = pid, born
	return t, nil
}

// Alive reports whether the task still runs.
func (t Task) Alive(now time.Time) bool {
	if !t.Until.IsZero() && !now.Before(t.Until) {
		return false
	}
	if t.PID <= 0 {
		return true
	}
	born, runs := process(t.PID)
	// Another process can have the ID by now. It started at another time.
	return runs && (t.Born == "" || born == "" || born == t.Born)
}

// maxID is how long an ID can be, in bytes.
const maxID = 200

// CheckID tells why a text cannot be the ID of a task.
func CheckID(id string) error {
	switch {
	case id == "":
		return errors.New("a task needs an ID")
	case len(id) > maxID:
		return fmt.Errorf("the ID of a task has %d bytes at most", maxID)
	case id != clean(id):
		return fmt.Errorf("%q cannot be the ID of a task: it has a control character, or spaces at an end or in a row", id)
	}
	return nil
}

// clean makes a text one line that is safe to print: without escape sequences and control
// characters, and with single spaces.
func clean(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, ansi.Strip(text))
	return strings.Join(strings.Fields(text), " ")
}

// gone reports whether no process has an ID.
func gone(pid int) bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

// Store is the folder that holds the tasks, each in a file of its own. A task is read
// without a lock, because its file is put in place whole. Whatever changes one takes turns.
type Store struct{ dir string }

// Open returns the store of this user.
func Open() (Store, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return Store{}, err
	}
	return Store{filepath.Join(cache, "proj", "tasks")}, nil
}

// suffix ends the name of a task's file.
const suffix = ".json"

// path is the file of the task with an ID. An ID names one task on this computer, whatever
// session it belongs to, so that whoever ends or changes a task need not know its parent.
func (s Store) path(id string) string {
	return filepath.Join(s.dir, fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:32]+suffix)
}

// turn waits for this caller's turn to change the store. Closing the result ends it.
func (s Store) turn() (*os.File, error) {
	// A title or a note can quote what a session works on, so the folder is the user's alone.
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	return lock.On(s.dir)
}

// Put writes a task, in place of the one that has the same ID.
func (s Store) Put(t Task) error {
	if err := CheckID(t.ID); err != nil {
		return err
	}
	turn, err := s.turn()
	if err != nil {
		return err
	}
	defer turn.Close()
	return s.write(t)
}

func (s Store) write(t Task) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	// A reader sees the old task or the new one, and never half of one.
	tmp, err := os.CreateTemp(s.dir, ".put-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path(t.ID))
}

// read returns the task in a file, with its texts made safe to print. It is false for a file
// that holds no task of the store.
func (s Store) read(file string) (Task, bool) {
	var t Task
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &t) != nil || CheckID(t.ID) != nil || s.path(t.ID) != file {
		return Task{}, false
	}
	t.Title, t.Note, t.State, t.Model = clean(t.Title), clean(t.Note), clean(t.State), clean(t.Model)
	return t, true
}

// Change makes a change to a task that still runs, and returns the task as it is then. It
// reads the task and writes it in one turn, so that of two changes at once neither is lost.
func (s Store) Change(id string, change func(*Task)) (Task, error) {
	turn, err := s.turn()
	if err != nil {
		return Task{}, err
	}
	defer turn.Close()
	t, ok := s.read(s.path(id))
	if !ok || !t.Alive(time.Now()) {
		return Task{}, ErrNone
	}
	change(&t)
	t.ID = id
	return t, s.write(t)
}

// Drop removes a task. One that is not there is no error.
func (s Store) Drop(id string) error {
	turn, err := s.turn()
	if err != nil {
		return err
	}
	defer turn.Close()
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// List reads every task that still runs, oldest first. It changes nothing, so any number of
// readers can run at once.
func (s Store) List() ([]Task, error) {
	files, err := filepath.Glob(filepath.Join(s.dir, "*"+suffix))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var tasks []Task
	for _, file := range files {
		// A file can be removed after it was listed.
		if t, ok := s.read(file); ok && t.Alive(now) {
			tasks = append(tasks, t)
		}
	}
	slices.SortStableFunc(tasks, func(a, b Task) int {
		if order := a.Since.Compare(b.Since); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return tasks, nil
}

// Rehome gives a task another parent, unless its parent has changed since the caller read
// it as was. A task that is gone is no error.
func (s Store) Rehome(id string, was, now Parent) error {
	if was == now {
		return nil
	}
	_, err := s.Change(id, func(t *Task) {
		if t.Parent == was {
			t.Parent = now
		}
	})
	if errors.Is(err, ErrNone) {
		return nil
	}
	return err
}

// Follow gives the tasks of a Claude Code the session ID that it has now. It has another
// one after the user clears the conversation, and its tasks stay with it.
func (s Store) Follow(p Parent) error {
	if p.Session == "" {
		return nil
	}
	tasks, err := s.List()
	for _, t := range tasks {
		if t.Parent.Session != p.Session && t.Parent.In(p.Block, p.PID) {
			err = errors.Join(err, s.Rehome(t.ID, t.Parent, t.Parent.Moved(p.Session, p.Block, p.PID)))
		}
	}
	return err
}

// stale is how old a file that holds no task has to be before Sweep removes it. A file that
// is being written is younger.
const stale = time.Minute

// Sweep removes the tasks that are over, and what a writer that was stopped left behind.
func (s Store) Sweep() error {
	turn, err := s.turn()
	if err != nil {
		return err
	}
	defer turn.Close()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, entry := range entries {
		file := filepath.Join(s.dir, entry.Name())
		t, ok := s.read(file)
		switch info, err := entry.Info(); {
		case err != nil || entry.IsDir():
		case ok && !t.Alive(now), !ok && now.Sub(info.ModTime()) > stale:
			os.Remove(file)
		}
	}
	return nil
}
