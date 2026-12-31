package board

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// markWorld is one session, s1 of P-001 a, and the boards that look at it.
type markWorld struct {
	t    *testing.T
	opts Options
	on   sessions.OpenSession
	gave int // notices
}

func newMarkWorld(t *testing.T, reports string) *markWorld {
	w := &markWorld{t: t, on: sessions.OpenSession{State: reports, Since: time.Now().Add(-time.Hour)}}
	w.opts = Options{
		SeenFile: filepath.Join(t.TempDir(), "seen.json"),
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": w.on}, nil
		},
		Open:   func(project.Project, bool) (string, error) { return "", nil },
		Notify: func(Notice) error { w.gave++; return nil },
	}
	return w
}

// board returns another board, with s1 selected in a view after its first look.
func (w *markWorld) board(up view) model {
	w.t.Helper()
	m, pick := clearBoard(w.t, w.opts)
	if m = w.look(m); up == projectsView {
		return pick(onProjects(m), "P-001 a")
	}
	return m
}

func (w *markWorld) look(m model) model { return update(m, m.loadSessions()()) }

func (w *markWorld) is(what string, m model, want state) {
	w.t.Helper()
	if s := m.looked["s1"]; s.state != want || s.cleared {
		w.t.Errorf("%s: %q, cleared %v; want %q", what, s.state, s.cleared, want)
	}
}

// The key goes both ways in both views, whether a session reports that it is idle or has been
// read, and what the user chose holds at the next look and on a board that starts later.
func TestTheClearKeyMarksReadAndUnread(t *testing.T) {
	for _, up := range []view{projectsView, sessionsView} {
		for _, reports := range []string{"done", "idle"} {
			w := newMarkWorld(t, reports)
			w.on.Active, w.on.Front = true, true
			m, now := w.board(up), state(reports)
			for range 4 {
				button, says := "c Mark read", "marked as read"
				if now == stateIdle {
					button, says = "c Mark unread", "marked as unread"
				}
				if out := ansi.Strip(update(m, m.loadSessions()()).render()); up == sessionsView && !strings.Contains(out, button) {
					t.Errorf("the detail lacks %q:\n%s", button, out)
				}
				now = map[state]state{stateUnread: stateIdle, stateIdle: stateUnread}[now]
				if m = press(m, clearKey); !strings.Contains(m.message, says) || m.selected().Name != "P-001 a" {
					t.Errorf("the key says %q with %s selected", m.message, m.selected().Name)
				}
				w.is("right after", m, now)
				m = w.look(w.look(m))
				w.is("two looks later", m, now)
				w.is("on a later board", w.board(up), now)
			}
			if w.gave != 0 || len(m.retries) != 0 {
				t.Errorf("reports %s: %d notices", reports, w.gave)
			}
		}
	}
}

// One marked as unread is read again as any unread one is: by coming to its tab, by using Rex with
// it in sight, and by opening it. The report going from done to idle is no sign of that.
func TestOneMarkedUnreadIsReadByLooking(t *testing.T) {
	for _, reports := range []string{"done", "idle"} {
		marked := func(active bool) (*markWorld, model) {
			w := newMarkWorld(t, reports)
			w.on.Active, w.on.Front = active, active
			m := w.board(projectsView)
			if reports == "done" {
				m = press(m, clearKey)
			}
			m = press(m, clearKey)
			w.is("marked", m, stateUnread)
			return w, m
		}
		w, m := marked(true)
		w.on.State, w.on.Since = "idle", w.on.Since.Add(time.Minute)
		m = w.look(m)
		w.is("it reports idle", m, stateUnread)
		w.on.Active = false
		m = w.look(m)
		w.is("the user left its tab", m, stateUnread)
		w.on.Active = true
		m = w.look(m)
		w.is("and came back", m, stateIdle)
		w.is("on a later board", w.board(projectsView), stateIdle)
		w.is("and marked once more", w.look(press(m, clearKey)), stateUnread)

		w, m = marked(false)
		m = update(m, openedMsg{key: key(m.all[0])})
		w.is("opened from the board", w.look(m), stateIdle)

		now := time.Now()
		for _, onBoard := range []bool{false, true} {
			w, m = marked(true)
			w.on.OnBoard = onBoard
			asked := false
			m.opts.Used = func() time.Time { asked = true; return now }
			m.loadSessions()()
			if !asked {
				t.Errorf("reports %s: a look does not ask when Rex was used", reports)
			}
			for _, step := range []struct {
				used int
				want state
			}{{-60, stateUnread}, {1, stateUnread}, {29, stateIdle}} {
				if onBoard { // the keys go to a board beside it
					step.want = stateUnread
				}
				found := m.loadSessions()().(sessionsMsg)
				found.at, found.used = secondsAfter(now, step.used+1), secondsAfter(now, step.used)
				m = update(m, found)
				w.is("used in sight", m, step.want)
			}
		}
	}
}

// markedBy is the state that an unread session has after presses of clearKey.
func markedBy(keys []string) state {
	if len(keys)%2 == 1 {
		return stateIdle
	}
	return stateUnread
}

// Another turn ends what the user marked, either way, also one that no look found at work.
func TestAnotherTurnEndsAMark(t *testing.T) {
	for _, keys := range [][]string{{clearKey}, {clearKey, clearKey}} {
		for _, between := range []string{"", "working", "blocked", "error"} {
			w := newMarkWorld(t, "done")
			m := press(w.board(projectsView), keys...)
			w.is("marked", m, markedBy(keys))
			if between != "" {
				w.on.State = between
				m = w.look(m)
				w.is("in the next turn", m, state(between))
			}
			w.on.State, w.on.Since = "done", w.on.Since.Add(time.Minute)
			m = w.look(m)
			w.is("after the next turn", m, stateUnread)
			w.on.Active = true
			m = w.look(m)
			w.is("and once seen", m, stateIdle)
			if data, err := os.ReadFile(w.opts.SeenFile); err != nil || strings.Contains(string(data), markRecord) {
				t.Errorf("after %q the file has %s, %v", between, data, err)
			}
		}
		// What a session started can run on while its own turn is over.
		w := newMarkWorld(t, "done")
		m := press(w.board(projectsView), keys...)
		want := markedBy(keys)
		w.on.Workers = atWork("npm run dev")
		m = w.look(m)
		w.is("a worker runs", m, stateWorking)
		w.on.Workers = nil
		w.is("and is over", w.look(m), want)
	}
}

// A look that was under way when the key was pressed takes nothing back: neither one of this board
// nor one of another, which can be from before the turn ended. Both have a turn that ended since.
func TestAMarkDuringALook(t *testing.T) {
	for _, keys := range [][]string{{clearKey}, {clearKey, clearKey}} {
		w := newMarkWorld(t, "done")
		m, other := w.board(projectsView), w.board(projectsView)
		same := m.loadSessions()()
		ended := w.on.Since
		w.on.State, w.on.Since = "working", ended.Add(-time.Minute)
		before := other.loadSessions()()
		w.on.State = "done"
		older := other.loadSessions()()
		w.on.Since = ended.Add(time.Minute)
		newer := m.loadSessions()()
		w.on.Since = ended
		m = press(m, keys...)
		want := markedBy(keys)
		w.is("marked", m, want)
		w.is("a look of this board", update(m, same), want)
		update(other, before)
		update(other, older)
		w.is("after late looks of another", w.look(m), want)
		w.is("a turn that ended since", update(m, newer), stateUnread)
	}
}

// What the user marked holds while the file cannot be written, is seen there once, and reaches the
// file when it can be written again.
func TestAMarkWithoutItsFile(t *testing.T) {
	w := newMarkWorld(t, "idle")
	m := w.board(projectsView)
	if err := os.MkdirAll(filepath.Join(w.opts.SeenFile+".tmp", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	m = w.look(press(m, clearKey))
	w.is("marked", m, stateUnread)
	w.on.Active = true
	m = w.look(w.look(m))
	w.is("seen", m, stateIdle)
	m = press(m, clearKey)
	if err := os.RemoveAll(w.opts.SeenFile + ".tmp"); err != nil {
		t.Fatal(err)
	}
	w.look(m)
	w.is("on a later board", w.board(projectsView), stateUnread)
}

// A board of before this record leaves it alone: it goes by the records under the ID of a session,
// and drops one of a session that it does not find only when its Since is old. So the record under
// the ID stays what such a board reads.
func TestAMarkIsARecordOfItsOwn(t *testing.T) {
	w := newMarkWorld(t, "done")
	records := func() (all map[string]lastTurn) {
		data, err := os.ReadFile(w.opts.SeenFile)
		if err != nil || json.Unmarshal(data, &all) != nil {
			t.Fatalf("%s, %v", data, err)
		}
		return all
	}
	m := w.board(projectsView)
	was := records()["s1"]
	press(m, clearKey)
	all := records()
	if all["s1"] != was || !all[markRecord+"s1"].Seen || !all[markRecord+"s1"].Since.Equal(w.on.Since) {
		t.Errorf("the file has %+v, and had %+v", all, was)
	}
}

// Only the selected session is marked, and it stays selected in its new place. A filter keeps the
// card while others of it are left, and goes with the last one.
func TestAMarkMovesTheSelectedOneAlone(t *testing.T) {
	m, _ := listBoard(t)
	m = press(onTab(t, m, "A10"), clearKey) // the kiln
	if chosenTab(m) != "A10" || tabs(m) != "B1 C1 D1 A2 AA1 A1 A10 E1" {
		t.Errorf("marked as read: %s selected of %s", chosenTab(m), tabs(m))
	}
	if m = press(m, clearKey); chosenTab(m) != "A10" || tabs(m) != "B1 C1 D1 A2 AA1 A10 A1 E1" {
		t.Errorf("marked as unread: %s selected of %s", chosenTab(m), tabs(m))
	}

	look := sessionsMsg{sessions: map[string]sessions.OpenSession{"s1": {State: "done"}, "s2": {State: "done"}}}
	m, _ = clearBoard(t, Options{})
	m = update(m, look)
	m.setFilter(unread)
	first := m.selected().Name
	m = update(press(m, clearKey), look)
	if m.filter != unread || m.selected().Name != first || m.count(unread) != 1 {
		t.Errorf("filter %d with %s selected and %d unread", m.filter, m.selected().Name, m.count(unread))
	}
	last := "P-001 a"
	if first == last {
		last = "P-002 b"
	}
	if m = press(m, "k"); m.selected().Name != last {
		m = press(m, "j")
	}
	if m = press(m, clearKey); m.filter != idle || m.selected().Name != last || m.count(unread) != 0 {
		t.Errorf("after the last: filter %d with %s selected and %d unread", m.filter, m.selected().Name, m.count(unread))
	}
}

// A click on the button of the detail does what the key does, in both directions.
func TestTheMarkButtonsTakeAClick(t *testing.T) {
	w := newMarkWorld(t, "done")
	m := w.board(sessionsView)
	for _, step := range []struct {
		button string
		want   state
	}{{"c Mark read", stateIdle}, {"c Mark unread", stateUnread}} {
		for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if before, _, found := strings.Cut(line, step.button); found && y < m.height-1 {
				m, _ = m.click(ansi.StringWidth(before), y)
				m, _ = m.release(ansi.StringWidth(before), y)
				break
			}
		}
		w.is(step.button, m, step.want)
	}
}

// What the user marked is kept as long as the record of a session is, from when they marked it: a look
// can miss a session that said nothing for longer than that.
func TestAMarkOfAnOldReportOutlastsALook(t *testing.T) {
	for _, state := range []string{"idle", "done", "blocked"} {
		m, r := closeBoard(t)
		r.change("c1", func(s *sessions.OpenSession) { s.State, s.Since = state, time.Now().Add(-2*keepClosed) })
		m = press(onTab(t, update(m, m.loadSessions()()), "C1"), clearKey)
		s, _ := m.chosenRow()
		all := r.open
		r.open = map[string]sessions.OpenSession{"s2": all["s2"]}
		m = update(m, m.loadSessions()())
		r.open = all
		m = onTab(t, update(m, m.loadSessions()()), "C1")
		if now, _ := m.chosenRow(); now.state != s.state || now.cleared != s.cleared {
			t.Errorf("%s: it was %s, and is %s after a look without it", state, s.state, now.state)
		}
	}
}

// A mark from a clock that was ahead does not keep the user from marking the session again, nor one
// marked as unread from being read once they go to its tab.
func TestAMarkFromAClockThatWasAhead(t *testing.T) {
	m, r := closeBoard(t)
	r.change("c1", func(s *sessions.OpenSession) { s.State, s.Since = "done", time.Now().Add(-time.Hour) })
	m = press(onTab(t, update(m, m.loadSessions()()), "C1"), clearKey)
	s, _ := m.chosenRow()
	was := m.seen.all[markRecord+s.id]
	was.ClearedAt = was.ClearedAt.Add(time.Hour)
	m.seen.all[markRecord+s.id] = was
	for _, want := range []state{stateUnread, stateIdle} {
		m = press(onTab(t, m, "C1"), clearKey)
		if s, _ = m.chosenRow(); s.state != want {
			t.Errorf("the board says %q, and the session is %s", m.message, s.state)
		}
	}
	m = press(m, clearKey)
	ahead := m.seen.all[markRecord+s.id]
	ahead.ClearedAt = ahead.ClearedAt.Add(time.Hour)
	m.seen.all[markRecord+s.id] = ahead
	for _, up := range []bool{false, true} {
		r.change("c1", func(s *sessions.OpenSession) { s.Active = up })
		m = update(m, m.loadSessions()())
	}
	if s, _ = onTab(t, m, "C1").chosenRow(); s.state != stateIdle {
		t.Errorf("the user went to its tab, and it is %s", s.state)
	}
}
