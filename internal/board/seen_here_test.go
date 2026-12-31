package board

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// never is a use of Rex that nothing shows.
const never = -1 << 30

// glance is a look at a session whose tab is up, in seconds after its turn ended.
type glance struct {
	at, used int   // when it is made, and when it finds that Rex was last used
	hidden   bool  // whether another pane is over the session
	away     bool  // whether no app shows its tab
	want     state // what the session is after it
}

// secondsAfter returns the time some seconds after another, and the zero one for never.
func secondsAfter(from time.Time, seconds int) time.Time {
	if seconds == never {
		return time.Time{}
	}
	return from.Add(time.Duration(seconds) * time.Second)
}

// A turn that ends in the tab that is up is read there once the user uses Rex with it in
// sight, and stays unread while nothing shows that they did.
func TestATurnIsReadWhereItEnded(t *testing.T) {
	const u, o = stateUnread, stateIdle
	for what, tt := range map[string]struct {
		opened int // when a floating board started, or never for a board that does not float
		looks  []glance
	}{
		"read in place":             {never, []glance{{1, -9, false, false, u}, {4, 3, false, false, o}, {7, 3, false, false, o}}},
		"the first look finds it":   {never, []glance{{60, 58, false, false, o}}},
		"no use since the end":      {never, []glance{{1, -9, false, false, u}, {4, -9, false, false, u}, {600, -9, false, false, u}}},
		"nothing tells of a use":    {never, []glance{{1, never, false, false, u}, {4, never, false, false, u}, {600, never, false, false, u}}},
		"use too soon after it":     {never, []glance{{1, 1, false, false, u}, {4, 2, false, false, u}, {600, 2, false, false, u}, {603, 601, false, false, o}}},
		"no app shows its tab":      {never, []glance{{1, -9, false, true, u}, {60, 58, false, true, u}}},
		"the app goes":              {never, []glance{{1, -9, false, false, u}, {9, -9, false, false, u}, {12, 11, false, true, u}}},
		"ended under a board":       {never, []glance{{-2, -9, true, false, u}, {1, 0, true, false, u}, {4, 4, true, false, u}, {60, 58, true, false, u}}},
		"that board is hidden then": {never, []glance{{1, 0, true, false, u}, {10, 9, false, false, u}, {13, 12, false, false, u}, {16, 13, false, false, o}}},
		"read, then a board opened": {never, []glance{{1, -9, false, false, u}, {4, -9, false, false, u}, {7, 6, true, false, o}}},
		"and keys went to it":       {never, []glance{{1, -9, false, false, u}, {4, -9, false, false, u}, {7, 7, true, false, o}}},
		"a board opened too soon":   {never, []glance{{2, -9, false, false, u}, {5, 3, true, false, u}, {60, 58, true, false, u}}},
		"nobody opened that board":  {never, []glance{{1, -9, false, false, u}, {4, -9, false, false, u}, {7, -9, true, false, u}}},
		"read, then this one began": {20, []glance{{21, 19, true, false, o}}},
		"this one began before it":  {-5, []glance{{1, -6, true, false, u}, {60, 58, true, false, u}}},
		"this one began too soon":   {2, []glance{{3, 2, true, false, u}, {60, 58, true, false, u}}},
	} {
		t.Run(what, func(t *testing.T) {
			opts := Options{SeenFile: filepath.Join(t.TempDir(), "seen.json")}
			board := func() model {
				m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, opts)
				return m
			}
			end := time.Now().Add(-time.Hour)
			m := board()
			m.seen.unmet.last = secondsAfter(end, tt.opened)
			sees := func(m model, g glance) model {
				return update(m, sessionsMsg{at: secondsAfter(end, g.at), used: secondsAfter(end, g.used), sessions: map[string]sessions.OpenSession{
					"s1": {State: "done", Since: end, Active: true, Front: !g.away, Hidden: g.hidden},
				}})
			}
			for _, g := range tt.looks {
				if m = sees(m, g); m.looked["s1"].state != g.want {
					t.Errorf("%d seconds after its end, with Rex used at %d: %s, want %s", g.at, g.used, m.looked["s1"].state, g.want)
				}
			}
			// Another board, which has no sign of its own, has it from the file.
			last := tt.looks[len(tt.looks)-1]
			if other := sees(board(), glance{at: last.at + 1, used: never}); other.looked["s1"].state != last.want {
				t.Errorf("another board has it as %s, want %s", other.looked["s1"].state, last.want)
			}
		})
	}
}

// The next turn of a session that was read is unread again.
func TestTheNextTurnIsUnread(t *testing.T) {
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{})
	end := time.Now().Add(-time.Hour)
	for i, want := range []state{stateIdle, stateUnread} {
		since := end.Add(time.Duration(i) * time.Minute)
		m = update(m, sessionsMsg{at: end.Add(62 * time.Second), used: end.Add(61 * time.Second), sessions: map[string]sessions.OpenSession{
			"s1": {State: "done", Since: since, Active: true, Front: true},
		}})
		if got := m.looked["s1"].state; got != want {
			t.Errorf("turn %d is %s, want %s", i+1, got, want)
		}
	}
}

// The records of a clearing that other boards leave can lack its time, or that it was seen. The
// session is idle and cleared by each, wherever the user is.
func TestAClearingOfAnotherBoard(t *testing.T) {
	asked := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	wait := waitOf(session{reported: stateAsks, message: "ok?", since: asked})
	for _, more := range []string{"", `,"left":true`, `,"seen":true`, `,"cleared_at":"` + asked.Format(time.RFC3339) + `"`} {
		file := filepath.Join(t.TempDir(), "seen.json")
		text := fmt.Sprintf(`{"s1":{"since":%q,"cleared":%q%s}}`, asked.Format(time.RFC3339), wait, more)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		m, _ := clearBoard(t, Options{SeenFile: file})
		for i, active := range []bool{true, false, true} {
			at := asked.Add(time.Duration(i+1) * time.Minute)
			m = update(m, sessionsMsg{at: at, used: at, sessions: map[string]sessions.OpenSession{
				"s1": {State: "blocked", Message: "ok?", Since: asked, Active: active, Front: active},
			}})
			if s := m.looked["s1"]; !s.cleared || s.state != stateIdle {
				t.Errorf("%s: look %d: cleared %v and %s, want idle", text, i+1, s.cleared, s.state)
			}
		}
	}
}

// A look asks when Rex was last used only for an unread session in front that was not seen, and
// a board that floats takes its start as the last moment that the tab under it showed.
func TestALookAsksForTheLastUse(t *testing.T) {
	end := time.Now().Add(-time.Hour)
	for what, tt := range map[string]struct {
		open sessions.OpenSession
		asks bool
	}{
		"unread in front":   {sessions.OpenSession{State: "done", Active: true, Front: true}, true},
		"unread elsewhere":  {sessions.OpenSession{State: "done"}, false},
		"no app":            {sessions.OpenSession{State: "done", Active: true}, false},
		"at work in front":  {sessions.OpenSession{State: "working", Active: true, Front: true}, false},
		"its workers work":  {sessions.OpenSession{State: "done", Active: true, Front: true, Workers: atWork("w")}, false},
		"it asks in front":  {sessions.OpenSession{State: "blocked", Active: true, Front: true}, false},
		"at rest in front":  {sessions.OpenSession{State: "idle", Active: true, Front: true}, false},
		"no report of it":   {sessions.OpenSession{Active: true, Front: true}, false},
		"a failed in front": {sessions.OpenSession{State: "error", Active: true, Front: true}, false},
	} {
		asked, used := 0, time.Time{}
		tt.open.Since = end
		m, pick := clearBoard(t, Options{
			Sessions: func() (map[string]sessions.OpenSession, error) {
				return map[string]sessions.OpenSession{"s1": tt.open}, nil
			},
			Used: func() time.Time { asked++; return used },
		})
		look := func(want int, when string) {
			t.Helper()
			asked = 0
			if m = update(m, m.loadSessions()()); asked != want {
				t.Errorf("%s, %s: asked %d times, want %d", what, when, asked, want)
			}
		}
		if !tt.asks {
			look(0, "at first")
			look(0, "again")
			if tt.open.State == "blocked" {
				m = press(pick(onProjects(m), "P-001 a"), clearKey)
				look(0, "once it was cleared")
			}
			continue
		}
		look(1, "at first")
		look(1, "while it is unread")
		used = time.Now()
		look(1, "when it is read")
		if got := m.looked["s1"].state; got != stateIdle {
			t.Errorf("%s: it is %s, want idle", what, got)
		}
		look(0, "once it was seen")
	}

	before := time.Now()
	if in := newModel(Options{}); !in.seen.unmet.last.IsZero() {
		t.Error("a board that does not float has a last moment")
	}
	if floats := newModel(Options{Hide: func() error { return nil }}); floats.seen.unmet.last.Before(before) {
		t.Errorf("a board that floats starts from %v", floats.seen.unmet.last)
	}
	// Without the field, a look goes on as it does when that gives nothing.
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{Sessions: func() (map[string]sessions.OpenSession, error) {
		return map[string]sessions.OpenSession{"s1": {State: "done", Since: end, Active: true, Front: true}}, nil
	}})
	if m = update(m, m.loadSessions()()); m.looked["s1"].state != stateUnread {
		t.Errorf("without Options.Used it is %s", m.looked["s1"].state)
	}
}
