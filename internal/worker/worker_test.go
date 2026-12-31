package worker

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/carlisia/rex-proj/internal/claude"
)

// sleeper starts a process that runs until the test ends it.
func sleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("cat")
	if _, err := cmd.StdinPipe(); err != nil { // which closes with this process, however that ends
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd
}

// Process IDs that no system gives out, for a Claude Code that the tests do not run.
const (
	nobody  = 99999999
	another = 99999998
)

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{filepath.Join(t.TempDir(), "workers")}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// ids returns the IDs of the workers that the store lists.
func ids(t *testing.T, s Store) string {
	t.Helper()
	workers, err := s.List()
	must(t, err)
	var all []string
	for _, worker := range workers {
		all = append(all, worker.ID)
	}
	return strings.Join(all, " ")
}

func TestParentIsWrittenAndRead(t *testing.T) {
	for text, want := range map[string]Parent{
		"session:s1,block:b1,pid:7": {Session: "s1", Pane: "b1", PID: 7, Born: bornOf(7)},
		"session:s1":                {Session: "s1"},
		"block:b1,pid:7":            {Pane: "b1", PID: 7, Born: bornOf(7)},
		" session:s1 , pid:7 ":      {Session: "s1", PID: 7, Born: bornOf(7)},
	} {
		got, err := ParseParent(text)
		if err != nil || got != want {
			t.Errorf("%q reads as %+v, %v", text, got, err)
		}
		if back, err := ParseParent(got.String()); err != nil || back != want {
			t.Errorf("%q, written as %q, reads as %+v, %v", text, got, back, err)
		}
	}
	for _, text := range []string{"", "s1", "block:b1", "pid:7", "session:s1,pid:x", "session:s1,pid:0", "session:s1,tab:2", "session:"} {
		if got, err := ParseParent(text); err == nil {
			t.Errorf("%q reads as %+v, want an error", text, got)
		}
	}
}

// The session to report to is the one that is named, before the one that the environment
// names, before the Claude Code that runs the command.
func TestParentHere(t *testing.T) {
	set := func(named, session, block, pid string) {
		t.Setenv(ParentEnv, named)
		t.Setenv("CLAUDE_CODE_SESSION_ID", session)
		t.Setenv("REX_BLOCK", block)
		t.Setenv("CLAUDE_PID", pid)
	}
	set("session:env", "claude", "block:b1", itoa(nobody))
	for flag, want := range map[string]Parent{
		"session:flag": {Session: "flag"},
		"":             {Session: "env"},
	} {
		if got, err := ParentHere(flag); err != nil || got != want {
			t.Errorf("with --parent %q: %+v, %v", flag, got, err)
		}
	}
	set("", "claude", "block:b1", itoa(nobody))
	if got, err := ParentHere(""); err != nil || got != (Parent{Session: "claude", Pane: "b1", PID: nobody}) {
		t.Errorf("from Claude Code: %+v, %v", got, err)
	}
	// A shell in a Rex pane is no session, and neither is a pane whose Claude Code is unknown.
	for _, env := range [][]string{{"", "block:b1", ""}, {"", "", "7"}, {"", "", ""}} {
		set("", env[0], env[1], env[2])
		if got, err := ParentHere(""); err == nil || !strings.Contains(err.Error(), ParentEnv) {
			t.Errorf("with %q: %+v, %v, want an error that names %s", env, got, err, ParentEnv)
		}
	}
	set("tab:2", "claude", "block:b1", itoa(nobody))
	if got, err := ParentHere(""); err == nil || !strings.Contains(err.Error(), ParentEnv) {
		t.Errorf("with a %s that cannot be read: %+v, %v", ParentEnv, got, err)
	}
	// The process of a parent is told from a later one with its ID by when it started.
	set("", "claude", "block:b1", itoa(os.Getpid()))
	here, err := ParentHere("")
	if born, _ := process(os.Getpid()); err != nil || born == "" || here.Born != born {
		t.Errorf("the parent %+v does not say when its process started (%q): %v", here, born, err)
	}
}

// What a worker starts reports to the session that the worker itself is with by now: the
// environment has the one from when it was started. Another session that is named there stays.
func TestParentHereFollowsTheWorkerAround(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	s, err := Open()
	must(t, err)
	me, other := os.Getpid(), sleeper(t).Process.Pid
	cleared := Parent{Session: "s2", Pane: "b1", PID: me, Born: bornOf(me)}
	resumed := Parent{Session: "s2", Pane: "b2", PID: me, Born: bornOf(me)}
	must(t, s.Put(Worker{ID: "cleared", State: Working, Parent: cleared}))
	must(t, s.Put(Worker{ID: "resumed", State: Working, Parent: resumed}))
	must(t, s.Put(Worker{ID: "over", State: Working, Parent: resumed, PID: nobody}))
	before := Parent{Session: "s1", Pane: "b1", PID: nobody}
	elsewhere := Parent{Session: "s9", Pane: "b9", PID: other, Born: bornOf(other)}
	for name, tt := range map[string]struct {
		around    string
		env, want Parent
	}{
		"the session was cleared":          {"cleared", Parent{Session: "s1", Pane: "b1", PID: me}, cleared},
		"it was resumed and cleared":       {"resumed", before, resumed},
		"a session by its ID alone":        {"resumed", Parent{Session: "s9"}, Parent{Session: "s9"}},
		"a session of another Claude Code": {"resumed", elsewhere, elsewhere},
		"the worker is over":               {"over", before, before},
		"the worker is not on record":      {"none", before, before},
		"the environment names no worker":  {"", before, before},
	} {
		t.Setenv(IDEnv, tt.around)
		t.Setenv(ParentEnv, tt.env.String())
		if got, err := ParentHere(""); err != nil || got != tt.want {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, tt.want)
		}
	}
}

// bornOf is when a process started, or "" for one that does not run.
func bornOf(pid int) string {
	born, _ := process(pid)
	return born
}

func itoa(n int) string { return Parent{PID: n}.String()[len("pid:"):] }

func TestParentIn(t *testing.T) {
	me := os.Getpid()
	born, _ := process(me)
	for name, tt := range map[string]struct {
		parent Parent
		block  string
		pid    int
		want   bool
	}{
		"the pane and the process":     {Parent{Pane: "b1", PID: nobody}, "block:b1", nobody, true},
		"a pane named without a lead":  {Parent{Pane: "b1", PID: nobody}, "b1", nobody, true},
		"another pane":                 {Parent{Pane: "b1", PID: nobody}, "block:b2", nobody, false},
		"another process":              {Parent{Pane: "b1", PID: nobody}, "block:b1", another, false},
		"no process":                   {Parent{Pane: "b1"}, "block:b1", 0, false},
		"no pane":                      {Parent{Session: "s1", PID: nobody}, "", nobody, false},
		"the process as it started":    {Parent{Pane: "b1", PID: me, Born: born}, "block:b1", me, true},
		"a later process with its ID":  {Parent{Pane: "b1", PID: me, Born: "1.000000"}, "block:b1", me, false},
		"a process that is gone since": {Parent{Pane: "b1", PID: nobody, Born: born}, "block:b1", nobody, false},
	} {
		if got := tt.parent.In(tt.block, tt.pid); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}

// A worker is over when its process is gone, when another process has that ID, or when its
// time is up, with nobody saying so.
func TestAlive(t *testing.T) {
	now := time.Now()
	running, err := Worker{}.Bound(sleeper(t).Process.Pid)
	must(t, err)
	if running.Born == "" {
		t.Error("a process does not tell when it started")
	}
	reused := running
	reused.Born = "1.000000"
	timed := running
	timed.Until = now.Add(-time.Second)
	for name, tt := range map[string]struct {
		worker Worker
		want   bool
	}{
		"a process that runs":         {running, true},
		"another process with its ID": {reused, false},
		"a process and a time, past":  {timed, false},
		"a process that never was":    {Worker{PID: nobody}, false},
		"no process and no time":      {Worker{}, true},
		"a time to come":              {Worker{Until: now.Add(time.Minute)}, true},
		"a time that has come":        {Worker{Until: now}, false},
	} {
		if got := tt.worker.Alive(now); got != tt.want {
			t.Errorf("%s: alive %v, want %v", name, got, tt.want)
		}
	}

	// Killed, with nobody to report it.
	killed := sleeper(t)
	worker, err := Worker{}.Bound(killed.Process.Pid)
	must(t, err)
	must(t, killed.Process.Kill())
	// Until its parent asks how it ended, the process is still listed, and is over all the same.
	for range 200 {
		if !worker.Alive(time.Now()) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if worker.Alive(time.Now()) {
		t.Error("a killed process that nobody has waited for counts as running")
	}
	_ = killed.Wait()
	if worker.Alive(time.Now()) {
		t.Error("a process that is gone counts as running")
	}
	if _, err := (Worker{}).Bound(killed.Process.Pid); err == nil {
		t.Error("a worker was bound to a process that is gone")
	}
	if _, err := (Worker{}).Bound(0); err == nil {
		t.Error("a worker was bound to no process")
	}
}

func TestStore(t *testing.T) {
	s := newStore(t)
	if got := ids(t, s); got != "" {
		t.Fatalf("a store that was never written lists %q", got)
	}
	at := time.Now()
	must(t, s.Put(Worker{ID: "fm/b", State: Working, Since: at.Add(time.Second)}))
	must(t, s.Put(Worker{ID: "fm/a", State: Working, Since: at.Add(time.Second)}))
	must(t, s.Put(Worker{ID: "old", Title: "The old one", State: Idle, Since: at}))
	must(t, s.Put(Worker{ID: "over", State: Working, Until: at.Add(-time.Hour), Since: at}))
	if got := ids(t, s); got != "old fm/a fm/b" {
		t.Errorf("listed %q, want the ones that run, oldest first", got)
	}
	// A worker with an ID takes the place of the one before it.
	must(t, s.Put(Worker{ID: "old", State: Blocked, Note: "approve it", Since: at}))
	workers, err := s.List()
	must(t, err)
	if got := workers[0]; got.State != Blocked || got.Title != "" || got.Name() != "old" {
		t.Errorf("the worker that was put again is %+v", got)
	}

	got, err := s.Change("old", func(worker *Worker) { worker.State, worker.ID = Working, "another" })
	if err != nil || got.State != Working || got.Note != "approve it" || got.ID != "old" {
		t.Errorf("the changed worker is %+v, %v", got, err)
	}
	for _, id := range []string{"none", "over"} {
		if _, err := s.Change(id, func(*Worker) { t.Errorf("%s was changed", id) }); !errors.Is(err, ErrNone) {
			t.Errorf("a change to %s: %v", id, err)
		}
	}

	must(t, s.Drop("old"))
	must(t, s.Drop("old"))
	must(t, s.Drop("never there"))
	if got := ids(t, s); got != "fm/a fm/b" {
		t.Errorf("listed %q after one was dropped", got)
	}
	for _, id := range []string{"", " x", "a  b", "a\tb", "a\x1b[31mb", strings.Repeat("x", maxID+1)} {
		if err := s.Put(Worker{ID: id}); err == nil {
			t.Errorf("a worker was put with the ID %q", id)
		}
	}
	if info, err := os.Stat(s.dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the store is open to others: %v, %v", info.Mode(), err)
	}
}

// Changes to one worker at the same time all count, and whoever reads meanwhile reads a whole
// worker.
func TestChangesTakeTurns(t *testing.T) {
	s := newStore(t)
	must(t, s.Put(Worker{ID: "x", State: Working}))
	const writers, each = 8, 25
	var wg sync.WaitGroup
	stop := make(chan struct{})
	misses := make(chan int, 1)
	go func() {
		missed := 0
		for {
			select {
			case <-stop:
				misses <- missed
				return
			default:
				if workers, err := s.List(); err != nil || len(workers) != 1 {
					missed++
				}
			}
		}
	}()
	for w := range writers {
		wg.Go(func() {
			for range each {
				var err error
				if w%2 == 0 {
					_, err = s.Change("x", func(worker *Worker) { worker.Note += "n" })
				} else {
					_, err = s.Change("x", func(worker *Worker) { worker.Title += "t" })
				}
				if err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	close(stop)
	if missed := <-misses; missed > 0 {
		t.Errorf("%d reads found no whole worker", missed)
	}
	workers, err := s.List()
	must(t, err)
	if want := writers / 2 * each; len(workers) != 1 || len(workers[0].Note) != want || len(workers[0].Title) != want {
		t.Errorf("after %d changes to each, the note has %d and the title %d", want, len(workers[0].Note), len(workers[0].Title))
	}
	if left, _ := filepath.Glob(filepath.Join(s.dir, ".put-*")); len(left) > 0 {
		t.Errorf("files left from writing: %q", left)
	}
}

// What a worker says is shown on a board, so it is read as one line of plain text. A file
// that is no worker of the store is passed over.
func TestReadMakesTextSafe(t *testing.T) {
	s := newStore(t)
	must(t, s.Put(Worker{ID: "x", Title: "red \x1b[31malert\x1b[0m\nnow", Note: "a\tb  c\x07", Model: "\x1b[2JOpus\n5.6", State: Working}))
	workers, err := s.List()
	must(t, err)
	if got := workers[0]; got.Title != "red alert now" || got.Note != "a b c" || got.Model != "Opus 5.6" {
		t.Errorf("read the title %q, the note %q and the model %q", got.Title, got.Note, got.Model)
	}
	// No control character gets through, the one-character form of "escape [" among them,
	// neither from a report nor from a change to one.
	var every strings.Builder
	for r := range rune(0xa0) {
		every.WriteString("x" + string(r))
	}
	must(t, s.Put(Worker{ID: "x", Title: every.String(), Note: every.String(), Model: every.String(), State: Working}))
	for range 2 {
		workers, err := s.List()
		must(t, err)
		got := workers[0]
		for _, text := range []string{got.Title, got.Name(), got.Note, got.Model} {
			if text == "" || strings.ContainsFunc(text, unicode.IsControl) {
				t.Errorf("read %q, want its text without the control characters", text)
			}
		}
		got, err = s.Change("x", func(worker *Worker) { worker.Title, worker.Note = "a\u009b31mred", "b\bc" })
		must(t, err)
	}
	if got, err := s.List(); err != nil || strings.ContainsFunc(got[0].Name()+got[0].Note, unicode.IsControl) {
		t.Errorf("after a change it reads %+v, %v", got, err)
	}
	// Nor does a mark that reorders text, which can make a command read as another one. The
	// character that joins two emoji into one is no such mark, and stays.
	for r := range unicode.MaxRune + 1 {
		if joined := "a" + string(r) + "b"; unicode.Is(unicode.Bidi_Control, r) && claude.OneLine(joined) != "ab" {
			t.Errorf("%U gets through: %q", r, claude.OneLine(joined))
		}
	}
	const pair = "\U0001f469\u200d\U0001f4bb"
	must(t, s.Put(Worker{ID: "x", Title: "left \u202eright " + pair, Note: "approve \u2066Bash\u2069", Model: "Opus\u200f 5.6", State: Working}))
	if got, err := s.List(); err != nil || got[0].Title != "left right "+pair || got[0].Note != "approve Bash" || got[0].Model != "Opus 5.6" {
		t.Errorf("with marks that reorder text it reads %q, %v", ids(t, s), err)
	}
	if err := CheckID("fm/\u202eapi"); err == nil {
		t.Error("a mark that reorders text was taken in an ID")
	}
	for name, text := range map[string]string{
		"junk.json":                "{",
		"empty.json":               "",
		"elsewhere.json":           `{"id":"x","state":"working"}`,
		"other.json":               `{"id":"\u001b[2Jy","state":"working"}`,
		"note.txt":                 `{"id":"z","state":"working"}`,
		filepath.Base(s.path("q")): `{"id":"not q","state":"working"}`,
	} {
		must(t, os.WriteFile(filepath.Join(s.dir, name), []byte(text), 0o600))
	}
	if got := ids(t, s); got != "x" {
		t.Errorf("listed %q, want x alone", got)
	}
}

// A record without a model reads as one that names none, and is written
// back without one.
func TestModelIsOptional(t *testing.T) {
	s := newStore(t)
	must(t, s.Put(Worker{ID: "new", Model: "Opus 5.6", State: Working}))
	old := `{"id":"old","title":"api tests","state":"working","parent":{"session":"s1"},"since":"2026-01-02T03:04:05Z"}`
	must(t, os.WriteFile(s.path("old"), []byte(old), 0o600))
	for id, want := range map[string]string{"old": "", "new": "Opus 5.6"} {
		if got, err := s.Change(id, func(worker *Worker) { worker.Note = "seen" }); err != nil || got.Model != want || got.Note != "seen" {
			t.Errorf("the worker %s is %+v, %v, want the model %q", id, got, err, want)
		}
		data, err := os.ReadFile(s.path(id))
		must(t, err)
		if has := strings.Contains(string(data), `"model"`); has != (want != "") {
			t.Errorf("the record of %s reads %s", id, data)
		}
	}
}

// A record without the time of the last change of state reads as one that does not know it,
// and is written back without one.
func TestChangedIsOptional(t *testing.T) {
	s := newStore(t)
	at := time.Now()
	must(t, s.Put(Worker{ID: "new", State: Idle, Changed: at}))
	old := `{"id":"old","state":"idle","parent":{"session":"s1"},"since":"2026-01-02T03:04:05Z"}`
	must(t, os.WriteFile(s.path("old"), []byte(old), 0o600))
	for id, want := range map[string]time.Time{"old": {}, "new": at} {
		if got, err := s.Change(id, func(worker *Worker) { worker.Note = "seen" }); err != nil || !got.Changed.Equal(want) {
			t.Errorf("the worker %s is %+v, %v, want the change at %v", id, got, err, want)
		}
		data, err := os.ReadFile(s.path(id))
		must(t, err)
		if has := strings.Contains(string(data), `"changed"`); has == want.IsZero() {
			t.Errorf("the record of %s reads %s", id, data)
		}
	}
}

// A change keeps the fields of a record that this version does not know, and so does an undo.
// A field that it knows and that the change empties is gone, and a new report starts afresh.
func TestUnknownFieldsAreKept(t *testing.T) {
	s := newStore(t)
	must(t, os.Mkdir(s.dir, 0o700))
	const later = `{"id":"x","state":"idle","note":"n","parent":{"session":"s1","block":"b1","pid":99999999},"since":"2026-01-02T03:04:05Z","color":"red","pages":{"at":[1,2.50]}}`
	has := func(want bool, not string) {
		t.Helper()
		data, err := os.ReadFile(s.path("x"))
		must(t, err)
		text := string(data)
		if got := strings.Contains(text, `"color":"red"`) && strings.Contains(text, `"pages":{"at":[1,2.50]}`); got != want || strings.Contains(text, not) {
			t.Errorf("the record is %s, want the unknown fields: %v, and no %s", text, want, not)
		}
	}
	must(t, os.WriteFile(s.path("x"), []byte(later), 0o600))
	_, err := s.Change("x", func(w *Worker) { w.State, w.Note = Working, "" })
	must(t, err)
	has(true, `"note"`)
	must(t, s.follow(Parent{Session: "s2", Pane: "b1", PID: nobody}))
	has(true, `"s1"`)

	report := Worker{ID: "x", State: Blocked}
	before, err := s.Report(report, false)
	must(t, err)
	has(false, `"s2"`)
	must(t, s.Undo(report, before))
	has(true, Blocked)
}

// Open takes over the records in the folder "tasks", and leaves them where they are when the
// store has records of its own.
func TestOpenTakesOverTheFolderTasks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	first, err := Open()
	must(t, err)
	if got := ids(t, first); got != "" {
		t.Errorf("a store that nothing was put in has %q", got)
	}
	tasks := Store{filepath.Join(filepath.Dir(first.dir), "tasks")}
	must(t, tasks.Put(Worker{ID: "before", Title: "api tests", State: Working}))
	s, err := Open()
	must(t, err)
	if _, err := s.Change("before", func(worker *Worker) { worker.State = Idle }); err != nil {
		t.Errorf("a worker of that folder cannot be changed: %v", err)
	}
	if got, err := s.List(); err != nil || len(got) != 1 || got[0].Title != "api tests" || got[0].State != Idle {
		t.Errorf("the store has %+v, %v; want the worker of that folder", got, err)
	}
	if _, err := os.Stat(tasks.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("that folder is still there: %v", err)
	}

	must(t, tasks.Put(Worker{ID: "late", State: Working}))
	s, err = Open()
	must(t, err)
	if got, late := ids(t, s), ids(t, tasks); got != "before" || late != "late" {
		t.Errorf("beside records of its own, the store has %q and that folder %q", got, late)
	}
}

func TestSweep(t *testing.T) {
	s := newStore(t)
	must(t, os.Mkdir(s.dir, 0o700))
	must(t, s.sweep())
	must(t, s.Put(Worker{ID: "runs", State: Working}))
	must(t, s.Put(Worker{ID: "over", State: Working, Until: time.Now().Add(-time.Minute)}))
	must(t, s.Put(Worker{ID: "dead", State: Working, PID: nobody}))
	long := time.Now().Add(-2 * stale)
	for _, name := range []string{".put-old", "junk-old.json", ".put-new", "junk-new.json"} {
		file := filepath.Join(s.dir, name)
		must(t, os.WriteFile(file, []byte("{"), 0o600))
		if strings.Contains(name, "old") {
			must(t, os.Chtimes(file, long, long))
		}
	}
	must(t, s.sweep())
	entries, err := os.ReadDir(s.dir)
	must(t, err)
	var left []string
	for _, e := range entries {
		left = append(left, e.Name())
	}
	want := []string{".put-new", filepath.Base(s.path("runs")), "junk-new.json"}
	if strings.Join(left, " ") != strings.Join(want, " ") {
		t.Errorf("left %q, want %q", left, want)
	}
}

// A worker stays with its Claude Code when that gets another session ID, and nobody's change
// in between is undone.
func TestRehomeAndFollow(t *testing.T) {
	s := newStore(t)
	first := Parent{Session: "s1", Pane: "b1", PID: nobody}
	must(t, s.Put(Worker{ID: "mine", State: Working, Parent: first}))
	must(t, s.Put(Worker{ID: "other pane", State: Working, Parent: Parent{Session: "s1", Pane: "b2", PID: nobody}}))
	must(t, s.Put(Worker{ID: "other process", State: Working, Parent: Parent{Session: "s1", Pane: "b1", PID: another}}))
	must(t, s.Put(Worker{ID: "no pane", State: Working, Parent: Parent{Session: "s1"}}))
	parents := func() string {
		t.Helper()
		workers, err := s.List()
		must(t, err)
		var all []string
		for _, worker := range workers {
			all = append(all, worker.ID+"="+worker.Parent.Session)
		}
		return strings.Join(all, ", ")
	}

	// The conversation was cleared: the same Claude Code now runs the session s2.
	must(t, s.follow(Parent{Session: "s2", Pane: "b1", PID: nobody}))
	if got := parents(); got != "mine=s2, no pane=s1, other pane=s1, other process=s1" {
		t.Errorf("after the clear: %s", got)
	}
	must(t, s.follow(Parent{Pane: "b1", PID: nobody}))
	must(t, s.follow(Parent{Session: "s3"}))
	if got := parents(); got != "mine=s2, no pane=s1, other pane=s1, other process=s1" {
		t.Errorf("after following a parent without a session, and one without a pane: %s", got)
	}

	// A parent that someone else changed meanwhile stays as they left it.
	second := first.Moved("s2", "block:b1", nobody)
	must(t, s.Rehome("mine", first, Parent{Session: "stale"}))
	must(t, s.Rehome("gone", first, second))
	if got := parents(); !strings.Contains(got, "mine=s2") {
		t.Errorf("a parent was replaced by one that was read before it changed: %s", got)
	}
	// The session was resumed in another pane, by another process.
	must(t, s.Rehome("mine", second, second.Moved("s2", "block:b9", another)))
	workers, err := s.List()
	must(t, err)
	if got := workers[0].Parent; got != (Parent{Session: "s2", Pane: "b9", PID: another}) {
		t.Errorf("after the resume the parent is %+v", got)
	}
	// A pane that does not name its process keeps what is known of the last one.
	if got := second.Moved("s4", "block:b3", 0); got != (Parent{Session: "s4", Pane: "b1", PID: nobody}) {
		t.Errorf("moved to a pane without a process: %+v", got)
	}
}

// Undo gives the place of a worker back to the one before it, and to none when there was none.
// A worker that was reported under the ID since then stays.
func TestUndo(t *testing.T) {
	s := newStore(t)
	mine, err := Worker{ID: "x", State: Working}.Bound(os.Getpid())
	must(t, err)
	before, err := s.Report(mine, true)
	if must(t, err); before != (Worker{}) {
		t.Errorf("a first report took the place of %+v", before)
	}
	must(t, s.Undo(mine, before))
	must(t, s.Undo(mine, before))
	if got := ids(t, s); got != "" {
		t.Errorf("after the undo of a first report: %q", got)
	}

	was, err := Worker{ID: "x", State: Idle, Note: "at rest"}.Bound(sleeper(t).Process.Pid)
	must(t, err)
	must(t, s.Put(was))
	before, err = s.Report(mine, true)
	if must(t, err); before != was {
		t.Errorf("the report took the place of %+v, want %+v", before, was)
	}
	must(t, s.Undo(mine, before))
	if got, err := s.List(); err != nil || len(got) != 1 || got[0] != was {
		t.Errorf("after the undo: %+v, %v, want %+v", got, err, was)
	}

	before, err = s.Report(mine, true)
	must(t, err)
	must(t, s.Put(Worker{ID: "x", State: Blocked, Note: "later"}))
	must(t, s.Undo(mine, before))
	if got, err := s.List(); err != nil || len(got) != 1 || got[0].Note != "later" {
		t.Errorf("the undo took away a later report: %+v, %v", got, err)
	}
}
