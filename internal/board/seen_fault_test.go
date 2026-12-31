package board

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// asking is a look that finds s1 and s2 waiting for the user since a time.
func asking(at time.Time) map[string]sessions.OpenSession {
	return map[string]sessions.OpenSession{
		"s1": {State: "blocked", Message: "one?", Since: at},
		"s2": {State: "blocked", Message: "two?", Since: at},
	}
}

func seenRecords(t *testing.T, file string) map[string]lastTurn {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]lastTurn
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatalf("%q: %v", data, err)
	}
	return all
}

// A seen file that holds no records leaves the board without any, and the next change makes
// the file good again.
func TestASeenFileWithoutRecords(t *testing.T) {
	for _, text := range []string{"null", "", `{"s1":{"since":"20`, "[1]"} {
		file := filepath.Join(t.TempDir(), "seen.json")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		m, pick := clearBoard(t, Options{SeenFile: file})
		at := time.Now().Add(-time.Hour)
		look := asking(at)
		look["s2"] = sessions.OpenSession{State: "done", Since: at}
		m = press(pick(update(m, sessionsMsg{sessions: look}), "P-001 a"), clearKey)
		if all := seenRecords(t, file); !m.looked["s1"].cleared || all["s1"].Cleared == "" || len(all) != 2 {
			t.Errorf("over %q, cleared is %v and the file has %+v", text, m.looked["s1"].cleared, all)
		}
	}
}

// What the user clears or takes back holds on their board while the seen file cannot be used,
// and reaches the file once it can.
func TestAClearingOutlastsASeenFileThatCannotBeUsed(t *testing.T) {
	chmod := func(path string, mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	for what, breaks := range map[string]func(file string) (repair func()){
		"its folder cannot be written": func(file string) func() {
			chmod(filepath.Dir(file), 0o555)
			return func() { chmod(filepath.Dir(file), 0o755) }
		},
		"it cannot be read": func(file string) func() {
			chmod(file, 0)
			return func() { chmod(file, 0o644) }
		},
		"its lock is held": func(string) func() {
			held, err := lock.Named("seen")
			if err != nil {
				t.Fatal(err)
			}
			return func() { held.Close() }
		},
	} {
		file := filepath.Join(t.TempDir(), "seen.json")
		m, pick := clearBoard(t, Options{SeenFile: file})
		look := sessionsMsg{sessions: asking(time.Now().Add(-time.Hour))}
		holds := func(when string, m model, s1, s2 bool) {
			t.Helper()
			if m.looked["s1"].cleared != s1 || m.looked["s2"].cleared != s2 {
				t.Errorf("%s, %s: cleared are s1 %v and s2 %v, want %v and %v", what, when, m.looked["s1"].cleared, m.looked["s2"].cleared, s1, s2)
			}
		}
		m = press(pick(onProjects(update(m, look)), "P-002 b"), clearKey)
		holds("before", m, false, true)
		repair := breaks(file)
		t.Cleanup(repair)
		m = press(pick(m, "P-001 a"), clearKey)
		m = press(pick(m, "P-002 b"), clearKey)
		holds("right after", m, true, false)
		m = update(m, look)
		holds("at the next look", m, true, false)
		repair()
		m = update(m, look)
		holds("once the file is good", m, true, false)
		second, _ := clearBoard(t, Options{SeenFile: file})
		holds("on a second board", update(second, look), true, false)
	}
}

// A board that cannot read the seen file does not put its own records in the place of those
// that the file has.
func TestAnUnreadableSeenFileIsNotWrittenOver(t *testing.T) {
	file := filepath.Join(t.TempDir(), "seen.json")
	at := time.Now().Add(-time.Hour)
	m, pick := clearBoard(t, Options{SeenFile: file})
	press(pick(update(m, sessionsMsg{sessions: asking(at)}), "P-001 a"), clearKey)
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	later, _ := clearBoard(t, Options{SeenFile: file})
	look := asking(at)
	look["s2"] = sessions.OpenSession{State: "done", Since: at}
	update(later, sessionsMsg{sessions: look})
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	if all := seenRecords(t, file); all["s1"].Cleared == "" {
		t.Errorf("the file has %+v, without the clearing", all)
	}
}

// A look that misses a session, or cannot tell its state, says nothing new of it: what the user
// cleared stays so, and what they saw is not unread again. An old record of a closed session
// goes.
func TestALookThatMissesASessionKeepsItsRecord(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	whole := func() map[string]sessions.OpenSession {
		return map[string]sessions.OpenSession{"s1": {State: "blocked", Message: "one?", Since: at}, "s2": {State: "done", Since: at}}
	}
	for what, less := range map[string]map[string]sessions.OpenSession{
		"none is listed":         {},
		"no state could be read": {"s1": {}, "s2": {}},
	} {
		file := filepath.Join(t.TempDir(), "seen.json")
		stale, err := json.Marshal(map[string]lastTurn{"old": {Since: time.Now().Add(-keepClosed - time.Hour)}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, stale, 0o644); err != nil {
			t.Fatal(err)
		}
		m, pick := clearBoard(t, Options{SeenFile: file})
		m = update(m, sessionsMsg{sessions: whole()})
		m = update(m, openedMsg{key: key(m.all[1])})
		m = update(m, openedMsg{key: key(m.all[0])})
		m = press(pick(m, "P-001 a"), clearKey)
		for _, look := range []map[string]sessions.OpenSession{whole(), less, whole()} {
			m = update(m, sessionsMsg{sessions: look})
		}
		if !m.looked["s1"].cleared || m.looked["s2"].state != stateIdle {
			t.Errorf("after a look where %s, cleared is %v and what was seen is %q", what, m.looked["s1"].cleared, m.looked["s2"].state)
		}
		if all := seenRecords(t, file); len(all) != 2 {
			t.Errorf("where %s, the file has %+v, want s1 and s2", what, all)
		}
	}
}
