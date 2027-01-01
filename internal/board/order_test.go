package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// note writes the frontmatter of a project of newBoard, as of a time.
func note(t *testing.T, root, name, front string, at time.Time) {
	t.Helper()
	readme := filepath.Join(root, name, "README.md")
	if err := os.WriteFile(readme, []byte("---\n"+front+"---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(readme, at, at); err != nil {
		t.Fatal(err)
	}
}

func noted(t *testing.T, root, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, name, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// The cards of Active and of Waiting are in the order of their projects' activity, the latest
// first: that of an open session, or else of the session on record, or else of the README.md.
// The cards of the other columns are in the order of their ranks, whatever their times.
func TestActiveAndWaitingAreInTheOrderOfActivity(t *testing.T) {
	said := map[string]time.Time{"s-c": created.Add(2 * time.Hour), "s-d": created.Add(time.Minute), "s-e": created.Add(2 * time.Hour)}
	asked := map[string]int{}
	var asking sync.Mutex
	open := map[string]sessions.OpenSession{}
	m, root := newBoard(t, map[string]string{
		"P-001 a": "active", "P-002 b": "active", "P-003 c": "active", "P-004 d": "active",
		"P-005 e": "waiting", "P-006 f": "waiting",
		"P-007 g": "backlog", "P-008 h": "backlog", "P-009 i": "backlog",
	}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) { return open, nil },
		Activity: func(session string) claude.Activity {
			asking.Lock()
			defer asking.Unlock()
			asked[session]++
			return claude.Activity{SaidAt: said[session]}
		},
	})
	if got := order(m); m.column != active || got != "d c b a" {
		t.Fatalf("with notes of one time, column %d has %q", m.column, got)
	}
	note(t, root, "P-001 a", "status: active\nclaude_session: s-a\n", created.Add(3*time.Hour))
	note(t, root, "P-002 b", "status: active\n", created.Add(time.Hour))
	note(t, root, "P-003 c", "status: active\nclaude_session: s-c\n", created)
	note(t, root, "P-004 d", "status: active\nclaude_session: s-d\n", created)
	// A note that was written after its session spoke counts for more: a move writes it.
	note(t, root, "P-005 e", "status: waiting\nclaude_session: s-e\n", created.Add(4*time.Hour))
	note(t, root, "P-006 f", "status: waiting\n", created.Add(3*time.Hour))
	note(t, root, "P-008 h", "status: backlog\nrank: 0.5\n", created.Add(9*time.Hour))
	open["s-d"] = sessions.OpenSession{State: "idle", Since: created.Add(5 * time.Hour)}
	load := func() {
		t.Helper()
		m = update(m, m.loadProjects()())
		m = onProjects(update(m, m.loadSessions()()))
	}
	load()
	// The open session of d reported last. The session of c spoke after b was written, and
	// that of a has no time, so its note does.
	if got := order(m); got != "d a c b" {
		t.Errorf("active has %q, want d a c b", got)
	}
	if m = press(m, "l"); m.column != waiting || order(m) != "e f" {
		t.Errorf("column %d has %q, want e f in waiting", m.column, order(m))
	}
	if m = press(m, "h", "h"); m.column != backlog || order(m) != "i g h" {
		t.Errorf("column %d has %q, want i g h in backlog", m.column, order(m))
	}
	if !strings.Contains(m.help(), "HJKL move") {
		t.Errorf("in backlog the keys read %q", m.help())
	}

	// The selection stays on its card when that goes to another place.
	if m = press(m, "l", "G"); m.selected().Name != "P-002 b" {
		t.Fatalf("the last card of active is %s", m.selected().Name)
	}
	note(t, root, "P-002 b", "status: active\n", created.Add(6*time.Hour))
	if load(); order(m) != "b d a c" || m.selected().Name != "P-002 b" || m.index() != 0 {
		t.Errorf("after b was written: %q with %s selected, at %d", order(m), m.selected().Name, m.index())
	}
	// The keys that put a card in another place say how the column is sorted, and write nothing.
	if !strings.Contains(m.help(), "HL move") || strings.Contains(m.help(), "HJKL") {
		t.Errorf("in active the keys read %q", m.help())
	}
	for _, k := range []string{"J", "K"} {
		if m = press(m, k); order(m) != "b d a c" || m.failed || m.message != "Active is sorted by activity; HL move a card" {
			t.Errorf("%s: %q, with the message %q", k, order(m), m.message)
		}
	}
	if got := noted(t, root, "P-002 b"); got != "---\nstatus: active\n---\n" {
		t.Errorf("J and K wrote %q", got)
	}

	// A session that gave no time is asked again only while it is open.
	before := asked["s-a"]
	load()
	if load(); asked["s-a"] != before || asked["s-c"] <= 2 {
		t.Errorf("s-a was asked %d more times, and s-c %d times in all", asked["s-a"]-before, asked["s-c"])
	}
	// The look at the sessions asks an open one too, so the projects are loaded alone here.
	open["s-a"] = sessions.OpenSession{State: "idle"}
	load()
	before = asked["s-a"]
	if m.loadProjects()(); asked["s-a"] == before {
		t.Error("s-a is open and was not asked for the order of the cards")
	}
	delete(open, "s-a")

	// A card that is moved to the column is its first one, and keeps its rank for the way back.
	m = press(m, "h", "G")
	if m.selected().Name != "P-008 h" {
		t.Fatalf("the last card of backlog is %s", m.selected().Name)
	}
	if m = press(m, "L"); m.column != active || order(m) != "h b d a c" || m.selected().Name != "P-008 h" {
		t.Errorf("moved to column %d: %q with %s selected", m.column, order(m), m.selected().Name)
	}
	if got := noted(t, root, "P-008 h"); got != "---\nstatus: active\nrank: 0.5\n---\n" {
		t.Errorf("the move wrote %q", got)
	}
	if load(); order(m) != "h b d a c" || m.selected().Name != "P-008 h" {
		t.Errorf("from disk: %q with %s selected", order(m), m.selected().Name)
	}
	if m = press(m, "H"); m.column != backlog || order(m) != "i g h" || m.selected().Name != "P-008 h" {
		t.Errorf("moved back to column %d: %q with %s selected", m.column, order(m), m.selected().Name)
	}
}

// The Done column has the cards of the twenty projects that were done last, the latest first,
// and its heading counts them all. A project is done when its card is moved there, which
// its README.md notes then and for no other project.
func TestDoneHasTheProjectsThatWereDoneLast(t *testing.T) {
	name := func(i int) string { return fmt.Sprintf("P-%03d %c", i, 'a'+i-1) }
	statuses := map[string]string{name(24): "backlog"}
	for i := 1; i <= 23; i++ {
		statuses[name(i)] = "done"
	}
	open := map[string]sessions.OpenSession{}
	m, root := newBoard(t, statuses, Options{Sessions: func() (map[string]sessions.OpenSession, error) { return open, nil }})
	for i := 1; i <= 21; i++ {
		finished := time.Date(2026, 3, i, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
		note(t, root, name(i), "status: done\nfinished: "+finished+"\n", created)
	}
	// The last two were done before any day was noted. The one that was written last is the
	// first of them, and both come after all that have a day.
	note(t, root, name(22), "status: done\nclaude_session: s-v\n", created.Add(time.Hour))
	load := func() {
		t.Helper()
		m = update(m, m.loadProjects()())
		m = onProjects(update(m, m.loadSessions()()))
	}
	load()
	for m.column != done {
		m = press(m, "l")
	}
	if got := order(m); got != "u t s r q p o n m l k j i h g f e d c b" || m.older != 3 {
		t.Errorf("done has %q and %d more, want the last twenty and 3", got, m.older)
	}
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	counts := func(text string) int {
		found := 0
		for _, line := range lines {
			if strings.Contains(line, text) {
				found++
			}
		}
		return found
	}
	if len(lines) != m.height || counts("DONE 20/23") != 1 {
		t.Errorf("the board, %d lines of %d, does not count them once:\n%s", len(lines), m.height, strings.Join(lines, "\n"))
	}
	// Where the cards do not all fit, those that are out of view are counted under them.
	short := update(m, tea.WindowSizeMsg{Width: 130, Height: 16})
	short.settle()
	lines = strings.Split(ansi.Strip(short.render()), "\n")
	if len(lines) != short.height || counts("more below") != 1 || counts("DONE 20/23") != 1 {
		t.Errorf("the short board, %d lines of %d, does not count them once:\n%s", len(lines), short.height, strings.Join(lines, "\n"))
	}
	if m = press(m, "J"); m.failed || m.message != "Done is sorted by when its projects were done; HL move a card" {
		t.Errorf("J says %q", m.message)
	}

	// A search finds the earlier ones as well.
	found := typed(m, "/P-0")
	if found.column = done; order(found) != "u t s r q p o n m l k j i h g f e d c b a v w" || found.older != 0 || !strings.HasSuffix(ansi.Strip(found.heading(done)), "DONE 23") {
		t.Errorf("the search has %q and %d more under %q", order(found), found.older, ansi.Strip(found.heading(done)))
	}

	// A card that is moved to Done is its first one, and its README.md has the time of that.
	for m.column != backlog {
		m = press(m, "h")
	}
	unmoved := noted(t, root, name(22)) + noted(t, root, name(23)) + noted(t, root, name(2))
	for _, column := range []int{active, waiting, done} {
		if m = press(m, "L"); m.column != column || m.selected().Name != name(24) {
			t.Fatalf("L went to column %d with %s selected, want column %d", m.column, m.selected().Name, column)
		}
	}
	if got := order(m); got != "x u t s r q p o n m l k j i h g f e d c" || m.older != 4 {
		t.Errorf("after the move, done has %q and %d more", got, m.older)
	}
	moved, err := project.Load(filepath.Join(root, name(24)))
	if err != nil || time.Since(moved.Finished) > time.Minute || time.Since(moved.Finished) < 0 {
		t.Errorf("the moved project was done at %v, %v", moved.Finished, err)
	}
	if got := noted(t, root, name(24)); got != "---\nstatus: done\nfinished: "+moved.Finished.Format(time.RFC3339)+"\n---\n" {
		t.Errorf("the move wrote %q", got)
	}
	if got := noted(t, root, name(22)) + noted(t, root, name(23)) + noted(t, root, name(2)); got != unmoved {
		t.Errorf("the move changed other projects:\n%s", got)
	}
	if load(); order(m) != "x u t s r q p o n m l k j i h g f e d c" || m.selected().Name != name(24) {
		t.Errorf("from disk: %q with %s selected", order(m), m.selected().Name)
	}
	// One that leaves Done is no longer done at any time.
	if m = press(m, "H"); m.column != waiting || noted(t, root, name(24)) != "---\nstatus: waiting\nfinished:\n---\n" {
		t.Errorf("moved out to column %d, with %q", m.column, noted(t, root, name(24)))
	}
	if m = press(m, "l"); m.column != done || order(m) != "u t s r q p o n m l k j i h g f e d c b" || m.older != 3 {
		t.Errorf("after it left, done has %q and %d more", order(m), m.older)
	}

	// An earlier one whose session is open is a card too.
	open["s-v"] = sessions.OpenSession{State: "idle"}
	if load(); order(m) != "u t s r q p o n m l k j i h g f e d c b v" || m.older != 2 {
		t.Errorf("with the session of v open, done has %q and %d more", order(m), m.older)
	}
}
