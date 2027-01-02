package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/worker"
)

// talks is a session of Claude Code that is sent /rex-proj-checkpoint, with the transcript of the recorded session.
type talks struct {
	t      *testing.T
	w      *world
	on     sessions.OpenSession
	typed  string // what is in its prompt
	blind  bool   // whether the prompt cannot be read
	unread error  // what a look says beside the sessions
	sent   []string
	answer func(*talks) // what it does once it is sent something
	looks  int
	done   bool                 // whether its last worker is over
	later  map[int]func(*talks) // what it does at a look after that
}

func (s *talks) saver() saver {
	return saver{
		root: os.Getenv("REXPROJ"),
		find: func() (map[string]sessions.OpenSession, error) {
			if len(s.sent) > 0 {
				s.looks++
				if does := s.later[s.looks]; does != nil {
					does(s)
				}
			}
			if s.on.Pane == "" {
				return nil, nil
			}
			return map[string]sessions.OpenSession{old: s.on}, s.unread
		},
		prompt: func(sessions.OpenSession) (claude.Prompt, error) {
			if s.blind {
				return claude.Prompt{}, errors.New("its prompt cannot be read")
			}
			return claude.Prompt{Typed: s.typed}, nil
		},
		send: func(_ sessions.OpenSession, message string) error {
			s.sent = append(s.sent, message)
			if s.answer != nil {
				s.answer(s)
			}
			return nil
		},
		every: time.Millisecond, begins: 40 * time.Millisecond, ends: 20 * time.Millisecond,
	}
}

// says adds a line to the transcript, of now.
func (s *talks) says(format string, args ...any) {
	s.t.Helper()
	f, err := os.OpenFile(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-w", old+".jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		s.t.Fatal(err)
	}
	defer f.Close()
	time.Sleep(2 * time.Millisecond) // for a time of its own
	fmt.Fprintf(f, `{"timestamp":%q,%s}`+"\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), fmt.Sprintf(format, args...))
}

func (s *talks) hears(text string) {
	s.says(`"type":"user","origin":{"kind":"human"},"message":{"content":%q}`, text)
}

func (s *talks) ends() {
	s.says(`"type":"assistant","message":{"id":"m%d","stop_reason":"end_turn","content":[{"type":"text","text":"Saved."}]}`, time.Now().UnixNano())
	s.on.State = "done"
}

// writes saves a checkpoint, as "proj record" and the skill do.
func (s *talks) writes() {
	readme := filepath.Join(s.w.p.Dir, "README.md")
	text, err := os.ReadFile(readme)
	if err != nil {
		s.t.Fatal(err)
	}
	s.w.write(readme, strings.Replace(string(text), "---\n# X", "checkpoint: .\n---\n# X", 1)+"more\n")
	s.records(readme)
}

func (s *talks) records(readme string) {
	s.says(`"type":"user","message":{"content":[{"type":"tool_result","content":"recorded session %s (/w) in %s\n"}]}`, old, readme)
}

// recordsAnew is "proj record" by itself, which writes the frontmatter of the README.md.
func (s *talks) recordsAnew() {
	readme, err := project.Record(os.Getenv("REXPROJ"), s.w.p.Dir, old, "/w", func(string) bool { return false })
	if err != nil {
		s.t.Fatal(err)
	}
	s.records(readme)
}

func newTalks(t *testing.T) *talks {
	w := newWorld(t)
	return &talks{t: t, w: w, on: sessions.OpenSession{Pane: "p1", Claude: old, State: "idle"}, later: map[int]func(*talks){}}
}

// takesUp is a session that begins to work on /rex-proj-checkpoint, and does more at the third look.
func takesUp(then func(*talks)) func(*talks) {
	return func(s *talks) {
		s.hears(s.sent[0])
		s.on.State = "working"
		s.later[3] = then
	}
}

// Only a checkpoint that was saved since counts, with the turn over and nothing after it.
func TestSave(t *testing.T) {
	saves := func(s *talks) { s.writes(); s.ends() }
	for name, tt := range map[string]struct {
		before func(*talks)
		answer func(*talks)
		want   string // the error
		unsent bool
		done   bool // whether it has to wait for talks.done
	}{
		"saved": {answer: takesUp(saves)},
		"slow": {answer: takesUp(func(s *talks) {
			s.later[60] = saves // later than the time to take it up
		})},
		"the turn goes on after it": {answer: takesUp(func(s *talks) {
			s.writes()
			s.later[9] = (*talks).ends
		})},
		"idle for a moment first": {answer: func(s *talks) {
			s.hears(s.sent[0])
			s.later[3] = func(s *talks) { s.on.State = "working"; s.later[40] = saves }
		}},
		"a worker waits when the turn is over": {answer: takesUp(func(s *talks) {
			s.on.Workers = []sessions.Worker{{State: "blocked"}}
			saves(s)
			s.later[40] = func(s *talks) { s.on.Workers[0].State = "working" }
			s.later[60] = func(s *talks) { s.on.Workers[0].State = "idle"; s.done = true }
		}), done: true},
		"with an idle worker":                 {before: func(s *talks) { s.on.Workers = []sessions.Worker{{State: "idle"}} }, answer: takesUp(saves)},
		"a record of a worker cannot be read": {before: func(s *talks) { s.unread = errors.New("permission denied") }, answer: takesUp(saves)},
		"no checkpoint":                       {answer: takesUp((*talks).ends), want: "its turn ended without a checkpoint of P-001 x"},
		"of another project":                  {answer: takesUp(func(s *talks) { s.records("/other/README.md"); s.ends() }), want: "its turn ended without a checkpoint of P-001 x"},
		"recorded, and not saved":             {answer: takesUp(func(s *talks) { s.old(); s.records(filepath.Join(s.w.p.Dir, "README.md")); s.ends() }), want: "the checkpoint is still the old one"},
		"recorded, and not written":           {answer: takesUp(func(s *talks) { s.recordsAnew(); s.ends() }), want: "the checkpoint is still the old one"},
		"written beside the README": {answer: takesUp(func(s *talks) {
			s.w.write(filepath.Join(s.w.p.Dir, "03-next-steps.md"), "- more\n")
			s.recordsAnew()
			s.ends()
		})},
		"recorded, and not written, after a byte order mark": {before: (*talks).marked, answer: takesUp(func(s *talks) { s.recordsAnew(); s.ends() }), want: "the checkpoint is still the old one"},
		"recorded, and not readable before":                  {before: (*talks).closed, answer: takesUp(func(s *talks) { s.opened(); s.recordsAnew(); s.ends() }), want: "permission denied", unsent: true},
		"asks":                                               {answer: takesUp(func(s *talks) { s.on.State = "blocked" }), want: "it asks you something"},
		"fails":                                              {answer: takesUp(func(s *talks) { s.on.State = "error" }), want: "its turn failed"},
		"is interrupted": {answer: takesUp(func(s *talks) {
			s.says(`"type":"user","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}`)
			s.on.State = "idle"
		}), want: "its turn was interrupted"},
		"ends without a word":     {answer: takesUp(func(s *talks) { s.on.State = "idle" }), want: "its turn ended before the checkpoint was saved"},
		"never takes it up":       {answer: func(*talks) {}, want: "it did not take up /rex-proj-checkpoint"},
		"is sent another":         {answer: takesUp(func(s *talks) { s.hears("and this"); saves(s) }), want: "it was sent something else meanwhile"},
		"is typed in":             {answer: takesUp(func(s *talks) { s.typed = "and"; saves(s) }), want: "its prompt has text in it now"},
		"goes on":                 {answer: takesUp(func(s *talks) { saves(s); s.ends() }), want: "it went on after the checkpoint"},
		"closes":                  {answer: takesUp(func(s *talks) { s.on = sessions.OpenSession{} }), want: "the session is not in it any more"},
		"becomes another":         {answer: takesUp(func(s *talks) { s.on.Claude = "new" }), want: "the session is not in it any more"},
		"at work":                 {before: func(s *talks) { s.on.State = "working" }, want: "it is at work or waits for you", unsent: true},
		"waits":                   {before: func(s *talks) { s.on.State = "blocked" }, want: "it is at work or waits for you", unsent: true},
		"runs a worker":           {before: func(s *talks) { s.on.Workers = []sessions.Worker{{State: "working"}} }, want: "it is at work or waits for you", unsent: true},
		"has a worker that waits": {before: func(s *talks) { s.on.Workers = []sessions.Worker{{State: "blocked"}} }, answer: takesUp(saves), want: "it is at work or waits for you", unsent: true},
		"no report":               {before: func(s *talks) { s.on.State = "" }, want: "it is at work or waits for you", unsent: true},
		"half-written":            {before: func(s *talks) { s.typed = "and" }, want: "its prompt has text in it", unsent: true},
		"no prompt":               {before: func(s *talks) { s.blind = true }, want: "its prompt cannot be read", unsent: true},
		"no number":               {before: func(s *talks) { s.w.p.Name = "x" }, want: "its project has no number", unsent: true},
		"is saving one by now":    {before: func(s *talks) { s.locked() }, want: "another board has it save a checkpoint already", unsent: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTalks(t)
			if tt.before != nil {
				tt.before(s)
			}
			s.answer = tt.answer
			err := s.saver().save(t.Context(), sessions.OpenSession{Pane: "p1", Claude: old}, s.w.p)
			if got := fmt.Sprint(err); tt.want == "" && err != nil || !strings.Contains(got, tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if tt.done && !s.done {
				t.Error("the save did not wait for the worker")
			}
			if want := []string{"/rex-proj-checkpoint P-001"}; tt.unsent != (len(s.sent) == 0) || !tt.unsent && s.sent[0] != want[0] {
				t.Errorf("it was sent %q", s.sent)
			}
		})
	}
	s := newTalks(t)
	s.answer = takesUp(func(*talks) {})
	ctx, end := context.WithTimeout(t.Context(), 60*time.Millisecond)
	defer end()
	if err := s.saver().save(ctx, s.on, s.w.p); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("called off: %v", err)
	}
}

// The board has a save see the workers of "proj worker" too, which Rex knows nothing of.
func TestTheBoardSavesNothingWhileAReportedWorkerRuns(t *testing.T) {
	runs := runBoard
	t.Cleanup(func() { runBoard = runs })
	for _, state := range []string{worker.Working, worker.Blocked} {
		w := newWorld(t)
		w.write(filepath.Join(w.fake, "panes", old), "idle")
		store, err := worker.Open()
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Put(worker.Worker{ID: "w", State: state, Parent: worker.Parent{Session: old}}); err != nil {
			t.Fatal(err)
		}
		var saved error
		runBoard = func(opts board.Options) (*board.Choice, error) {
			saved = opts.Save(t.Context(), sessions.OpenSession{Pane: old, Claude: old}, w.p)
			return nil, nil
		}
		cmd := boardCmd()
		cmd.SetArgs([]string{})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(saved); got != "it is at work or waits for you" {
			t.Errorf("with a worker that is %s: %s", state, got)
		}
	}
}

// old gives the checkpoint a time before the test.
func (s *talks) old() {
	then := time.Now().Add(-time.Hour)
	readme := filepath.Join(s.w.p.Dir, "README.md")
	text, _ := os.ReadFile(readme)
	s.w.write(readme, strings.Replace(string(text), "---\n# X", "checkpoint: .\n---\n# X", 1))
	if err := os.Chtimes(readme, then, then); err != nil {
		s.t.Fatal(err)
	}
}

// marked has the README.md begin with a byte order mark, as some editors save it.
func (s *talks) marked() {
	readme := filepath.Join(s.w.p.Dir, "README.md")
	text, _ := os.ReadFile(readme)
	s.w.write(readme, "\ufeff"+string(text))
}

// closed has the README.md be one that cannot be read, and opened one that can.
func (s *talks) closed() { s.may(0) }
func (s *talks) opened() { s.may(0o644) }

func (s *talks) may(mode os.FileMode) {
	if err := os.Chmod(filepath.Join(s.w.p.Dir, "README.md"), mode); err != nil {
		s.t.Fatal(err)
	}
}

func (s *talks) locked() {
	held, err := lock.Try("checkpoint p1")
	if err != nil || held == nil {
		s.t.Fatal(held, err)
	}
	s.t.Cleanup(func() { held.Close() })
}

// A checkpoint is up to date until the user says more, and only while the project has it.
func TestUnsaved(t *testing.T) {
	s := newTalks(t)
	is := func(when string, want bool, why string) {
		t.Helper()
		got, err := s.saver().unsaved(s.on, s.w.load(s.w.p.Dir))
		if got != want || (err != nil) != (why != "") || err != nil && err.Error() != why {
			t.Errorf("%s: %v, %v; want %v, %q", when, got, err, want, why)
		}
	}
	is("without a checkpoint", true, "")
	s.hears("/rex-proj-checkpoint 1")
	s.writes()
	is("before the turn is over", true, "")
	s.ends()
	is("saved", false, "")
	s.typed = "and"
	is("saved, with a half-written prompt", false, "")
	s.hears("more")
	is("said more, with a half-written prompt", true, "its prompt has text in it")
	s.typed = ""
	is("said more", true, "")

	s.hears("/rex-proj-checkpoint 1")
	s.records(filepath.Join(s.w.p.Dir, "README.md"))
	s.ends()
	is("saved again", false, "")
	s.w.write(filepath.Join(s.w.p.Dir, "README.md"), "---\ncheckpoint: gone\n---\n# X\n")
	is("the checkpoint is gone", true, "")
}

// A session that never saved a checkpoint has none that is up to date, also for a board that runs in
// the folder of the project.
func TestUnsavedInTheFolderOfTheProject(t *testing.T) {
	s := newTalks(t)
	s.w.write(filepath.Join(s.w.p.Dir, "README.md"), "---\ncheckpoint: .\n---\n# X\n")
	s.ends()
	t.Chdir(s.w.p.Dir)
	if got, err := s.saver().unsaved(s.on, s.w.load(s.w.p.Dir)); !got || err != nil {
		t.Errorf("unsaved = %v, %v", got, err)
	}
}

// The command that resumes a session is one for sh, zsh and fish, and there is none without a
// transcript.
func TestCloseTabSaysHowToResume(t *testing.T) {
	w := newWorld(t)
	resume, err := closeTab(sessions.OpenSession{Pane: "tab gone", Claude: old, RexSession: "s1", Tab: "w"})
	if want := "cd '" + w.cwd + "' && claude --resume " + old; resume != want || !errors.Is(err, rex.ErrClosed) {
		t.Errorf("got %q, %v; want %q for a tab that is closed", resume, err, want)
	}
	if resume, _ := closeTab(sessions.OpenSession{Pane: "gone", Claude: "none", RexSession: "s1"}); resume != "" {
		t.Errorf("without a transcript: %q", resume)
	}
	folder := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-w")
	if err := os.Chmod(folder, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if resume, _ := closeTab(sessions.OpenSession{Pane: "gone", Claude: old, RexSession: "s1"}); resume != "claude --resume "+old {
		t.Errorf("with a transcript that cannot be read: %q", resume)
	}
}

// A save ends with what Rex said once Rex did not answer ten looks in a row. Fewer are waited
// out, and a look that works starts the count anew.
func TestSaveEndsWhenRexStopsAnswering(t *testing.T) {
	for name, tt := range map[string]struct {
		fails func(look int) bool
		want  string
	}{
		"for good":          {func(look int) bool { return look > 1 }, "no answer from Rex to 10 looks in a row: the socket is gone"},
		"nine looks, twice": {func(look int) bool { return look > 1 && look != 11 && look < 21 }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTalks(t)
			s.answer = func(s *talks) {
				s.hears(s.sent[0])
				s.on.State = "working"
				s.later[21] = func(s *talks) { s.writes(); s.ends() }
			}
			save := s.saver()
			find, looks := save.find, 0
			save.find = func() (map[string]sessions.OpenSession, error) {
				found, err := find()
				if len(s.sent) > 0 {
					if looks++; tt.fails(looks) {
						return nil, errors.New("the socket is gone")
					}
				}
				return found, err
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err := save.save(ctx, s.on, s.w.p)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
				t.Errorf("the save says %v after %d looks, want %q", err, looks, tt.want)
			}
			if tt.want != "" && looks != 11 {
				t.Errorf("the save ended after %d looks, want 11: one that worked and ten that did not", looks)
			}
		})
	}
}

// While Rex does not answer, a save that is called off ends at once and leaves nothing behind it: the
// session can be sent /rex-proj-checkpoint again, and what Rex says later sends it nothing.
func TestSaveIsCalledOffWhileRexHangs(t *testing.T) {
	for name, tt := range map[string]struct {
		hangs func(s *saver, hang func())
		sent  int
	}{
		"at the first look": {func(s *saver, hang func()) {
			find := s.find
			s.find = func() (map[string]sessions.OpenSession, error) { found, err := find(); hang(); return found, err }
		}, 0},
		"at the prompt": {func(s *saver, hang func()) {
			s.prompt = func(sessions.OpenSession) (claude.Prompt, error) { hang(); return claude.Prompt{}, nil }
		}, 0},
		"at a later look": {func(s *saver, hang func()) {
			find, looks := s.find, 0
			s.find = func() (map[string]sessions.OpenSession, error) {
				found, err := find()
				if looks++; looks > 1 {
					hang()
				}
				return found, err
			}
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTalks(t)
			hangs, goOn := make(chan struct{}), make(chan struct{})
			save := s.saver()
			tt.hangs(&save, func() { close(hangs); <-goOn })
			ctx, callOff := context.WithCancel(t.Context())
			ended := make(chan error, 1)
			go func() { ended <- save.save(ctx, s.on, s.w.p) }()
			<-hangs
			callOff()
			select {
			case err := <-ended:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("the save says %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Error("the save waits for Rex")
			}
			if held, err := lock.Try("checkpoint p1"); held == nil || err != nil {
				t.Errorf("no other save can begin: %v", err)
			} else {
				held.Close()
			}
			close(goOn)
			time.Sleep(20 * time.Millisecond)
			if len(s.sent) != tt.sent {
				t.Errorf("it was sent %q", s.sent)
			}
		})
	}
}

// A board that fails still tells what came of what it was opening, making or closing.
func TestABoardThatFailsTellsWhatCameLate(t *testing.T) {
	newWorld(t)
	runs := runBoard
	t.Cleanup(func() { runBoard = runs })
	ended, late := errors.New("the terminal went away"), errors.New("the tab was not made")
	runBoard = func(opts board.Options) (*board.Choice, error) {
		opts.Late("", late)
		return nil, ended
	}
	cmd := boardCmd()
	cmd.SetArgs([]string{})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	if err := cmd.Execute(); !errors.Is(err, ended) || !errors.Is(err, late) {
		t.Errorf("the command says %v", err)
	}
}
