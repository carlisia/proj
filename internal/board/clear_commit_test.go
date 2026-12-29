package board

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/rex"
)

// offerWorld is what the boards of a test look at: the session s1 of P-001 a, whose last message
// has a commit ready, in as many tabs as open has.
type offerWorld struct {
	file  string // the seen file
	open  map[string]rex.OpenSession
	did   claude.Activity
	made  bool     // whether the commit is made
	given []string // the needs that the boards gave a notice of
}

const readyTitle = "fix: Say why"

func newOfferWorld(t *testing.T) *offerWorld {
	at := time.Now().Add(-time.Hour).UTC() // as Rex and a transcript have it
	return &offerWorld{
		file: filepath.Join(t.TempDir(), "seen.json"),
		open: map[string]rex.OpenSession{"s1": {Claude: "s1", Label: "B1 - a", State: "done", Since: at}},
		did:  offer(at),
	}
}

// offer is a message with a commit ready, said at a time.
func offer(at time.Time) claude.Activity {
	return claude.Activity{Text: "The parser is done.", SaidAt: at, Commit: claude.Commit{Title: readyTitle, At: at}}
}

// asking adds a question to what the session said.
func (w *offerWorld) asking() *offerWorld {
	w.did.Asks, w.did.Text = true, "Shall I go on?"
	return w
}

// board returns a board on this world that has looked once, with P-001 a selected in a view.
func (w *offerWorld) board(t *testing.T, up view) model {
	t.Helper()
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		SeenFile:  w.file,
		Sessions:  func() (map[string]rex.OpenSession, error) { return maps.Clone(w.open), nil },
		Activity:  func(string) claude.Activity { return w.did },
		Committed: func(claude.Commit) bool { return w.made },
		Notify:    func(Notice) error { return nil },
	})
	m.all[0].Session = "s1"
	m = w.look(m)
	m.show(up)
	m.settle()
	return m
}

// look has a board look, and runs the commands of the notices that it then gives.
func (w *offerWorld) look(m model) model { return w.take(m, m.loadSessions()().(sessionsMsg)) }

// press presses keys, after each of which the board gives the notices that are due.
func (w *offerWorld) press(m model, keys ...string) model {
	for _, k := range keys {
		m = w.give(press(m, k))
	}
	return m
}

func (w *offerWorld) take(m model, found sessionsMsg) model {
	m, _ = m.handle(found)
	return w.give(m)
}

func (w *offerWorld) give(m model) model {
	m.notify()
	for key, again := range m.retries {
		w.given = append(w.given, key)
		m, _ = m.handle(notifiedMsg{key: key, of: again})
	}
	m.settle()
	return m
}

// is fails unless the board shows the session in a state, cleared or not.
func is(t *testing.T, what string, m model, want state, cleared bool) {
	t.Helper()
	s := m.looked["s1"]
	if s.state != want || s.cleared != cleared {
		t.Errorf("%s: the session is %q, cleared %v; want %q, %v", what, s.state, s.cleared, want, cleared)
	}
	needs := 0
	if want.needsYou() {
		needs = 1
	}
	if n := m.count(needsYou); n != needs || len(m.needing()) != needs {
		t.Errorf("%s: %d need the user, with notices for %v; want %d", what, n, m.needing(), needs)
	}
}

// In both views, clearKey clears a ready commit as it does a question: the session is unread and
// says that it was cleared, nothing counts it as one that needs the user, and the key again takes
// that back. The footer and the detail offer the key for each.
func TestAReadyCommitCanBeCleared(t *testing.T) {
	for _, up := range []view{sessionsView, projectsView} {
		w := newOfferWorld(t)
		m := w.board(t, up)
		is(t, "at first", m, stateCommit, false)
		if help := m.help(); !strings.Contains(help, clearKey+" clear") {
			t.Errorf("view %d: on a ready commit the keys read %q", up, help)
		}
		if out := ansi.Strip(m.render()); up == sessionsView && !strings.Contains(out, "Clear "+clearKey) {
			t.Errorf("the detail has no button to clear with:\n%s", out)
		}
		m = w.press(m, clearKey)
		is(t, "cleared", m, stateUnread, true)
		m = w.look(m)
		is(t, "at the next look", m, stateUnread, true)
		out := ansi.Strip(m.render())
		for _, want := range []string{"+ unread", clearedNote, readyTitle, "! 0  + 1"} {
			if !strings.Contains(closer(out), want) && !strings.Contains(out, want) {
				t.Errorf("view %d: cleared, the board lacks %q:\n%s", up, want, out)
			}
		}
		if help := m.help(); !strings.Contains(help, clearKey+" needs you again") {
			t.Errorf("view %d: on a cleared commit the keys read %q", up, help)
		}
		if next := w.press(m, needsYouKey); !strings.Contains(next.message, "nothing needs you") {
			t.Errorf("view %d: n goes to a cleared commit, and says %q", up, next.message)
		}
		is(t, "on a later board", w.board(t, up), stateUnread, true)
		m = w.look(w.press(m, clearKey))
		is(t, "taken back", m, stateCommit, false)
		is(t, "taken back, on a later board", w.board(t, up), stateCommit, false)
		if len(w.given) != 0 {
			t.Errorf("view %d: the board gave notices: %v", up, w.given)
		}
	}
}

// The listing of the keys names a ready commit among what clearKey clears.
func TestTheListingSaysThatACommitCanBeCleared(t *testing.T) {
	for _, group := range explained {
		for _, line := range group.lines {
			if slices.Contains(line.keys, clearKey) && !strings.Contains(line.does, "commit") {
				t.Errorf("the listing says of %s: %q", clearKey, line.does)
			}
		}
	}
}

// A cleared commit stays so when it is made, when its branch is left, when a look misses what the
// session said, and when Rex reports the same end of the turn anew. Only a later message ends it,
// also one with the same title.
func TestAClearedCommitLastsUntilALaterMessage(t *testing.T) {
	w := newOfferWorld(t)
	m := w.press(w.board(t, projectsView), clearKey)
	said := w.did
	pane := w.open["s1"]
	for _, step := range []struct {
		what string
		does func()
		want state
	}{
		{"the commit is made", func() { w.made = true }, stateIdle},
		{"its branch is left", func() { w.made = false }, stateUnread},
		{"a look misses the message", func() { w.did = claude.Activity{} }, stateIdle},
		{"the next one has it", func() { w.did = said }, stateUnread},
		{"Rex could not tell the state", func() { w.open["s1"] = rex.OpenSession{Claude: "s1"} }, stateUnread},
		{"the session was resumed", func() { pane.Since = pane.Since.Add(time.Minute); w.open["s1"] = pane }, stateUnread},
	} {
		step.does()
		m = w.look(m)
		is(t, step.what, m, step.want, step.want == stateUnread)
		is(t, step.what+", on a later board", w.board(t, projectsView), step.want, step.want == stateUnread)
	}
	if len(w.given) != 0 {
		t.Errorf("the boards gave notices: %v", w.given)
	}
	w.did = offer(said.SaidAt.Add(2 * time.Minute))
	is(t, "a later message with the same title", w.look(m), stateCommit, false)
}

// Where a message has a commit ready and asks something too, clearKey clears the commit, which
// shows the question, then the question, and then takes both back. The commit that is made
// meanwhile changes nothing of the question. None of it is news.
func TestClearingACommitShowsTheQuestionBehindIt(t *testing.T) {
	for _, up := range []view{sessionsView, projectsView} {
		w := newOfferWorld(t).asking()
		m := w.board(t, up)
		is(t, "at first", m, stateCommit, false)
		m = w.press(m, clearKey)
		is(t, "the commit cleared", m, stateAsks, false)
		if strings.Contains(m.message, "takes that back") || !strings.Contains(m.message, "asks") {
			t.Errorf("with the commit cleared the board says %q", m.message)
		}
		if out := ansi.Strip(m.render()); !strings.Contains(out, "! asks") || !strings.Contains(out, "Shall I go on?") {
			t.Errorf("view %d: the question does not show:\n%s", up, out)
		}
		m = w.look(m)
		is(t, "at the next look", m, stateAsks, false)
		second := w.board(t, up)
		is(t, "on a later board", second, stateAsks, false)
		w.made = true
		is(t, "and the commit made", w.look(m), stateAsks, false)
		w.made = false

		m = w.look(w.press(w.look(m), clearKey))
		is(t, "both cleared", m, stateUnread, true)
		second = w.look(second)
		is(t, "both, on the other board", second, stateUnread, true)
		w.made = true
		m, second = w.look(m), w.look(second)
		is(t, "both, and the commit made", m, stateUnread, true)
		is(t, "both, and the commit made, on the other board", second, stateUnread, true)
		w.made = false
		m = w.look(m)
		is(t, "both, and the branch left", m, stateUnread, true)

		m = w.look(w.press(m, clearKey))
		is(t, "both taken back", m, stateCommit, false)
		if len(w.given) != 0 {
			t.Errorf("view %d: the boards gave notices: %v", up, w.given)
		}
		is(t, "both taken back, on the other board", w.look(second), stateCommit, false)
	}
}

// A board that was up before another one cleared the commit gives no notice of the question that
// this shows, and one of the question of a later message.
func TestTheQuestionBehindAClearedCommitIsNoNews(t *testing.T) {
	w := newOfferWorld(t).asking()
	m, other := w.board(t, projectsView), w.board(t, projectsView)
	w.press(m, clearKey)
	other = w.look(w.look(other))
	is(t, "on the other board", other, stateAsks, false)
	if len(w.given) != 0 {
		t.Errorf("the other board gave notices: %v", w.given)
	}
	later := w.did.SaidAt.Add(time.Minute)
	w.did = claude.Activity{Text: "Which color?", Asks: true, SaidAt: later}
	w.open["s1"] = rex.OpenSession{Claude: "s1", Label: "B1 - a", State: "working", Since: later}
	other = w.look(other)
	w.open["s1"] = rex.OpenSession{Claude: "s1", Label: "B1 - a", State: "done", Since: later}
	if w.look(other); len(w.given) != 1 {
		t.Errorf("a later question gave %d notices, want 1", len(w.given))
	}
}

// A commit is cleared on the row of each tab of its session, and taken back on each.
func TestClearingACommitGoesForEachTab(t *testing.T) {
	for _, asks := range []bool{false, true} {
		w := newOfferWorld(t)
		if asks {
			w.asking()
		}
		w.open["b2"] = rex.OpenSession{Claude: "s1", Label: "B2 - a", State: "idle", Since: w.open["s1"].Since.Add(time.Second)}
		m := w.board(t, sessionsView)
		for _, tab := range []string{"B1", "B2"} {
			cleared := w.press(onTab(t, m, tab), clearKey)
			if asks {
				if a, b := cleared.looked["s1"].state, cleared.looked["b2"].state; a != stateAsks || b != stateAsks {
					t.Errorf("the commit cleared on %s, the tabs are %q and %q", tab, a, b)
				}
				cleared = w.press(onTab(t, cleared, tab), clearKey)
			}
			cleared = w.look(cleared)
			if n := cleared.countOpen(needsYou); n != 0 || !cleared.looked["s1"].cleared || !cleared.looked["b2"].cleared {
				t.Errorf("asks %v: cleared on %s, %d tabs still need you", asks, tab, n)
			}
			if n := w.look(w.press(onTab(t, cleared, tab), clearKey)).countOpen(needsYou); n != 2 {
				t.Errorf("asks %v: taken back on %s, %d tabs need you, want both", asks, tab, n)
			}
		}
	}
}

// The key can come while a look is under way. One that finds the commit made leaves the session
// idle, or with its question, without a notice, and one that finds a later message shows that.
func TestClearingACommitDuringALook(t *testing.T) {
	for what, tt := range map[string]struct {
		asks, later bool
		want        state
	}{
		"the commit is made":                        {want: stateIdle},
		"the commit is made, and a question stays":  {asks: true, want: stateAsks},
		"a later message has the same title":        {later: true, want: stateCommit},
		"a later message has the same and asks too": {asks: true, later: true, want: stateCommit},
	} {
		w := newOfferWorld(t)
		if tt.asks {
			w.asking()
		}
		m := w.board(t, projectsView)
		if tt.later {
			asks, text := w.did.Asks, w.did.Text
			at := w.did.SaidAt.Add(time.Minute)
			w.did = offer(at)
			w.did.Asks, w.did.Text = asks, text
			w.open["s1"] = rex.OpenSession{Claude: "s1", Label: "B1 - a", State: "done", Since: at}
		} else {
			w.made = true
		}
		found := m.loadSessions()().(sessionsMsg)
		m = w.take(w.press(m, clearKey), found)
		is(t, what, m, tt.want, false)
		is(t, what+", a look later", w.look(m), tt.want, false)
		is(t, what+", on a later board", w.board(t, projectsView), tt.want, false)
		if !tt.later && len(w.given) != 0 {
			t.Errorf("%s: the board gave notices: %v", what, w.given)
		}
	}
}

// Once the commit is made the key has nothing to clear or to take back, and a question that was
// behind it is cleared and taken back like any other.
func TestClearKeyOnceTheCommitIsMade(t *testing.T) {
	w := newOfferWorld(t)
	m := w.press(w.board(t, projectsView), clearKey)
	w.made = true
	m = w.press(w.look(m), clearKey)
	is(t, "made", m, stateIdle, false)
	if !strings.Contains(m.message, "only a session that asks or has a commit ready") {
		t.Errorf("the key says %q", m.message)
	}

	w = newOfferWorld(t).asking()
	m = w.press(w.board(t, projectsView), clearKey, clearKey)
	w.made = true
	m = w.press(w.look(m), clearKey)
	is(t, "the question taken back", m, stateAsks, false)
	is(t, "at the next look", w.look(m), stateAsks, false)
	is(t, "cleared again", w.look(w.press(m, clearKey)), stateUnread, true)
}

// A cleared commit is seen like any unread session, counted from the clearing, and by opening it.
func TestAClearedCommitIsUnreadUntilItsTabIsSeen(t *testing.T) {
	for _, asks := range []bool{false, true} {
		w := newOfferWorld(t)
		keys := []string{clearKey}
		if asks {
			w.asking()
			keys = append(keys, clearKey)
		}
		up := func(active bool) {
			s := w.open["s1"]
			s.Active = active
			w.open["s1"] = s
		}
		up(true)
		m := w.press(w.board(t, projectsView), keys...)
		opened := w.look(update(m, openedMsg{key: key(m.all[0])}))
		if got := opened.looked["s1"]; got.state != stateIdle || !got.cleared {
			t.Errorf("asks %v: opened from the board, it is %q, cleared %v", asks, got.state, got.cleared)
		}
		m = w.press(w.look(opened), clearKey) // takes it back
		m = w.press(w.look(m), keys...)
		for _, step := range []struct {
			active bool
			want   state
		}{{true, stateUnread}, {false, stateUnread}, {true, stateIdle}, {false, stateIdle}} {
			up(step.active)
			if m = w.look(m); m.looked["s1"].state != step.want || !m.looked["s1"].cleared {
				t.Errorf("asks %v: with its tab up %v it is %q, cleared %v; want %q", asks, step.active, m.looked["s1"].state, m.looked["s1"].cleared, step.want)
			}
		}
	}
}

// earlierLook changes the seen file as a board does that clears only what a session asks: it
// keeps what it has on sessions that it does not find, drops a clearing of any other state than
// asks, and has whoever is offered a commit as one who read that. shows is the state that such a
// board then has for the session.
func earlierLook(t *testing.T, w *offerWorld) (shows state) {
	t.Helper()
	data, err := os.ReadFile(w.file)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]lastTurn{}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	one := newSession("s1", w.open["s1"], w.did)
	switch {
	case !w.made:
		one.reported, one.message = stateCommit, readyTitle
	case w.did.Asks:
		one.reported, one.kind, one.message = stateAsks, "question", w.did.Text
	}
	shows = one.reported
	for id, was := range all {
		if id != "s1" {
			if time.Since(was.Since) > keepClosed {
				delete(all, id)
			}
			continue
		}
		if was.Cleared != "" {
			if shows == stateAsks && waitOf(one) == was.Cleared {
				shows = stateUnread
				continue
			}
			delete(all, id)
		} else if shows == stateAsks || !one.since.Equal(was.Since) {
			delete(all, id)
		}
	}
	if shows == stateCommit {
		was := all["s1"]
		all["s1"] = lastTurn{Since: one.since, Left: true, Seen: true, Cleared: was.Cleared, ClearedAt: was.ClearedAt}
	}
	if data, err = json.Marshal(all); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return shows
}

// A board that clears only what a session asks can share the seen file. What it writes there
// neither ends nor marks as seen a commit that was cleared here, nor the question behind it, and
// it has the question as cleared once the commit is made.
func TestAnEarlierBoardKeepsAClearedCommit(t *testing.T) {
	for _, asks := range []bool{false, true} {
		w := newOfferWorld(t)
		m := w.board(t, projectsView)
		if asks {
			w.asking()
			m = w.press(w.look(m), clearKey)
			earlierLook(t, w)
			m = w.look(m)
			is(t, "the commit cleared, beside an earlier board", m, stateAsks, false)
		}
		m = w.press(m, clearKey)
		for range 3 {
			if shows := earlierLook(t, w); shows != stateCommit {
				t.Errorf("asks %v: the earlier board shows %q", asks, shows)
			}
			m = w.look(m)
			is(t, "beside an earlier board", m, stateUnread, true)
		}
		is(t, "on a later board", w.board(t, projectsView), stateUnread, true)
		w.made = true
		earlierLook(t, w)
		m = w.look(m)
		if want := stateUnread; asks {
			is(t, "the commit made", m, want, true)
			if shows := earlierLook(t, w); shows != want {
				t.Errorf("once the commit is made the earlier board shows %q, want %q", shows, want)
			}
			is(t, "after that", w.look(m), want, true)
		} else {
			is(t, "the commit made", m, stateIdle, false)
		}
	}
}

// What an earlier board cleared stays cleared here, and what it takes back needs the user here.
func TestAnEarlierBoardsClearingHolds(t *testing.T) {
	w := newOfferWorld(t).asking()
	m := w.press(w.board(t, projectsView), clearKey, clearKey)
	w.made = true
	m = w.look(m)
	is(t, "the question", m, stateUnread, true)
	records := seenRecords(t, w.file)
	delete(records, "s1") // as clearKey does there
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	is(t, "taken back on the earlier board", w.look(m), stateAsks, false)
}

// What the file has of a cleared commit goes once the session is in another turn.
func TestARecordOfAClearedCommitDoesNotStay(t *testing.T) {
	w := newOfferWorld(t).asking()
	m := w.press(w.board(t, projectsView), clearKey, clearKey)
	if all := seenRecords(t, w.file); len(all) < 2 {
		t.Errorf("with both cleared the file has %+v", all)
	}
	s := w.open["s1"]
	s.State, s.Since = "working", s.Since.Add(time.Minute)
	w.open["s1"] = s
	w.look(m)
	if all := seenRecords(t, w.file); len(all) != 0 {
		t.Errorf("the file has %+v", all)
	}
}

// A look that finds nothing new leaves the seen file as it is, whatever is cleared.
func TestALookWithNothingNewWritesNothing(t *testing.T) {
	for _, asks := range []bool{false, true} {
		w := newOfferWorld(t)
		if asks {
			w.asking()
		}
		m := w.board(t, projectsView)
		for _, what := range []string{"cleared", "cleared once more"} {
			m = w.look(w.press(m, clearKey))
			before, err := os.Stat(w.file)
			if err != nil {
				t.Fatal(err)
			}
			m = w.look(m)
			after, err := os.Stat(w.file)
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(before, after) {
				t.Errorf("asks %v: %s, the next look writes the file again", asks, what)
			}
		}
	}
}

// A cleared commit is read by a use of Rex with its tab in sight, counted from the clearing.
func TestAClearedCommitIsReadWhereItIs(t *testing.T) {
	for _, asks := range []bool{false, true} {
		w := newOfferWorld(t)
		tab := w.open["s1"]
		tab.Active, tab.Front = true, true
		w.open["s1"] = tab
		keys := []string{clearKey}
		if asks {
			w.asking()
			keys = append(keys, clearKey)
		}
		m := w.press(w.board(t, projectsView), keys...)
		now := time.Now()
		for _, step := range []struct {
			used int
			want state
		}{{-60, stateUnread}, {0, stateUnread}, {29, stateIdle}} {
			found := m.loadSessions()().(sessionsMsg)
			found.at, found.used = secondsAfter(now, step.used+1), secondsAfter(now, step.used)
			m = update(m, found)
			if s := m.looked["s1"]; s.state != step.want || !s.cleared {
				t.Errorf("asks %v, used %d seconds after: %s, cleared %v, want %s", asks, step.used, s.state, s.cleared, step.want)
			}
		}
	}
}
