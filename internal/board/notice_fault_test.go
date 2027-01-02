package board

import (
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// noticeBoard is a board with P-001 and P-002, whose sessions are s1 and s2. A test says what is
// open and what Claude did last, and has the board look.
type noticeBoard struct {
	m     model
	open  map[string]sessions.OpenSession
	did   map[string]claude.Activity
	slow  func() // what happens while Rex answers, or nil
	given int    // how often the command of a notice ran
	fails error  // what that command returns
}

func newNoticeBoard(t *testing.T, opts Options) *noticeBoard {
	b := &noticeBoard{did: map[string]claude.Activity{}}
	opts.Sessions = func() (map[string]sessions.OpenSession, error) {
		found := maps.Clone(b.open)
		if b.slow != nil {
			b.slow()
		}
		return found, nil
	}
	opts.Activity = func(session string) claude.Activity { return b.did[session] }
	opts.Notify = func(Notice) error { b.given++; return b.fails }
	b.m, _ = newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, opts)
	for i := range b.m.all {
		b.m.all[i].Session = "s" + b.m.all[i].Name[4:5]
	}
	return b
}

// asks has the board look at what is open, and returns the command of the notice that it then
// gives, or nil.
func (b *noticeBoard) asks(open map[string]sessions.OpenSession) tea.Cmd {
	b.open = open
	b.m, _ = b.m.handle(b.m.loadSessions()())
	return b.m.notify()
}

// look is asks for a command that answers at once.
func (b *noticeBoard) look(open map[string]sessions.OpenSession) {
	if give := b.asks(open); give != nil {
		b.m, _ = b.m.handle(give())
	}
}

func only(state string, since time.Time) map[string]sessions.OpenSession {
	return map[string]sessions.OpenSession{"s1": {State: state, Since: since}}
}

// A look that misses a session, or what it said, does not make what it needs new. What it needs
// after that is.
func TestALookThatMissesASessionGivesNoSecondNotice(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	question := claude.Activity{Text: "Paint it green?", Asks: true}
	for what, tt := range map[string]struct {
		state string
		did   claude.Activity
		less  map[string]sessions.OpenSession
	}{
		"no state could be read":    {"blocked", claude.Activity{}, map[string]sessions.OpenSession{"s1": {}}},
		"none is listed":            {"blocked", claude.Activity{}, map[string]sessions.OpenSession{}},
		"no question could be read": {"done", question, only("done", at)},
		"no commit could be read":   {"done", claude.Activity{Commit: claude.Commit{Title: "fix: One"}}, only("done", at)},
	} {
		b := newNoticeBoard(t, Options{})
		b.look(only("working", at.Add(-time.Minute)))
		b.did["s1"] = tt.did
		if b.look(only(tt.state, at)); b.given != 1 {
			t.Fatalf("%s: %d notices before that, want 1", what, b.given)
		}
		miss := func() {
			b.did["s1"] = claude.Activity{}
			b.look(tt.less)
			b.did["s1"] = tt.did
		}
		miss()
		if b.look(only(tt.state, at)); b.given != 1 {
			t.Errorf("after a look where %s, there are %d notices, want 1", what, b.given)
		}
		miss()
		if b.look(only(tt.state, at.Add(time.Minute))); b.given != 2 {
			t.Errorf("where %s and it needs the user anew, there are %d notices, want 2", what, b.given)
		}
	}
}

// A notice whose command failed is still given again after a look that missed its session.
func TestAFailedNoticeOutlastsALookThatMissesIt(t *testing.T) {
	was := retryAfter
	retryAfter = 0
	t.Cleanup(func() { retryAfter = was })
	at := time.Now().Add(-time.Hour)
	b := newNoticeBoard(t, Options{})
	b.look(only("working", at.Add(-time.Minute)))
	b.fails = errors.New("network is down")
	b.look(only("blocked", at))
	b.look(nil)
	b.fails = nil
	b.look(only("blocked", at))
	if b.look(only("blocked", at)); b.given != 2 {
		t.Errorf("the command ran %d times, want 2: the one that failed and one that did not", b.given)
	}
}

// The footer says for which session the command of a notice failed and when it runs again, and after
// the last try that it does not.
func TestTheFooterSaysWhichAlertFailed(t *testing.T) {
	const why = "no alert for P-001 a: exit status 3: the sink is down"
	at := time.Now().Add(-time.Hour)
	b := newNoticeBoard(t, Options{})
	b.look(only("working", at.Add(-time.Minute)))
	b.fails = errors.New("notify: exit status 3: the sink is down")
	for try, want := range []string{"next try in 10s", "next try in 20s", "next try in 40s", "next try in 1m", "next try in 2m", "next try in 5m", "next try in 10m", "not tried again"} {
		for _, again := range b.m.retries {
			again.due = time.Time{}
		}
		if b.look(only("blocked", at)); b.m.message != why+" ("+want+")" || !b.m.failed {
			t.Errorf("after try %d the footer says %q, want %q", try+1, b.m.message, why+" ("+want+")")
		}
	}
	for _, again := range b.m.retries {
		again.due = time.Time{}
	}
	if b.look(only("blocked", at)); b.given != notifyTries {
		t.Errorf("the command ran %d times, want %d", b.given, notifyTries)
	}
}

// The command of a notice can answer after the session needs the user for something else. That
// answer does not stand for the next notice, which is given again when it fails.
func TestALateAnswerIsOfItsOwnNotice(t *testing.T) {
	was := retryAfter
	retryAfter = 0
	t.Cleanup(func() { retryAfter = was })
	at := time.Now().Add(-time.Hour)
	b := newNoticeBoard(t, Options{})
	b.look(only("working", at))
	first := b.asks(only("blocked", at.Add(time.Minute)))
	b.look(only("working", at.Add(2*time.Minute)))
	next := only("blocked", at.Add(3*time.Minute))
	second := b.asks(next)
	if first == nil || second == nil {
		t.Fatal("the session gave no two notices")
	}
	b.m, _ = b.m.handle(first())
	b.fails = errors.New("network is down")
	b.m, _ = b.m.handle(second())
	b.fails = nil
	if b.look(next); b.given != 3 {
		t.Errorf("the command ran %d times, want 3: the second notice failed and is due again", b.given)
	}
}

// A look that Rex answers from before a wait, and that comes in after the user cleared that wait
// on another board, leaves the clearing.
func TestALateLookKeepsAClearing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	at := time.Now().Add(-time.Hour)
	for what, before := range map[string]sessions.OpenSession{
		"it was at work":    {State: "working", Since: at},
		"it asked another":  {State: "blocked", Message: "one?", Since: at},
		"its turn was over": {State: "done", Since: at},
	} {
		file := filepath.Join(t.TempDir(), "seen.json")
		slow, other := newNoticeBoard(t, Options{SeenFile: file}), newNoticeBoard(t, Options{SeenFile: file})
		now := map[string]sessions.OpenSession{"s1": {State: "blocked", Message: "two?", Since: at.Add(time.Minute)}}
		slow.slow = func() {
			other.look(now)
			other.m = press(onProjects(other.m), clearKey)
		}
		slow.look(map[string]sessions.OpenSession{"s1": before})
		slow.slow = nil
		if other.look(now); !other.m.looked["s1"].cleared {
			t.Errorf("a look from when %s took the clearing back", what)
		}
		slow.look(only("working", at.Add(2*time.Minute)))
		if other.look(now); other.m.looked["s1"].cleared {
			t.Errorf("%s: the clearing outlasts a look that found the session at work after it", what)
		}
	}
}

// A board that closes once it has opened something waits for all that the user opened: its end
// would cut the rest off.
func TestTheBoardClosesOnceAllIsOpened(t *testing.T) {
	for what, order := range map[string][2]int{"in turn": {0, 1}, "the second first": {1, 0}} {
		b := newNoticeBoard(t, Options{Once: true, Open: func(project.Project, bool) (string, error) { return "opened", nil }})
		b.m = onProjects(b.m)
		var opens [2]tea.Cmd
		for i := range opens {
			b.m, opens[i] = b.m.press(openKey)
			b.m = press(b.m, "j")
		}
		var quits [2]bool
		for i, n := range order {
			var cmd tea.Cmd
			if b.m, cmd = b.m.handle(opens[n]()); cmd != nil {
				_, quits[i] = cmd().(tea.QuitMsg)
			}
		}
		if quits != [2]bool{false, true} {
			t.Errorf("two are opened, %s: the board closes after each: %v, want after the last", what, quits)
		}
	}
}

// Two tabs have one session, and the first of them closes while the other waits for an approval.
// The other one then goes by the ID of the session, and still waits for the same thing.
func TestClosingATwinGivesNoSecondNotice(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	first := sessions.OpenSession{Pane: "b1", Claude: "s1", State: "idle", Since: at}
	other := sessions.OpenSession{Pane: "b2", Claude: "s1", State: "working", Since: at}
	b := newNoticeBoard(t, Options{})
	b.look(map[string]sessions.OpenSession{"s1": first, "b2": other})
	other.State, other.Message, other.Since = "blocked", "approve Bash: ls", at.Add(time.Minute)
	b.look(map[string]sessions.OpenSession{"s1": first, "b2": other})
	if b.look(map[string]sessions.OpenSession{"s1": other}); b.given != 1 {
		t.Errorf("there are %d notices for one approval, want 1", b.given)
	}
}

// A notice that another board has the turn to give stays due, for longer than one that fails, and
// is no error to show. It goes once some board has given it.
func TestANoticeForAnotherBoardStaysDue(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	b := newNoticeBoard(t, Options{})
	b.look(only("working", at.Add(-time.Minute)))
	b.fails = ErrNotGiven
	for range notifyTries + 2 {
		b.look(only("blocked", at))
		for _, one := range b.m.retries {
			one.due = time.Time{}
		}
	}
	if b.given != notifyTries+2 || b.m.failed || b.m.message != "" {
		t.Fatalf("it was asked for %d times, and the board says %q", b.given, b.m.message)
	}
	b.fails = nil
	b.look(only("blocked", at))
	if b.look(only("blocked", at)); b.given != notifyTries+3 || len(b.m.retries) != 0 {
		t.Errorf("once given, it was asked for %d times more", b.given-notifyTries-3)
	}
}

// Two boards that look at their own times have one ID for a need, and another one for the next.
func TestBoardsAgreeOnTheIDOfANotice(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	id := func(open map[string]sessions.OpenSession, did claude.Activity) string {
		b := newNoticeBoard(t, Options{})
		b.did["s1"] = did
		b.look(open)
		for _, one := range b.m.needing() {
			return one.ID
		}
		t.Fatal("nothing needs the user")
		return ""
	}
	first := id(only("blocked", at), claude.Activity{})
	if other := id(only("blocked", at.In(time.UTC)), claude.Activity{Title: "read later"}); other != first {
		t.Errorf("one need is %q and %q", first, other)
	}
	if next := id(only("blocked", at.Add(time.Minute)), claude.Activity{}); next == first {
		t.Errorf("two needs are both %q", next)
	}
	// Rex does not always say since when. What the session waits for tells two needs apart then.
	asks := func(text string) string {
		return id(only("done", time.Time{}), claude.Activity{Text: text, Asks: true})
	}
	one, again, two := asks("one?"), asks("one?"), asks("two?")
	if one != again || one == two {
		t.Error("without a time, the IDs do not go by the question")
	}
}

// Once a notice is given at a later try, the footer no longer says that there was none. What it
// says of another session's stays.
func TestANoticeThatIsGivenAfterAllTakesItsErrorDown(t *testing.T) {
	const other = "no alert for P-002 b: exit status 3"
	at := time.Now().Add(-time.Hour)
	for _, covered := range []bool{false, true} {
		b := newNoticeBoard(t, Options{})
		b.m.report("opened P-002 b", nil)
		b.look(only("working", at.Add(-time.Minute)))
		b.fails = errors.New("notify: exit status 3")
		if b.look(only("blocked", at)); !strings.HasPrefix(b.m.message, "no alert for P-001 a") {
			t.Fatalf("the footer says %q", b.m.message)
		}
		want := "opened P-002 b"
		if covered {
			b.m.cover(errors.New(other))
			want = other
		}
		b.fails = nil
		for _, again := range b.m.retries {
			again.due = time.Time{}
		}
		if b.look(only("blocked", at)); b.given != 2 || b.m.message != want {
			t.Errorf("after try %d the footer says %q, want %q", b.given, b.m.message, want)
		}
	}
}
