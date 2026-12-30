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

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/rex"
)

// talks is a session of Claude Code that is sent /proj, with the transcript of the recorded session.
type talks struct {
	t      *testing.T
	w      *world
	on     rex.OpenSession
	typed  string // what is in its prompt
	blind  bool   // whether the prompt cannot be read
	sent   []string
	answer func(*talks) // what it does once it is sent something
	looks  int
	later  map[int]func(*talks) // what it does at a look after that
}

func (s *talks) saver() saver {
	return saver{
		root: os.Getenv("REXPROJ"),
		find: func() (map[string]rex.OpenSession, error) {
			if len(s.sent) > 0 {
				s.looks++
				if does := s.later[s.looks]; does != nil {
					does(s)
				}
			}
			if s.on.Pane == "" {
				return nil, nil
			}
			return map[string]rex.OpenSession{old: s.on}, nil
		},
		prompt: func(rex.OpenSession) (claude.Prompt, error) {
			if s.blind {
				return claude.Prompt{}, errors.New("its prompt cannot be read")
			}
			return claude.Prompt{Typed: s.typed}, nil
		},
		send: func(_ rex.OpenSession, message string) error {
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

func newTalks(t *testing.T) *talks {
	w := newWorld(t)
	return &talks{t: t, w: w, on: rex.OpenSession{Pane: "p1", Claude: old, State: "idle"}, later: map[int]func(*talks){}}
}

// takesUp is a session that begins to work on /proj, and does more at the third look.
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
		"no checkpoint":           {answer: takesUp((*talks).ends), want: "its turn ended without a checkpoint of P-001 x"},
		"of another project":      {answer: takesUp(func(s *talks) { s.records("/other/README.md"); s.ends() }), want: "its turn ended without a checkpoint of P-001 x"},
		"recorded, and not saved": {answer: takesUp(func(s *talks) { s.old(); s.records(filepath.Join(s.w.p.Dir, "README.md")); s.ends() }), want: "the checkpoint is still the old one"},
		"asks":                    {answer: takesUp(func(s *talks) { s.on.State = "blocked" }), want: "it asks you something"},
		"fails":                   {answer: takesUp(func(s *talks) { s.on.State = "error" }), want: "its turn failed"},
		"is interrupted": {answer: takesUp(func(s *talks) {
			s.says(`"type":"user","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}`)
			s.on.State = "idle"
		}), want: "its turn was interrupted"},
		"ends without a word":  {answer: takesUp(func(s *talks) { s.on.State = "idle" }), want: "its turn ended before the checkpoint was saved"},
		"never takes it up":    {answer: func(*talks) {}, want: "it did not take up /proj"},
		"is sent another":      {answer: takesUp(func(s *talks) { s.hears("and this"); saves(s) }), want: "it was sent something else meanwhile"},
		"is typed in":          {answer: takesUp(func(s *talks) { s.typed = "and"; saves(s) }), want: "its prompt has text in it now"},
		"goes on":              {answer: takesUp(func(s *talks) { saves(s); s.ends() }), want: "it went on after the checkpoint"},
		"closes":               {answer: takesUp(func(s *talks) { s.on = rex.OpenSession{} }), want: "the session is not in it any more"},
		"becomes another":      {answer: takesUp(func(s *talks) { s.on.Claude = "new" }), want: "the session is not in it any more"},
		"at work":              {before: func(s *talks) { s.on.State = "working" }, want: "it is at work or waits for you", unsent: true},
		"waits":                {before: func(s *talks) { s.on.State = "blocked" }, want: "it is at work or waits for you", unsent: true},
		"runs a worker":        {before: func(s *talks) { s.on.Workers = []rex.Worker{{State: "working"}} }, want: "it is at work or waits for you", unsent: true},
		"no report":            {before: func(s *talks) { s.on.State = "" }, want: "it is at work or waits for you", unsent: true},
		"half-written":         {before: func(s *talks) { s.typed = "and" }, want: "its prompt has text in it", unsent: true},
		"no prompt":            {before: func(s *talks) { s.blind = true }, want: "its prompt cannot be read", unsent: true},
		"no number":            {before: func(s *talks) { s.w.p.Name = "x" }, want: "its project has no number", unsent: true},
		"is saving one by now": {before: func(s *talks) { s.locked() }, want: "another board has it save a checkpoint already", unsent: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTalks(t)
			if tt.before != nil {
				tt.before(s)
			}
			s.answer = tt.answer
			err := s.saver().save(t.Context(), rex.OpenSession{Pane: "p1", Claude: old}, s.w.p)
			if got := fmt.Sprint(err); tt.want == "" && err != nil || !strings.Contains(got, tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if want := []string{"/proj P-001"}; tt.unsent != (len(s.sent) == 0) || !tt.unsent && s.sent[0] != want[0] {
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
	s.hears("/proj 1")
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
}

// The command that resumes a session is one for sh, zsh and fish, and there is none without a
// transcript.
func TestCloseTabSaysHowToResume(t *testing.T) {
	w := newWorld(t)
	resume, err := closeTab(rex.OpenSession{Pane: "gone", Claude: old, RexSession: "s1", Tab: "w"})
	if want := "cd '" + w.cwd + "' && claude --resume " + old; resume != want || !errors.Is(err, rex.ErrClosed) {
		t.Errorf("got %q, %v; want %q for a tab that is closed", resume, err, want)
	}
	if resume, _ := closeTab(rex.OpenSession{Pane: "gone", Claude: "none", RexSession: "s1"}); resume != "" {
		t.Errorf("without a transcript: %q", resume)
	}
}
