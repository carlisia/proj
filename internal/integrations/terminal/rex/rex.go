// Package rex drives the Rex terminal multiplexer through its command-line tool.
package rex

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/text"
)

// errNotFound means that Rex has no such Rex session or pane.
var errNotFound = errors.New("not found")

// ErrClosed is the error of Focus, of CloseTab and of Type for a pane that has closed in between.
var ErrClosed = errors.New("the tab has closed")

// Available reports whether this process runs in a Rex terminal.
func Available() bool { return os.Getenv("REX_BLOCK") != "" }

// Program is what a look goes by to find the panes that run a program.
type Program struct {
	Name   string // of the program, in the records of how Rex would resume it
	Resume string // the option before the ID of a session, in the command that such a record has
	App    string // the name of the program in the reports of its status
}

// Pane is a pane in Rex, with what a look finds of the program that it is made for.
type Pane struct {
	ID         string
	RexSession string // the Rex session that holds it
	Tab        string // the tab that holds it
	Here       bool   // whether that is the Rex session this process runs in
	Active     bool   // whether its tab is the one that is up in its Rex session
	Front      bool   // whether that tab is up in a Rex app that shows the Rex session, see panesScript
	Hidden     bool   // whether it does not show in that tab, see hidden in panesScript
	OnBoard    bool   // whether a board has the focus in that tab, and so gets the keys
	Label      string // or empty when it is one that Rex gives by itself, see given
	PID        int    // the process of the program, or zero when Rex does not say

	// Beside is what else is in its tab: the other panes there, by their IDs. The pane of this
	// process is none of them, and neither is a floating board.
	Beside []string

	// WithBoard is whether the pane of this process is in its tab.
	WithBoard bool

	Resumes string   // the session that Rex would resume there, by its ID, or empty for none
	Reports []Report // what the program reports there
}

// Report is what a program reports to Rex of itself, or of something that it runs.
type Report struct {
	ID      string // of what it runs, or empty for the program itself
	State   string
	Kind    string
	Message string
	Title   string
	Updated time.Time
}

// panesScript collects the panes that run a Program. A Rex session or a pane that closed after it
// was listed has nothing to report, and any other failure ends the script with an error. One
// script asks for everything, because starting the rex command takes longer than its answer.
const panesScript = `
local function ask(method, args)
  local result, err = rex.call(method, args)
  if result or err:find("code=not_found", 1, true) or err:find("code=session_not_found", 1, true) then
    return result
  end
  error(method .. ": " .. err, 0)
end

-- resumed returns the session of the program that Rex would resume in a pane, and its process ID.
local function resumed(pane)
  local resume = ask("block.method", pane)
  for _, r in ipairs(resume and resume.records or {}) do
    for i, word in ipairs(r.program == rex.args.program and r.command or {}) do
      if word == rex.args.resume and r.command[i + 1] then return r.command[i + 1], r.owner and r.owner.pid end
    end
  end
end

-- reporting tells whether the program reports a status among a pane's records, and the ID of
-- its process when Rex tells it. A report stays only while its program runs in the pane.
local function reporting(records)
  local found, pid = false, nil
  for _, r in ipairs(records or {}) do
    if r.effective_app == rex.args.app then found, pid = true, pid or (r.owner and r.owner.pid) end
  end
  return found, pid
end

-- floating returns the panes that are in floating layers.
local function floating(view)
  local found = {}
  for _, w in ipairs(view and view.windows or {}) do
    for _, layer in ipairs(w.layers or {}) do
      for _, b in ipairs(layer.kind == "floating" and layer.blocks or {}) do found[b.block_id] = true end
    end
  end
  return found
end

-- hidden tells whether a pane does not show in its tab: it is in a floating layer that is
-- minimized, or another floating layer or a zoomed pane is over it. The layers of a tab go from
-- the back to the front.
local function hidden(view, pane)
  for _, w in ipairs(view.windows or {}) do
    local zoomed, found, over = w.tiled_zoomed_block_id, false, false
    for _, layer in ipairs(w.layers or {}) do
      over = over or found and layer.state ~= "minimized"
      for _, b in ipairs(layer.blocks or {}) do
        if b.block_id == pane then
          found = true
          over = layer.state == "minimized" or layer.kind == "tiled" and zoomed ~= nil and zoomed ~= pane
        end
      end
    end
    if found then return over end
  end
  return false
end

local listed = ask("session.list")
local sessions, panes = listed and listed.sessions or {}, {}
for _, s in ipairs(sessions) do
  local at, here, first = {session_id = s.session_id}, false, #panes + 1
  local list = ask("session.attach", at) and ask("session.list_blocks", at)
  local view = list and ask("session.view", at)
  -- An app shows the Rex session to someone. A command or an agent that is attached looks at
  -- nothing, and neither does a client whose connection is lost. Rex tells the tab that is
  -- up on the server, which an app can show another one than, so a tab in front is a guess.
  local shown = false
  local attached = list and rex.call("session.list_clients", at)
  for _, c in ipairs(attached and attached.clients or {}) do
    local kind = c.info and c.info.kind
    shown = shown or (kind ~= "cli" and kind ~= "agent" and c.connection_state ~= "lost")
  end
  local focused, boards = {}, {}
  for _, w in ipairs(view and view.windows or {}) do focused[w.window_id] = w.focused_block_id end
  for _, b in ipairs(list and list.blocks or {}) do
    here = here or b.block_id == rex.args.here
    if b.creator_name == "com.superlogical.terminal" then
      local pane = {session_id = s.session_id, block_id = b.block_id, method = "program_resume_records"}
      local id, pid = resumed(pane)
      pane.method = "program_status"
      -- With no session to resume, only its reports tell that a pane runs the program, so the
      -- look needs them. With one, they add a state, and a look goes without.
      local status = (id and rex.call or ask)("block.method", pane) or {}
      -- An empty table would become {} instead of [], so a session with no report has none.
      local records = status.records and #status.records > 0 and status.records or nil
      local reports, reporter = reporting(records)
      if id or reports then
        panes[#panes + 1] = {
          resumes = id, session_id = s.session_id, block_id = b.block_id, window_id = b.window_id,
          label = b.label, active = view ~= nil and b.window_id == view.active_window_id,
          front = shown and view ~= nil and b.window_id == view.active_window_id,
          hidden = view ~= nil and hidden(view, b.block_id),
          records = records, pid = pid or reporter,
        }
      else
        for _, r in ipairs(records or {}) do boards[b.block_id] = boards[b.block_id] or r.effective_app == "proj" end
      end
    end
  end
  local floats = floating(view)
  for i = first, #panes do
    local pane, beside = panes[i], {}
    pane.here = here
    pane.on_board = boards[focused[pane.window_id]] or false
    for _, b in ipairs(list.blocks or {}) do
      if b.window_id == pane.window_id and b.block_id == rex.args.here then
        pane.with_board = true
      elseif b.window_id == pane.window_id and b.block_id ~= pane.block_id and not (boards[b.block_id] and floats[b.block_id]) then
        beside[#beside + 1] = b.block_id
      end
    end
    pane.beside = #beside > 0 and beside or nil
  end
end
-- An empty table would become {} instead of [].
return {sessions = #sessions, panes = #panes > 0 and panes or nil}
`

// Panes returns the panes that run a program: those where Rex could resume a session of it, and
// those where it reports a status. It fails when it cannot look into every pane, because one that
// is left out looks like one that is not there.
func Panes(of Program) ([]Pane, error) { return findPanes(of, panesScript) }

func findPanes(of Program, script string) ([]Pane, error) {
	return findPanesWithin(context.Background(), of, script)
}

func findPanesWithin(ctx context.Context, of Program, script string) ([]Pane, error) {
	args, env, err := lookingAtPanes(of)
	if err != nil {
		return nil, err
	}
	out, err := within(ctx, env, "do", "--json", "--args", args, "-e", script)
	if err != nil {
		return nil, err
	}
	return readPanes(out, of)
}

// lookingAtPanes returns the arguments and the environment for a script that looks at the
// panes.
func lookingAtPanes(of Program) (args string, env []string, err error) {
	asked, err := json.Marshal(map[string]string{"here": os.Getenv("REX_BLOCK"), "program": of.Name, "resume": of.Resume, "app": of.App})
	// Rex refuses to run a script for a pane that is gone, though this one looks at them all.
	env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "REX_BLOCK=") })
	return string(asked), env, err
}

// readPanes reads what a script that looks at the panes found.
func readPanes(out []byte, of Program) ([]Pane, error) {
	var found struct {
		Sessions int `json:"sessions"`
		Panes    []struct {
			Resumes string `json:"resumes"`
			ID      string `json:"block_id"`
			Session string `json:"session_id"`
			Window  string `json:"window_id"`
			Label   string `json:"label"`
			Here    bool   `json:"here"`
			Active  bool   `json:"active"`
			Front   bool   `json:"front"`
			Hidden  bool   `json:"hidden"`
			OnBoard bool   `json:"on_board"`
			PID     int    `json:"pid"`

			Beside    []string `json:"beside"`
			WithBoard bool     `json:"with_board"`

			Records []struct {
				ID      string    `json:"id"`
				State   string    `json:"state"`
				Kind    string    `json:"kind"`
				Message string    `json:"msg"`
				Title   string    `json:"title"`
				App     string    `json:"effective_app"`
				Updated time.Time `json:"updated_at"`
			} `json:"records"`
		} `json:"panes"`
	}
	if err := json.Unmarshal(out, &found); err != nil {
		return nil, fmt.Errorf("rex do: %w", err)
	}
	if found.Sessions == 0 {
		return nil, errors.New("rex do: no Rex sessions, not even the one this runs in")
	}
	var panes []Pane
	for _, f := range found.Panes {
		// Rex keeps listing a program that ended for a few seconds.
		if f.PID > 0 && errors.Is(syscall.Kill(f.PID, 0), syscall.ESRCH) {
			continue
		}
		p := Pane{ID: f.ID, RexSession: f.Session, Tab: f.Window, Here: f.Here, Active: f.Active, Front: f.Front, Hidden: f.Hidden, OnBoard: f.OnBoard, Label: text.OneLine(given(f.Label, f.ID)), PID: f.PID, Beside: f.Beside, WithBoard: f.WithBoard, Resumes: f.Resumes}
		for _, r := range f.Records {
			if r.App == of.App {
				p.Reports = append(p.Reports, Report{ID: r.ID, State: r.State, Kind: r.Kind, Message: text.OneLine(r.Message), Title: text.OneLine(r.Title), Updated: r.Updated})
			}
		}
		panes = append(panes, p)
	}
	return panes, nil
}

// given returns the label of a pane when somebody gave it, and nothing for one that Rex gives by
// itself: the name of what the pane is, or a name made from the end of the pane's ID, as in "Block
// 89abcdef", once a label was taken away.
func given(label, pane string) string {
	if label == "shell" || label == "Block "+pane[max(0, len(pane)-8):] {
		return ""
	}
	return label
}

// Focus brings a pane to the front of its Rex session, and shows the tab of the pane in the Rex
// app, even when that Rex session is not the one on screen.
func Focus(p Pane) error {
	shown := false
	err := talkingTo(p.RexSession, func(t *talk) (err error) {
		shown, err = t.focus(p)
		return err
	})
	return focused(p, shown, err)
}

// Switch is Focus on the pane that a look finds. It reports false when the look finds none, or fails.
// The talk starts beside the look, because each of them takes most of its time to start a rex command.
func Switch(look func() (p Pane, found bool, err error)) (open bool, err error) {
	var p Pane
	var found bool
	var failed error
	looked := make(chan struct{})
	go func() {
		defer close(looked)
		p, found, failed = look()
	}()
	shown := false
	err = talking(func(t *talk) (err error) {
		<-looked
		if !found {
			return nil
		}
		if err := t.call("session.attach", in(p.RexSession, map[string]any{}), nil); err != nil {
			return err
		}
		shown, err = t.focus(p)
		return err
	})
	<-looked // a talk that never started did not wait for it
	switch {
	case failed != nil:
		return false, failed
	case !found:
		return false, nil
	case shown:
		return true, unseen(p, err)
	case errors.Is(err, errNotFound):
		return true, Focus(p) // the talk needs the pane that proj runs in too, and Focus does not
	case err != nil:
		return true, err
	}
	return true, show(p)
}

// focus is Focus for a talk that is attached to the pane's Rex session. shown is as in shows.
func (t *talk) focus(p Pane) (shown bool, err error) {
	if err := t.call("session.focus_block", in(p.RexSession, map[string]any{"block_id": p.ID}), nil); err != nil {
		return false, err
	}
	return t.shows(p)
}

// focused does what is left of Focus after the focus of a talk.
func focused(p Pane, shown bool, err error) error {
	switch {
	case shown:
		return unseen(p, err)
	case err != nil:
		return leftTab(p, err)
	}
	return show(p)
}

// shows is show without a rex command of its own, where nothing is left to choose or to explain: a
// single app, which does it. It reports whether the app is done with, and leaves any other case to
// show. An app that is slow to answer may still do it later, so it is not asked again.
func (t *talk) shows(p Pane) (done bool, err error) {
	var apps struct {
		Clients []struct {
			ID    string `json:"client_id"`
			State string `json:"connection_state"`
		} `json:"clients"`
	}
	if os.Getenv("REX_CLIENT") != "" || t.call("client.list", map[string]any{"kinds": []string{"app"}}, &apps) != nil ||
		len(apps.Clients) != 1 || apps.Clients[0].State == "lost" {
		return false, nil
	}
	err = t.call("client.perform", map[string]any{
		"client_id": apps.Clients[0].ID, "action": "session.select", "origin": "cli",
		"args": map[string]any{"session_id": p.RexSession, "window_id": p.Tab},
	}, nil)
	if err == nil || strings.Contains(err.Error(), "code=timeout") || errors.Is(err, errSilent) {
		return true, err
	}
	return false, nil
}

// Show shows the tab of a pane that OpenTab made in the Rex app.
func Show(id string) error {
	var p Pane
	shown := false
	err := talkingTo(id, func(t *talk) (err error) {
		if p, err = t.find(id); err == nil {
			shown, err = t.shows(p)
		}
		return err
	})
	switch {
	case shown:
		return unseen(p, err)
	case errors.Is(err, errNotFound):
		return errors.New("the tab has closed again")
	case err != nil:
		return err
	}
	return show(p)
}

func show(p Pane) error {
	// The app can stay on another tab when only the server changes tabs.
	_, err := run("do", "session.select", "session_id="+p.RexSession, "window_id="+p.Tab)
	return unseen(p, err)
}

// unseen is the error of show for that of the question to the app.
func unseen(p Pane, err error) error {
	switch {
	case err == nil:
		return nil
	case !p.Here:
		return fmt.Errorf("the tab is focused in another Rex session, which could not be shown: %w", err)
	case errors.Is(err, errNotFound): // no app is connected, only a terminal
		return nil
	}
	return fmt.Errorf("the tab is focused, but the Rex app may still show another tab: %w", err)
}

// MarkTab has the Rex app mark the tab of a pane as unread or as read, which its count on the Dock
// icon goes by. Without an app, or once the pane has closed, there is nothing to mark, which is no
// error.
func MarkTab(pane string, unread bool) error {
	// Without both of these, the app takes the tab in front, or turns the mark around.
	_, err := run("do", "client.tab.unread", "block_id="+pane, fmt.Sprintf("unread=%v", unread))
	if err == nil || errors.Is(err, errNotFound) {
		return nil
	}
	return fmt.Errorf("the tab could not be marked in Rex: %w", err)
}

// tabShell runs the command of a new tab, and makes way for the user's shell if it fails.
const tabShell = "/bin/sh"

// OpenTab runs a command in a new tab and returns its pane's ID. The tab closes when it ends
// well, and drops to a shell if not.
// A note, if there is one, stands above what the command prints, as tabNote has it.
func OpenTab(label, cwd, note string, command []string) (string, error) {
	// Rex leaves what a program reported to the shell, which has the process ID that Rex knows it
	// by, so the reports are cleared first.
	args := []string{
		"window", "new", tabLabel(label), "-c", cwd, "--json", "--",
		tabShell, "-c", `[ -z "$1" ] || printf '%s\n\n' "$1"; shift
"$@" || { printf '\033]7501;state=clear\033\\'; exec "${SHELL:-/bin/sh}" -l; }`, "sh", tabNote(note),
	}
	var tab struct {
		Panes []string `json:"block_ids"`
	}
	if err := query(&tab, append(args, command...)...); err != nil {
		return "", err
	}
	if len(tab.Panes) != 1 {
		return "", errors.New("rex window: the answer does not name the new tab's pane")
	}
	return tab.Panes[0], nil
}

// tabNote is a note as a tab prints it: its lines as text to show. A note can name a folder or a
// file, and the tab's terminal would obey what such a name has.
func tabNote(note string) string {
	lines := strings.Split(note, "\n")
	for i, line := range lines {
		lines[i] = text.Shown(line)
	}
	return strings.Join(lines, "\n")
}

// maxLabel is how many characters Rex allows in a label.
const maxLabel = 128

// tabLabel makes a name one that Rex takes for a tab. It cannot start with a dash, which would
// make it an option. A name has no escape sequences to take out: an escape character in one is
// a character like any other, and what follows it is part of the name.
func tabLabel(name string) string {
	label := []rune(strings.TrimLeft(text.Inert(name), "- "))
	return string(label[:min(len(label), maxLabel)])
}

// FocusRunning brings a pane that OpenTab made to the front, if its command still runs. It
// reports false when the command or the pane is gone.
func FocusRunning(id string) (bool, error) {
	var at Pane
	runs, shown := false, false
	err := talkingTo(id, func(t *talk) error {
		on, err := t.process("", id)
		switch {
		case err != nil:
			return err
		case on.Child == nil && on.Exit == nil:
			return errors.New("rex api: the answer does not say what runs in the tab")
		case on.Child == nil || on.Child.Name != tabShell:
			return nil
		}
		if at, err = t.find(id); err != nil {
			return err
		}
		runs = true
		shown, err = t.focus(at)
		return err
	})
	switch {
	case runs:
		return true, focused(at, shown, err)
	case errors.Is(err, errNotFound):
		return false, nil
	}
	return false, err
}

// process is what Rex says about the command of a pane: the one that runs, or how it ended where
// the pane is still there. An answer with neither does not say.
type process struct {
	Child *struct {
		Name string `json:"argv0"`
		PID  int    `json:"pid"`
	} `json:"child"`
	Front *struct {
		PID int `json:"pid"`
	} `json:"foreground"` // the first process of the group that gets the keys
	Exit *struct{} `json:"last_exit"`
}

// runs reports whether the pane runs a program, by its name: an upgrade can move it.
func (on process) runs(program string) bool {
	return on.Child != nil && filepath.Base(on.Child.Name) == filepath.Base(program)
}

func processOn(id string) (on process, err error) {
	err = query(&on, "block", "call", "-s", id, "-b", id, "process")
	return on, err
}

// find returns where a pane is, for a talk with its Rex session, and nothing of what runs there.
func (t *talk) find(id string) (Pane, error) {
	var v view
	if err := t.call("session.view", map[string]any{}, &v); err != nil {
		return Pane{}, err
	}
	at := Pane{ID: id, RexSession: v.Session}
	for _, w := range v.Windows {
		for _, l := range w.Layers {
			for _, b := range l.Blocks {
				if b.ID == id {
					at.Tab = w.ID
				}
				at.Here = at.Here || b.ID == os.Getenv("REX_BLOCK")
			}
		}
	}
	if at.Tab == "" {
		return Pane{}, fmt.Errorf("rex api: %w", errNotFound)
	}
	return at, nil
}

// sigwinch is SIGWINCH on macOS. The package is built for a browser too, where syscall
// lacks the name.
const sigwinch = syscall.Signal(28)

// Float shows or hides a floating pane, known by its label and the name of the program that it
// runs. A Rex server has one such pane at most: when it belongs to another tab, or to another Rex
// session, a new one opens over the current tab and the other is closed, in that order, so that a
// failure leaves one. A Rex session that has ended or cannot be read is passed over. Calls take
// turns, so that each one sees the pane that the one before it opened, and the command that runs
// there.
//
// The pane closes when the command exits. Rex keeps one whose command failed at once, with the
// error in it: that one is closed where another is hidden, and replaced where another is shown.
// A pane with the label that runs another program is left alone: it is the user's, or Rex
// restarted and gave the pane a shell.
//
// Float calls shows right before a pane comes up, whether that is a new one or was hidden. The
// program of one that was hidden then gets a SIGWINCH, which does nothing to a program that does
// not look out for it. There can be no shows.
func Float(label string, command []string, env map[string]string, shows func()) error {
	turn, err := floatTurn(label)
	if err != nil {
		return err
	}
	defer turn.Close()
	if shows == nil {
		shows = func() {}
	}
	return talking(func(t *talk) error { return t.float(label, command, env, shows) })
}

func (t *talk) float(label string, command []string, env map[string]string, shows func()) error {
	view, err := t.view()
	if err != nil {
		return noPane(err)
	}
	var here *layer // the pane over the current tab, the one in front if a slow Rex made two
	var ended bool  // whether its command has
	var rest []layer
	for _, w := range view.Windows {
		for _, l := range w.Layers {
			if !l.floats(label) {
				continue
			}
			ours, failed, err := t.ours(l, command[0])
			if err != nil {
				return err
			}
			if !ours {
				continue
			}
			if w.ID != view.Active || failed && l.State == minimized {
				rest = append(rest, l)
				continue
			}
			if here != nil {
				rest = append(rest, *here)
			}
			here, ended = &l, failed
		}
	}
	var made struct {
		Panes []string `json:"block_ids"`
	}
	switch {
	case here == nil:
		shows()
		err = t.call("session.new_layer", map[string]any{
			"bounds": []float64{0.05, 0.08, 0.9, 0.84},
			"focus":  true,
			"layout": map[string]any{"block": map[string]any{
				"flavor":  "com.superlogical.terminal.shell",
				"label":   label,
				"options": map[string]any{"command": command, "env": env},
			}},
		}, &made)
		// A new pane belongs to this command, and takes the size that the app has for it only once
		// the command gives it up or ends. The calls below can take half a second.
		for _, pane := range made.Panes {
			_ = t.call("session.disown_block", map[string]any{"block_ids": []string{pane}}, nil)
		}
	case ended:
		err = t.close(*here)
	case here.State == minimized:
		shows()
		if on, err := t.process("", here.Blocks[0].ID); err == nil && on.runs(command[0]) && on.Child.PID > 0 {
			_ = syscall.Kill(on.Child.PID, sigwinch)
		}
		err = t.call("session.set_layer_state", map[string]any{"layer_id": here.ID, "state": "normal", "focus": true}, nil)
	default:
		err = t.hide(*here)
	}
	for _, l := range rest {
		if err == nil {
			err = t.close(l)
		}
	}
	if err == nil {
		err = t.closeElsewhere(view.Session, label, command[0])
	}
	for _, pane := range made.Panes {
		t.starts(pane, command[0])
	}
	return err
}

// ours reports whether a floating pane runs a program, or has it as the command that failed. One
// that has closed does not.
func (t *talk) ours(l layer, program string) (ours, failed bool, err error) {
	on, err := t.process(l.session, l.Blocks[0].ID)
	if errors.Is(err, errNotFound) || on.Child != nil && !on.runs(program) {
		return false, false, nil
	}
	return err == nil, on.Child == nil && on.Exit != nil, err
}

// closeElsewhere closes the floating panes with a label that run a program in every Rex session but
// the current one. It goes on after a Rex session or pane that it cannot read.
func (t *talk) closeElsewhere(current, label, program string) error {
	var listed struct {
		Sessions []struct {
			ID string `json:"session_id"`
		} `json:"sessions"`
	}
	if err := t.call("session.list", map[string]any{}, &listed); err != nil {
		return err
	}
	var failed error
	for _, s := range listed.Sessions {
		if s.ID == current {
			continue
		}
		var attached struct {
			View view `json:"view"`
		}
		// Rex answers for another session only once the talk is attached to it.
		if t.call("session.attach", map[string]any{"session_id": s.ID}, &attached) != nil {
			continue
		}
		for _, w := range attached.View.Windows {
			for _, l := range w.Layers {
				if !l.floats(label) {
					continue
				}
				l.session = s.ID
				if ours, _, err := t.ours(l, program); err == nil && ours {
					failed = cmp.Or(failed, t.close(l))
				}
			}
		}
	}
	return failed
}

// startLimit is how long Float keeps its turn for a new pane whose command does not start.
const startLimit = 3 * time.Second

// starts waits until a new pane runs its command, or has ended it. The user's login shell runs in
// the pane first, and the next call of Float would take that for a program of the user's.
func (t *talk) starts(pane, command string) {
	for began := time.Now(); time.Since(began) < startLimit; time.Sleep(5 * time.Millisecond) {
		on, err := t.process("", pane)
		if err != nil || on.runs(command) || on.Child == nil && on.Exit != nil {
			return
		}
	}
}

// Hide hides the pane that this process runs in, as Float does, when it is the floating pane
// with that label. It does nothing in any other pane, nor when the pane is hidden already.
func Hide(label string) error {
	turn, err := floatTurn(label)
	if err != nil {
		return err
	}
	defer turn.Close()
	return talking(func(t *talk) error {
		view, err := t.view()
		if err != nil {
			return noPane(err)
		}
		for _, w := range view.Windows {
			for _, l := range w.Layers {
				if l.floats(label) && l.Blocks[0].ID == os.Getenv("REX_BLOCK") && l.State != minimized {
					return t.hide(l)
				}
			}
		}
		return nil
	})
}

// noPane is the error of a view that Rex has none of, in words for the user: the pane that the
// command runs for has closed, as that of a tmux which outlived it and is attached elsewhere.
func noPane(err error) error {
	if errors.Is(err, errNotFound) {
		return fmt.Errorf("the pane that this runs in has closed, so Rex has no tab to show the board over; run it in a pane of Rex (%w)", err)
	}
	return err
}

// floatTurn waits for the turn to show or hide the floating pane with a label.
//
// Where the system refuses the file of the lock, as in a cache folder that cannot be written
// to, there is no turn to wait for and the result is nil, which can be closed: the key is worth
// more than the turn. Two presses at once can then make two panes, and the next one closes the
// second.
func floatTurn(label string) (*lock.Held, error) {
	turn, err := lock.Named("float " + label)
	if _, refused := errors.AsType[syscall.Errno](err); refused {
		return nil, nil
	}
	return turn, err
}

// view is what a Rex session shows.
type view struct {
	Session string `json:"session_id"`
	Active  string `json:"active_window_id"`
	Windows []struct {
		ID     string  `json:"window_id"`
		Layers []layer `json:"layers"`
	} `json:"windows"`
}

func (t *talk) view() (v view, err error) {
	err = t.call("session.view", map[string]any{}, &v)
	if err == nil && v.Active == "" {
		err = errors.New("rex api: the answer names no tab, not even the one this runs in")
	}
	if err == nil && v.Session == "" {
		err = errors.New("rex api: the answer does not name the Rex session this runs in")
	}
	return v, err
}

// minimized is the state of a layer that is hidden.
const minimized = "minimized"

type layer struct {
	ID     string `json:"layer_id"`
	Kind   string `json:"kind"`
	State  string `json:"state"` // minimized, or empty
	Blocks []struct {
		ID    string `json:"block_id"`
		Label string `json:"label"`
	} `json:"blocks"`

	session string // the ID of its Rex session, or empty for the current one
}

// floats reports whether the layer is a floating pane with a label. Rex configurations can
// put a prefix such as "A2 - " before the label.
func (l layer) floats(label string) bool {
	return l.Kind == "floating" && len(l.Blocks) == 1 &&
		(l.Blocks[0].Label == label || strings.HasSuffix(l.Blocks[0].Label, " - "+label))
}

// process returns what runs in a pane of a Rex session, or of the current one for an empty ID.
func (t *talk) process(session, pane string) (on process, err error) {
	err = t.call("block.method", in(session, map[string]any{"block_id": pane, "method": "process"}), &on)
	return on, err
}

func (t *talk) hide(l layer) error {
	return t.call("session.set_layer_state", map[string]any{"layer_id": l.ID, "state": minimized}, nil)
}

// in names the Rex session of a call in its input, unless that is the current one.
func in(session string, input map[string]any) map[string]any {
	if session != "" {
		input["session_id"] = session
	}
	return input
}

// close closes a layer, with the pane in it. One that has closed by itself is no error.
func (t *talk) close(l layer) error {
	err := t.call("session.close_layer", in(l.session, map[string]any{"layer_id": l.ID}), nil)
	if errors.Is(err, errNotFound) {
		return nil
	}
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

// exitNotFound is the exit code of the rex command for a target that does not exist.
const exitNotFound = 3

// callLimit is how long a rex command may take. Rex itself gives up on a request after 10
// seconds, so only a rex command that hangs comes this far.
var callLimit = 20 * time.Second

func run(args ...string) ([]byte, error) { return within(context.Background(), nil, args...) }

// within runs the rex command and ends it at callLimit, or with ctx. A nil env is that of this
// process.
func within(ctx context.Context, env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "rex", args...)
	cmd.Env = env
	// What rex started can hold its output open after rex itself is ended.
	cmd.WaitDelay = time.Second
	out, err := output(cmd)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("rex %s: no answer in %s", args[0], callLimit)
	}
	return out, err
}

func output(cmd *exec.Cmd) ([]byte, error) {
	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return nil, failure(cmd.Args[1], exit, exit.Stderr)
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return out, nil // rex ended well, and left a process that holds the output open
	}
	return out, err
}

// failure is the error of a rex command that failed, with what it said, or else how it ended.
func failure(command string, exit *exec.ExitError, said []byte) error {
	if exit.ExitCode() == exitNotFound {
		return fmt.Errorf("rex %s: %w", command, errNotFound)
	}
	return fmt.Errorf("rex %s: %s", command, cmp.Or(strings.TrimSpace(string(said)), exit.Error()))
}
