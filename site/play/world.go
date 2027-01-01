//go:build js && wasm

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/usage"
)

// Age is how old something is.
type Age = time.Duration

const (
	opus   = "claude-opus-5-6"
	fable  = "claude-fable-5-2"
	sonnet = "claude-sonnet-5-6"
	haiku  = "claude-haiku-5-5"
)

// world is a made-up workspace with its sessions. Its files are what rex-proj, Claude Code, Codex and
// Amp would leave on disk, so that the board reads them as it does anywhere.
type world struct {
	projects string // the folder of the projects
	config   string // the folder of Claude Code, which all worlds share
	name     string // tells its sessions from those of another world
	start    time.Time
	open     []sessions.OpenSession
	numbers  map[string]int  // the last project number of each category
	talks    map[string]talk // what each session holds, by its ID
	saved    map[string]bool // the sessions whose checkpoint has all that they said, by their IDs
}

// making is held while a world is made: all of them write the limits to the same files.
var making sync.Mutex

// newWorld makes one below a folder, with what a list of entries has in it.
func newWorld(root string, list func(*world) []entry) *world {
	making.Lock()
	defer making.Unlock()
	w := &world{projects: root, config: "/claude", name: filepath.Base(root), start: time.Now(), numbers: map[string]int{}, talks: map[string]talk{}, saved: map[string]bool{}}
	must(os.Setenv("CLAUDE_CONFIG_DIR", w.config))
	must(os.Setenv("HOME", "/home"))
	must(os.MkdirAll(filepath.Join(w.config, "projects", "-made-up"), 0o755))
	must(os.MkdirAll("/home/.cache/proj", 0o755))
	for _, e := range list(w) {
		e.talk.title = e.title
		id := ""
		switch {
		case e.label != "":
			id = w.session(e.talk)
		case e.dir != "":
			id = w.transcript(e.talk)
		}
		if e.title != "" {
			w.project(e, id)
		}
	}
	w.limits()
	return w
}

// entry is a project with its session, if it has one, or a session of no project.
type entry struct {
	category, title, status string
	talk
}

// step is a tool that a session called, with what it says of it.
type step struct{ command, does string }

// talk is a made-up session: what Rex has of it, and what its transcript holds.
type talk struct {
	title               string // of its project, if it has one
	label, state, model string
	dir, branch         string
	you                 string // what the user asked last
	steps               []any  // each a message, as a string, or a step
	ago                 Age
	asks                string // the error that it failed with
	then                string // what it says to the user while the visitor watches, for one at work
	recap               string
	settled             string // what the checkpoint of its project keeps
	workers             []sessions.Worker
}

// place is the pane of an open session, a letter for its tab and a number, and what the session is
// called. Both are empty for one that is closed.
func (t talk) place() (at, name string) {
	at, name, _ = strings.Cut(t.label, " - ")
	if at != "" && t.title != "" {
		name = t.title
	}
	return at, name
}

// transcript writes that of a session, and returns its ID.
func (w *world) transcript(t talk) string {
	_, name := t.place()
	id := w.name + "-" + strings.ReplaceAll(strings.ToLower(cmp.Or(name, t.title)), " ", "-") // a folder can have several
	w.talks[id] = t
	var out strings.Builder
	line := func(at time.Time, more map[string]any) {
		all := map[string]any{"cwd": "/made/up/" + t.dir, "gitBranch": t.branch, "timestamp": at.UTC().Format(time.RFC3339)}
		maps.Copy(all, more)
		text, err := json.Marshal(all)
		must(err)
		out.Write(append(text, '\n'))
	}
	says := func(at time.Time, content map[string]any) {
		line(at, map[string]any{"type": "assistant", "message": map[string]any{"model": t.model, "content": []any{content}}})
	}
	recap := func(at time.Time) {
		if t.recap != "" {
			line(at, map[string]any{"type": "system", "subtype": "away_summary", "content": t.recap})
		}
	}
	end := w.start.Add(-t.ago)
	says(end.Add(-90*time.Minute), map[string]any{"type": "text", "text": "I will read the code first."})
	if t.state == "working" {
		recap(end.Add(-50 * time.Minute))
	}
	for i, s := range t.steps {
		at := end.Add(-time.Minute * Age(len(t.steps)-1-i))
		switch s := s.(type) {
		case string:
			says(at, map[string]any{"type": "text", "text": s})
		case step:
			says(at, map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]any{"command": s.command, "description": s.does}})
		}
	}
	if t.state != "working" {
		recap(end)
	}
	must(os.WriteFile(filepath.Join(w.config, "projects", "-made-up", id+".jsonl"), []byte(out.String()), 0o600))
	return id
}

// session has a session open.
func (w *world) session(t talk) string {
	id := w.transcript(t)
	open := sessions.OpenSession{Pane: "pane-" + id, Claude: id, RexSession: "made-up", Tab: "tab-" + t.label[:1], Here: true, Label: t.label, State: t.state, Since: w.start.Add(-t.ago), Workers: t.workers}
	open.Message = t.asks
	w.open = append(w.open, open)
	w.saved[id] = t.state == "idle" && t.settled != "" && t.ago >= 90*time.Minute // the others said more since
	return id
}

// beside returns the other panes in the tab of a session.
func (w *world) beside(s sessions.OpenSession) []string {
	var panes []string
	for _, other := range w.open {
		if other.Tab == s.Tab && other.Pane != s.Pane {
			panes = append(panes, other.Pane)
		}
	}
	return panes
}

// close takes a session out of its pane, and reports whether it was in one. What it holds stays, for
// enter to resume it.
func (w *world) close(s sessions.OpenSession) bool {
	at := slices.IndexFunc(w.open, func(open sessions.OpenSession) bool { return open.Pane == s.Pane })
	if at < 0 {
		return false
	}
	w.open = slices.Delete(w.open, at, at+1)
	t := w.talks[s.Claude]
	t.label, t.state = "", "idle"
	w.talks[s.Claude] = t
	return true
}

// save has a session save a checkpoint of its project, as /proj does.
func (w *world) save(s sessions.OpenSession, p project.Project) error {
	at := slices.IndexFunc(w.open, func(open sessions.OpenSession) bool { return open.Pane == s.Pane })
	if at < 0 {
		return errors.New("the session is not in it any more")
	}
	t := w.talks[s.Claude]
	if t.settled == "" {
		for _, step := range t.steps {
			if said, ok := step.(string); ok {
				t.settled = said
			}
		}
		w.talks[s.Claude] = t
	}
	if p.Checkpoint == "" {
		appendTo(filepath.Join(p.Dir, "README.md"), t.checkpoint()+"\n")
	}
	w.ends(&w.open[at], "The checkpoint is saved in README.md.")
	w.saved[s.Claude] = true
	return nil
}

// closed is a session that has ended, and that enter resumes.
func closed(dir, you, said string, days int) talk {
	return talk{state: "idle", model: opus, dir: dir, branch: "main", you: you, steps: []any{said}, settled: said, ago: Age(days) * 24 * time.Hour}
}

// runs is a worker on a model, such as "Sonnet 5.6", that started some seconds ago.
func (w *world) runs(model, name string, seconds int) sessions.Worker {
	return sessions.Worker{Name: name, State: "working", Model: model, Since: w.start.Add(-Age(seconds) * time.Second)}
}

// rests is a worker on a model that started some seconds ago, and has been idle for the last ones of them.
func (w *world) rests(model, name string, seconds, idle int) sessions.Worker {
	worker := w.runs(model, name, seconds)
	worker.State, worker.Changed = "idle", w.start.Add(-Age(idle)*time.Second)
	return worker
}

// ask has the session at work that has something to say end its turn with it, and returns its place.
func (w *world) ask() string {
	place := ""
	for i := range w.open {
		open := &w.open[i]
		t := w.talks[open.Claude]
		if t.then == "" || open.State != "working" {
			continue
		}
		t.steps = nil
		w.talks[open.Claude] = t
		w.ends(open, t.then)
		place, _ = t.place()
	}
	return place
}

// ends has an open session end its turn with a message.
func (w *world) ends(open *sessions.OpenSession, said string) {
	t := w.talks[open.Claude]
	line, err := json.Marshal(map[string]any{
		"cwd": "/made/up/" + t.dir, "gitBranch": t.branch, "timestamp": time.Now().UTC().Format(time.RFC3339),
		"type": "assistant", "message": map[string]any{"model": t.model, "content": []any{map[string]any{"type": "text", "text": said}}},
	})
	must(err)
	appendTo(filepath.Join(w.config, "projects", "-made-up", open.Claude+".jsonl"), string(line)+"\n")
	t.state, t.steps = "done", append(slices.Clone(t.steps), said)
	w.talks[open.Claude] = t
	open.State, open.Since = "done", time.Now()
}

func appendTo(file, text string) {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o600)
	must(err)
	_, err = f.WriteString(text)
	must(err)
	must(f.Close())
}

func (w *world) project(e entry, session string) {
	w.numbers[e.category]++
	number := w.numbers[e.category]
	dir := filepath.Join(w.projects, e.category, fmt.Sprintf("P-%03d %s", number, e.title))
	must(os.MkdirAll(dir, 0o755))
	head, text := "status: "+e.status+"\n", ""
	if session != "" {
		text = e.checkpoint() + "\n"
		head += "claude_session: " + session + "\n"
	}
	if e.status == "done" {
		head += "finished: " + w.start.Add(-Age(number)*24*time.Hour).UTC().Format(time.RFC3339) + "\n"
	}
	readme := filepath.Join(dir, "README.md")
	must(os.WriteFile(readme, []byte("---\n"+head+"---\n"+text), 0o600))
	month := w.start.Add(-30 * 24 * time.Hour)
	must(os.Chtimes(readme, month, month))
}

// create makes a project for a session, as rex-proj does for the key that asks for one.
func (w *world) create(n board.New) (project.Project, string, error) {
	none := project.Project{}
	cwd, err := claude.SessionDir(n.Session)
	if err != nil {
		return none, "", err
	}
	dir, err := project.Create(filepath.Join(w.projects, n.Category), n.Title)
	if err != nil {
		return none, "", err
	}
	if _, err := project.Record(w.projects, dir, n.Session, cwd, func(string) bool { return true }); err != nil {
		return none, "", err
	}
	p, err := project.Load(dir)
	p.Category = n.Category // Load takes it from REXPROJ, which the page does not set
	return p, p.FullName() + ": linked. Type /proj in the session to save a checkpoint.", err
}

// limits writes what Claude Code, and rex-proj for Codex and Amp, keep of the usage limits.
func (w *world) limits() {
	in := func(d Age) string { return w.start.Add(d).UTC().Format(time.RFC3339) }
	const day = 24 * time.Hour
	write := func(file string, value any) {
		text, err := json.Marshal(value)
		must(err)
		must(os.WriteFile(file, text, 0o600))
	}
	write(filepath.Join(w.config, ".claude.json"), map[string]any{"cachedUsageUtilization": map[string]any{
		"fetchedAtMs": w.start.UnixMilli(),
		"utilization": map[string]any{
			"five_hour": map[string]any{"utilization": 38, "resets_at": in(3 * time.Hour)},
			"seven_day": map[string]any{"utilization": 41, "resets_at": in(3 * day)},
			"limits":    []any{map[string]any{"group": "weekly", "percent": 22, "resets_at": in(3 * day), "scope": map[string]any{"model": map[string]any{"display_name": "Fable"}}}},
		},
	}})
	keep := func(name string, limits usage.Limits) {
		limits.At, limits.Looked = w.start, w.start
		must((&usage.Store{Name: name}).Keep(limits))
	}
	keep("codex", usage.Limits{Each: []usage.Limit{{Name: usage.AllModels, Used: 9, Resets: w.start.Add(20 * day), Window: 30 * day}}})
	keep("amp", usage.Limits{Balance: "$20.00 of credit left"})
}
