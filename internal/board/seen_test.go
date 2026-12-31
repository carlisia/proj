package board

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// A session whose turn is over has news until the user has gone to its tab, and none after.
func TestFinishedTurnsIdleOnceSeen(t *testing.T) {
	file := filepath.Join(t.TempDir(), "seen.json")
	board := func() model {
		m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{SeenFile: file})
		m.all[0].Session = "s1"
		m.place(m.all)
		return m
	}
	at := time.Now().Add(-time.Hour)
	look := func(m model, state string, active bool, since time.Time) (model, string) {
		m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: state, Active: active, Since: since}}})
		out := ansi.Strip(m.renderCard(m.all[0], 40, false))
		for _, badge := range []string{"+ unread", "o idle", "* working"} {
			if strings.Contains(out, badge) {
				return m, badge
			}
		}
		return m, "no badge"
	}
	m := board()
	steps := []struct {
		what   string
		state  string
		active bool
		since  time.Time
		want   string
	}{
		{"its turn ended in the tab that is up", "done", true, at, "+ unread"},
		{"the user went elsewhere", "done", false, at, "+ unread"},
		{"and came to its tab", "done", true, at, "o idle"},
		{"and left again", "done", false, at, "o idle"},
		{"it works again", "working", false, at.Add(time.Minute), "* working"},
		{"and its turn ended once more", "done", false, at.Add(2 * time.Minute), "+ unread"},
	}
	for _, step := range steps {
		var got string
		if m, got = look(m, step.state, step.active, step.since); got != step.want {
			t.Errorf("%s: %s, want %s", step.what, got, step.want)
		}
	}
	// Another board, such as the one that floats, knows what this one saw.
	if _, got := look(board(), "done", true, at.Add(2*time.Minute)); got != "o idle" {
		t.Errorf("a second board, with the tab up after it was not: %s, want o idle", got)
	}
	if _, got := look(board(), "done", false, at.Add(2*time.Minute)); got != "o idle" {
		t.Errorf("a board that starts later: %s, want o idle", got)
	}
}

// Opening an unread session from the board is a way to see it.
func TestOpeningFromTheBoardSeesIt(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	open := map[string]sessions.OpenSession{"s1": {State: "done", Active: true}}
	m = update(m, sessionsMsg{sessions: open})
	m = update(m, openedMsg{key: key(m.all[0])})
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "done", Active: true}}})
	if out := ansi.Strip(m.renderCard(m.all[0], 40, false)); !strings.Contains(out, "o idle") {
		t.Errorf("the session still has news after it was opened:\n%s", out)
	}
}

// The filter of what is unread has the sessions with news, and not the ones that only rest.
func TestFinishedFilter(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 news": "active", "P-002 rests": "active", "P-003 closed": "active"}, Options{})
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "done"}, "s2": {State: "idle"}}})
	m.setFilter(unread)
	out := ansi.Strip(m.render())
	if !strings.Contains(out, " + unread 1 ") || !strings.Contains(out, "news") || strings.Contains(out, "rests") || strings.Contains(out, "closed") {
		t.Errorf("the filter shows:\n%s", out)
	}
}

// Whoever makes the commit that a session offered has read the offer, so the session has no
// news left when the commit is made.
func TestSessionIsIdleOnceItsCommitIsMade(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	m.all[0].Session = "s1"
	m.place(m.all)
	at := time.Now().Add(-time.Hour)
	for _, step := range []struct{ state, want string }{
		{string(stateCommit), "$ commit ready"},
		{"done", "o idle"},
	} {
		m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: step.state, Since: at}}})
		if out := ansi.Strip(m.renderCard(m.all[0], 40, false)); !strings.Contains(out, step.want) {
			t.Errorf("as %s, the card lacks %q:\n%s", step.state, step.want, out)
		}
	}
}

// clearBoard returns a board of two projects with a session each, and a function that
// selects the card of one of them.
func clearBoard(t *testing.T, opts Options) (model, func(m model, name string) model) {
	t.Helper()
	m, _ := newBoard(t, map[string]string{"P-001 a": "active", "P-002 b": "active"}, opts)
	for i := range m.all {
		m.all[i].Session = "s" + m.all[i].Name[4:5]
	}
	m.place(m.all)
	return m, func(m model, name string) model {
		for _, p := range m.all {
			if p.Name == name {
				m.picked = key(p)
			}
		}
		if got := m.selected().Name; got != name {
			t.Fatalf("selected %s, want %s", got, name)
		}
		return m
	}
}

// A cleared one is idle: it shows what it asks, but nothing counts it as one that needs the
// user. It needs the user again once its session reports something new.
func TestClearedCardRestsUntilItsSessionSaysSomethingNew(t *testing.T) {
	file := filepath.Join(t.TempDir(), "seen.json")
	opts := Options{SeenFile: file, Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }}
	m, pick := clearBoard(t, opts)
	at := time.Now().Add(-time.Hour)
	asks := sessions.OpenSession{State: "blocked", Kind: "permission", Message: "approve Bash: ls", Since: at}
	other := sessions.OpenSession{State: "blocked", Kind: "question", Message: "Which color?", Since: at}
	look := func(m model, s1 sessions.OpenSession) model {
		return update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": s1, "s2": other}})
	}
	m = pick(onProjects(look(m, asks)), "P-001 a")
	if help := m.help(); !strings.Contains(help, clearKey+" clear") {
		t.Errorf("on a card that needs you, the keys read %q", help)
	}
	m = press(m, clearKey)
	idles := func(what string, m model) {
		t.Helper()
		out := viewsText(m) + "\n" + aboveFloor(m)
		for _, want := range []string{"o idle", "approve Bash: ls", clearedNote, "PROJECTS 2  ! 1  * 0  + 0  o 1\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: the board lacks %q:\n%s", what, want, out)
			}
		}
		if strings.Contains(out, approveButton) {
			t.Errorf("%s: the cleared card has a button:\n%s", what, out)
		}
		if _, waits := m.needing()["s1/blocked"]; waits || m.count(needsYou) != 1 {
			t.Errorf("%s: %d need you, with notices for %v", what, m.count(needsYou), m.needing())
		}
		if !strings.Contains(m.statusReport(), base64.StdEncoding.EncodeToString([]byte("1 need you"))) {
			t.Errorf("%s: the board reports %q", what, m.statusReport())
		}
	}
	idles("cleared", m)
	if help := m.help(); !strings.Contains(help, clearKey+" needs you again") {
		t.Errorf("on a cleared card, the keys read %q", help)
	}
	// n goes to what needs you, and never to the cleared card.
	for range 3 {
		if m = press(m, "n"); m.view != sessionsView || m.selected().Name != "P-002 b" {
			t.Errorf("n selects %s", m.selected().Name)
		}
	}
	m = look(onProjects(m), asks)
	idles("at the next look", m)

	// Another board, and one that starts later, know of it. It opens on what does need you.
	second, _ := clearBoard(t, opts)
	second = look(second, asks)
	if second.view != sessionsView || second.selected().Name != "P-002 b" {
		t.Errorf("a second board starts on view %d with %s selected", second.view, second.selected().Name)
	}
	second = onProjects(second)
	idles("on a second board", second)

	// Each of these is something new from the session, and ends the clearing.
	for what, now := range map[string]sessions.OpenSession{
		"a later report":  {State: "blocked", Kind: "permission", Message: "approve Bash: ls", Since: at.Add(time.Minute)},
		"another message": {State: "blocked", Kind: "permission", Message: "approve Bash: rm", Since: at},
		"another kind":    {State: "blocked", Kind: "question", Message: "approve Bash: ls", Since: at},
	} {
		next := pick(look(m, asks), "P-001 a")
		if !next.looked["s1"].cleared {
			next = press(next, clearKey)
		}
		idles("before "+what, next)
		if next = look(next, now); next.count(needsYou) != 2 || next.looked["s1"].cleared {
			t.Errorf("after %s, %d need you", what, next.count(needsYou))
		}
		if _, waits := next.needing()["s1/blocked"]; !waits {
			t.Errorf("after %s, no notice is due", what)
		}
		m = next
	}
	// A turn in between ends it too, even when the session then asks the same thing.
	m = press(pick(look(m, asks), "P-001 a"), clearKey)
	m = look(m, sessions.OpenSession{State: "working", Since: at})
	if m = look(m, asks); m.count(needsYou) != 2 {
		t.Errorf("after a turn, %d need you", m.count(needsYou))
	}
}

// A clearing outlasts the file, as when the cache folder is emptied while a board is up: the
// board that knows of it puts it on file again, for the others.
func TestClearingOutlastsItsFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "proj", "seen.json")
	opts := Options{SeenFile: file, Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }}
	asks := sessions.OpenSession{State: "blocked", Kind: "permission", Message: "approve Bash: ls", Since: time.Now().Add(-time.Hour)}
	look := func(m model) model {
		return update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": asks}})
	}
	m, pick := clearBoard(t, opts)
	m = press(pick(onProjects(look(m)), "P-001 a"), clearKey)
	if err := os.RemoveAll(filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}
	m = look(m)
	second, _ := clearBoard(t, opts)
	second = look(second)
	if m = look(m); m.count(needsYou) != 0 || second.count(needsYou) != 0 {
		t.Errorf("%d need you on the board that cleared, and %d on a later one", m.count(needsYou), second.count(needsYou))
	}
}

// The key takes a clearing back, and the board gives no notice for what the user just put
// there. A notice that the board gives is in retries until its command has answered.
func TestClearKeyTakesAClearingBack(t *testing.T) {
	m, pick := clearBoard(t, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
		Notify:   func(Notice) error { return nil },
	})
	look := sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "blocked", Message: "ok?"}, "s2": {State: "working"}}}
	m = pick(update(m, look), "P-001 a")
	for _, step := range []struct{ badge, said string }{
		{"+ unread", "cleared"},
		{"! asks", "needs you again"},
		{"+ unread", "cleared"},
	} {
		m = update(m, tea.KeyPressMsg{Code: 'c', Text: "c"})
		if out := ansi.Strip(m.render()); !strings.Contains(out, step.badge) || !strings.Contains(m.message, step.said) {
			t.Errorf("want %s and a line with %q, the board says %q:\n%s", step.badge, step.said, m.message, out)
		}
		if m = update(m, look); len(m.retries) != 0 {
			t.Errorf("as %s, the board gave a notice: %+v", step.badge, m.retries)
		}
	}
	// A session that starts to need the user by itself does get one.
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "blocked", Message: "ok?"}, "s2": {State: "blocked"}}})
	if _, gave := m.retries["s2/blocked"]; !gave {
		t.Errorf("a session that needs you gave no notice: %+v", m.retries)
	}
}

// A session that failed, works or gives no report can neither be cleared nor marked, and the board
// says why.
func TestTheClearKeyLeavesOtherStatesAlone(t *testing.T) {
	for state, why := range map[state]string{"error": "failed", "working": "is working", "": "gives no report", "paused": "gives no report"} {
		m, pick := clearBoard(t, Options{})
		m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: string(state), Message: "fix: Say why"}}})
		m = pick(m, "P-001 a")
		if help := m.help(); strings.Contains(help, clearKey+" ") {
			t.Errorf("as %q, the keys read %q", state, help)
		}
		m = press(m, clearKey)
		if got := m.looked["s1"].state; got != state || m.looked["s1"].cleared || !strings.HasPrefix(m.message, "P-001 a "+why) {
			t.Errorf("as %q, the key leaves %q and says %q", state, got, m.message)
		}
	}
	// A card without an open session has nothing for the key either.
	m, pick := clearBoard(t, Options{})
	if m = press(pick(m, "P-002 b"), clearKey); !strings.Contains(m.message, "P-002 b has no open session") {
		t.Errorf("without a session, the key says %q", m.message)
	}
}

// A cleared card still opens its session, and a question that the board heard in plain
// text can be cleared like one that Rex reports.
func TestClearedCardOpensAndAHeardQuestionClears(t *testing.T) {
	var opened []string
	at := time.Now().Add(-time.Hour)
	said := claude.Activity{Text: "Want the rest?", Asks: true}
	opts := Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {State: "done", Since: at}}, nil
		},
		Activity: func(string) claude.Activity { return said },
		Open:     func(p project.Project, _ bool) (string, error) { opened = append(opened, p.Name); return "", nil },
	}
	m, pick := clearBoard(t, opts)
	m = pick(update(m, m.loadSessions()()), "P-001 a")
	if m.count(needsYou) != 1 {
		t.Fatalf("%d need you", m.count(needsYou))
	}
	m = press(m, clearKey)
	m = update(m, m.loadSessions()())
	if out := aboveFloor(m); m.count(needsYou) != 0 || !strings.Contains(out, "o idle") || !strings.Contains(out, "Want the rest?") {
		t.Errorf("cleared, %d need you:\n%s", m.count(needsYou), out)
	}
	next, cmd := m.press("enter")
	if cmd == nil {
		t.Fatal("enter on a cleared card does nothing")
	}
	m = update(next, cmd())
	if len(opened) != 1 || opened[0] != "P-001 a" {
		t.Errorf("enter opened %v", opened)
	}
	m = update(m, m.loadSessions()())
	if !m.looked["s1"].cleared || m.count(needsYou) != 0 {
		t.Errorf("after it was opened, the card is cleared: %v, and %d need you", m.looked["s1"].cleared, m.count(needsYou))
	}
	if out := ansi.Strip(m.renderCard(m.all[0], 40, false)); !strings.Contains(out, "o idle") || !strings.Contains(out, "Want the rest?") {
		t.Errorf("after it was opened, the card is not idle with what it asks:\n%s", out)
	}
	// What Claude says next is new.
	said = claude.Activity{Text: "And the tests?", Asks: true}
	if m = update(m, m.loadSessions()()); m.count(needsYou) != 1 {
		t.Errorf("after a new question, %d need you", m.count(needsYou))
	}
}

// A cleared card is idle and says that it was cleared, whether its tab has been up ever since, or
// the user has left that tab and come back.
func TestClearedCardStaysIdleWhereverTheUserIs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "seen.json")
	opts := Options{SeenFile: file, Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil }}
	m, pick := clearBoard(t, opts)
	at := time.Now().Add(-time.Hour)
	look := func(m model, active bool) model {
		return update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{
			"s1": {State: "blocked", Kind: "permission", Message: "approve Bash: ls", Since: at, Active: active},
		}})
	}
	badge := func(m model) string {
		out := ansi.Strip(m.renderCard(m.all[0], 40, false))
		for _, badge := range []string{"+ unread", "o idle", "! asks"} {
			if strings.Contains(out, badge+" ") {
				return badge
			}
		}
		return "no badge"
	}
	// The user was in its tab before, and left, and is there again when they clear it.
	m = look(look(look(m, true), false), true)
	m.setFilter(everything)
	m = press(pick(m, "P-001 a"), clearKey)
	for _, step := range []struct {
		what   string
		active bool
		want   string
	}{
		{"right after, with its tab up", true, "o idle"},
		{"its tab is still up", true, "o idle"},
		{"the user went elsewhere", false, "o idle"},
		{"and came to its tab", true, "o idle"},
		{"and left again", false, "o idle"},
	} {
		if m = look(m, step.active); badge(m) != step.want || !m.looked["s1"].cleared || m.count(needsYou) != 0 {
			t.Errorf("%s: %s, want %s; cleared %v, %d need you", step.what, badge(m), step.want, m.looked["s1"].cleared, m.count(needsYou))
		}
		if out := ansi.Strip(m.render()); !strings.Contains(out, clearedMark+" approve Bash:") || !strings.Contains(out, "  "+clearedNote+"  ") {
			t.Errorf("%s: the card lacks what it asks:\n%s", step.what, out)
		}
	}
	// A board that starts later knows that it was cleared.
	later, _ := clearBoard(t, opts)
	if later = look(later, false); badge(later) != "o idle" || !later.looked["s1"].cleared {
		t.Errorf("a board that starts later: %s, cleared %v", badge(later), later.looked["s1"].cleared)
	}
}

// What a later version keeps in a record outlasts a board that does not know it: when the user sees the
// session, and when they mark one again that they marked before.
func TestUnknownFieldsOfTheSeenFileAreKept(t *testing.T) {
	at := time.Now().Add(-time.Hour).UTC()
	stamp := at.Format(time.RFC3339Nano)
	file := filepath.Join(t.TempDir(), "seen.json")
	text := `{"s1":{"since":"` + stamp + `","later":{"a":[1,2]}},"mark:s2":{"since":"` + stamp + `","seen":true,"later":"b"}}`
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	m, pick := clearBoard(t, Options{SeenFile: file})
	m = update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "done", Since: at}, "s2": {State: "done", Since: at}}})
	m = update(m, openedMsg{key: key(m.all[0])})
	press(pick(m, "P-002 b"), clearKey)
	all := seenRecords(t, file)
	if !all["s1"].Seen || all["mark:s2"].Seen {
		t.Errorf("the board noted nothing: %+v", all)
	}
	for id, want := range map[string]string{"s1": `{"later":{"a":[1,2]}}`, "mark:s2": `{"later":"b"}`} {
		if got := all[id].unknown; got != want {
			t.Errorf("%s has %q of a later version, want %q", id, got, want)
		}
	}
}
