package board

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// floatWorld is what the floating boards of a test share, one after another: the projects and the
// sessions of listBoard, each session on the pane "on-" and its ID, and the files of a cache folder.
// The projects are in work, but for the bike, which is in home.
type floatWorld struct {
	opts Options
	from string // the pane that the user is in, for the next board that comes up
	look sessionsMsg
}

func newFloatWorld(t *testing.T) *floatWorld {
	t.Helper()
	m, _ := listBoard(t)
	projects := slices.Clone(m.all)
	for i := range projects {
		projects[i].Category = "work"
		if projects[i].Name == "P-003 Bike" {
			projects[i].Category = "home"
		}
	}
	w := &floatWorld{opts: m.opts, look: listLook()}
	for id, open := range w.look.sessions {
		open.Pane = "on-" + id
		w.look.sessions[id] = open
	}
	cache := t.TempDir()
	w.opts.Load = func() ([]project.Project, error) { return projects, nil }
	w.opts.Categories = func() ([]string, error) { return []string{"home", "work"}, nil }
	w.opts.ViewFile, w.opts.CategoryFile = filepath.Join(cache, "view"), filepath.Join(cache, "category")
	w.opts.Hide = func() error { return nil }
	w.opts.From = func() string {
		from := w.from
		w.from = ""
		return from
	}
	return w
}

// starts returns a new board that the user brings up from a pane, before its first look at the
// sessions.
func (w *floatWorld) starts(pane string) model {
	w.from = pane
	m := update(newModel(w.opts), tea.WindowSizeMsg{Width: 160, Height: 24})
	return update(m, m.loadProjects()())
}

func (w *floatWorld) board(pane string) model { return w.looks(w.starts(pane)) }

// looks gives a board a look that begins now.
func (w *floatWorld) looks(m model) model {
	w.look.began = time.Now()
	return update(m, w.look)
}

// shows brings a hidden board up from a pane.
func shows(m model, pane string) model { return update(m, shownMsg{pane}) }

// at is where a board is: the tab of the selected session, or the category and the selected card.
func at(m model) string {
	if m.view == sessionsView {
		return chosenTab(m)
	}
	if m.card() == nil {
		return m.category + ": no card"
	}
	return m.category + ": " + m.card().Name
}

func isAt(t *testing.T, what string, m model, want string) {
	t.Helper()
	if got := at(m); got != want {
		t.Errorf("%s: the board is at %q, want %q", what, got, want)
	}
}

// A new floating board comes up on the view that the last one was left on. On the sessions it has
// the one of the user's pane selected, and on the projects what was selected there.
func TestANewFloatingBoardComesUpWhereTheLastOneWas(t *testing.T) {
	for what, tt := range map[string]struct {
		keys []string // on the board before, which came up on B1 of the sessions; nil for no such board
		pane string
		want string
	}{
		"no board before":                          {nil, "on-s6", "AA1"},
		"no board before, from a shell":            {nil, "a shell", "B1"},
		"left on the sessions":                     {[]string{downKey}, "on-s5", "A1"},
		"one that works":                           {[]string{downKey}, "on-s2", "A2"},
		"one without a report":                     {[]string{downKey}, "on-s9", "E1"},
		"left on the sessions, from a shell":       {[]string{downKey}, "a shell", "B1"},
		"left on the projects":                     {[]string{viewKey, upKey}, "on-s6", "work: P-002 Bread"},
		"another category":                         {[]string{viewKey, categoryKey, categoryKey}, "on-s6", "home: P-003 Bike"},
		"all of them":                              {[]string{viewKey, categoryKey, leftKey}, "on-s6", project.All + ": P-003 Bike"},
		"left on the projects and back":            {[]string{viewKey, upKey, viewKey}, "on-s6", "AA1"},
		"left on the projects, a filter":           {[]string{viewKey, stateKey, stateKey}, "on-s6", "work: P-002 Bread"},
		"left on the projects, from a shell there": {[]string{viewKey, upKey}, "a shell", "work: P-002 Bread"},
	} {
		w := newFloatWorld(t)
		if tt.keys != nil {
			before := w.board("a shell")
			isAt(t, what+", before", before, "B1")
			sent(before, tt.keys...)
			// A board in a tab goes to another category meanwhile.
			keepChoice(w.opts.CategoryFile, "home")
		}
		m := w.board(tt.pane)
		isAt(t, what, m, tt.want)
		if tt.want == "AA1" && !strings.Contains(listText(m), "seed list") {
			t.Errorf("%s: the selected session is not in sight:\n%s", what, listText(m))
		}
		if m.filter != everything {
			t.Errorf("%s: the board has filter %d", what, m.filter)
		}
		// No later look moves the selection.
		isAt(t, what+", at the next look", w.looks(press(m, downKey)), at(press(m, downKey)))
	}
}

// sent gives a board keys as the terminal sends them.
func sent(m model, keys ...string) model {
	for _, key := range keys {
		msg, known := taps[key]
		if !known {
			msg = tea.KeyPressMsg{Code: rune(key[0]), Text: key}
		}
		m = update(m, msg)
	}
	return m
}

// What the last board left can be gone, or no such thing.
func TestAFloatingBoardWithoutWhatWasKept(t *testing.T) {
	for text, want := range map[string]string{
		"":                              "AA1",
		"projects":                      "AA1",
		"sessions":                      "AA1",
		"projects\nwork\n/no/such/card": "work: P-002 Bread",
		"projects\ngone\n/no/such/card": "home: P-003 Bike",
		"projects\nhome\n":              "home: P-003 Bike",
	} {
		w := newFloatWorld(t)
		keepChoice(w.opts.ViewFile, text)
		isAt(t, strconv.Quote(text), w.board("on-s6"), want)
	}
}

// A key or a click before the first look settles the view, and n waits for the look, wherever the
// last board was. A board that is hidden before it settles when it is back.
func TestWhatTheUserDoesBeforeTheFirstLookWins(t *testing.T) {
	for _, kept := range []string{"sessions", "projects\nwork\n"} {
		w := newFloatWorld(t)
		keepChoice(w.opts.ViewFile, kept)
		early := w.starts("on-s6")
		if m := w.looks(sent(early, downKey)); m.view != projectsView {
			t.Errorf("%q: a key before the look: the board goes to %s", kept, at(m))
		}
		if m := w.looks(update(early, tea.MouseClickMsg{X: 30, Y: 12, Button: tea.MouseLeft})); m.view != projectsView {
			t.Errorf("%q: a click before the look: the board goes to %s", kept, at(m))
		}
		isAt(t, kept+": n before the look", w.looks(sent(early, needsYouKey)), "B1")
	}
	w := newFloatWorld(t)
	keepChoice(w.opts.ViewFile, "sessions")
	hidden := update(w.starts("on-s6"), escPress)
	isAt(t, "hidden before the look, and back", w.looks(shows(hidden, "on-s5")), "A1")
	if text, _ := os.ReadFile(w.opts.ViewFile); string(text) != "sessions" {
		t.Errorf("the board that nobody saw a view of left %q", text)
	}
}

// A hidden board that comes back on the sessions selects the one of the user's pane, with what was
// over the list gone. It does so once.
func TestAHiddenBoardComesBackOnTheSessionOfThePane(t *testing.T) {
	w := newFloatWorld(t)
	m := w.board("a shell")
	isAt(t, "from a pane with a session", shows(m, "on-s9"), "E1")
	isAt(t, "from a pane without one", w.looks(shows(press(m, downKey), "a shell")), "C1")
	isAt(t, "with the listing of the keys up", shows(press(m, helpKey), "on-s6"), "AA1")
	if back := shows(press(m, helpKey), "on-s6"); back.helping {
		t.Error("the listing of the keys is still over the session")
	}
	if back := shows(press(m, helpKey), "a shell"); !back.helping {
		t.Error("the listing of the keys is gone, with no session to show")
	}
	low := update(m, tea.WindowSizeMsg{Width: 60, Height: 12})
	if back := shows(low, "on-s9"); !strings.Contains(listText(back), "old notes") {
		t.Errorf("the selected session is not in sight:\n%s", listText(back))
	}

	// The selection makes nothing read.
	if back := w.looks(shows(m, "on-s4")); at(back) != "A10" || back.looked["s4"].state != stateUnread {
		t.Errorf("at %s, which is %s", at(back), back.looked["s4"].state)
	}

	// A session goes by another ID after a clear, on the same pane.
	open := w.look.sessions["s5"]
	delete(w.look.sessions, "s5")
	w.look.sessions["cleared"] = open
	isAt(t, "after a clear", w.looks(shows(m, "on-s5")), "A1")
	isAt(t, "after a clear that a look had found", shows(w.looks(m), "on-s5"), "A1")
}

// The session can have started since the last look. The first one that began since the board came up
// settles it, unless the user presses a key before that.
func TestASessionThatTheNextLookFinds(t *testing.T) {
	w := newFloatWorld(t)
	m := w.board("a shell")
	begun := time.Now()
	back := shows(m, "on-new")
	isAt(t, "before the look", back, "B1")
	late := w.look
	late.began = begun
	back = update(back, late)
	w.look.sessions["new"] = sessions.OpenSession{Label: "Z9 - new one", State: "idle", Pane: "on-new"}
	isAt(t, "with the look", w.looks(back), "Z9")
	isAt(t, "with a key first", w.looks(sent(back, downKey)), "C1")
	delete(w.look.sessions, "new")
	back = w.looks(back)
	w.look.sessions["new"] = sessions.OpenSession{Label: "Z9 - new one", State: "idle", Pane: "on-new"}
	isAt(t, "with a later look", w.looks(back), "B1")
}

// A hidden board comes back as it was on the projects, in a search, and while a title for a new
// project is asked for.
func TestAHiddenBoardThatComesBackAsItWas(t *testing.T) {
	w := newFloatWorld(t)
	w.opts.Create = func(New) (project.Project, string, error) { return project.Project{}, "", nil }
	m := w.board("a shell")
	named := press(shows(m, "on-s5"), newKey)
	making := typed(named, "Taxes")
	making.naming.making = true
	for what, before := range map[string]model{
		"projects":               press(m, viewKey, downKey),
		"projects with a filter": press(m, viewKey, stateKey),
		"a search in projects":   typed(press(m, viewKey), "/bre"),
		"a search":               typed(m, "/seed"),
		"a search without text":  typed(m, "/"),
		"a search for nothing":   typed(m, "/zzz"),
		"a title":                typed(named, "Taxes"),
		"a project on its way":   making,
	} {
		if strings.HasPrefix(what, "a title") && before.naming.title != "tax formsTaxes" {
			t.Fatalf("no title is asked for: %+v", before.naming)
		}
		after := shows(before, "on-s9")
		if after.render() != before.render() {
			t.Errorf("%s: the board does not come back as it was:\n%s", what, after.render())
		}
		if after = w.looks(after); at(after) != at(before) || after.query != before.query || after.naming != before.naming {
			t.Errorf("%s: at the next look it is at %s, was at %s", what, at(after), at(before))
		}
	}
}

// What is being opened goes on when the board comes back on another session.
func TestAnOpeningGoesOnWhenTheBoardComesBack(t *testing.T) {
	w := newFloatWorld(t)
	m, opens := w.board("a shell").press(openKey)
	m = shows(m, "on-s9")
	isAt(t, "while it is opened", m, "E1")
	if m.opens != 1 || m.opening == "" || !strings.HasPrefix(m.message, "opening ") {
		t.Errorf("%d are being opened, %q, and the board says %q", m.opens, m.opening, m.message)
	}
	if m = update(m, opens()); m.opens != 0 || m.failed {
		t.Errorf("once it is open, %d are being opened, and the board says %q", m.opens, m.message)
	}
}

// A board that floats nowhere keeps no view, and goes by none.
func TestABoardInATabKeepsNoView(t *testing.T) {
	w := newFloatWorld(t)
	file := w.opts.ViewFile
	w.opts.ViewFile, w.opts.From, w.opts.Hide = "", nil, nil
	m := w.board("on-s6")
	isAt(t, "a board in a tab", m, "B1")
	press(m, viewKey, downKey)
	if _, err := os.Stat(file); err == nil {
		t.Error("a board in a tab wrote the file of the view")
	}
	if m.awaitShow() != nil {
		t.Error("a board in a tab waits to be shown")
	}
}

// The board asks for the pane at each signal, and goes on waiting after one that had none, such as
// for a terminal that changed its size.
func TestAwaitShow(t *testing.T) {
	signals := make(chan os.Signal, 2)
	panes := []string{"", "on-s1"}
	m := newModel(Options{From: func() string { return "" }})
	m.showSignals = signals
	m.opts.From = func() string {
		pane := panes[0]
		panes = panes[1:]
		return pane
	}
	signals <- syscall.SIGWINCH
	signals <- syscall.SIGWINCH
	if msg := m.awaitShow()(); msg != (shownMsg{"on-s1"}) {
		t.Errorf("got %v", msg)
	}
}
