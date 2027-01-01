package board

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// newProjects is the list of listBoard in a wide window, where a project can be made: made gets each
// that is asked for, and result says how it ends. Without one it is made, as P-050.
func newProjects(t *testing.T, result func(New) (project.Project, string, error)) (model, *[]New) {
	t.Helper()
	m, _ := listBoard(t)
	made := new([]New)
	m.opts.Create = func(n New) (project.Project, string, error) {
		*made = append(*made, n)
		if result != nil {
			return result(n)
		}
		p := project.Project{Name: "P-050 " + n.Title, Dir: "/w/" + n.Category + "/P-050 " + n.Title, Category: n.Category, Status: project.Active, Session: n.Session, Rank: 50}
		return p, p.FullName() + ": linked.", nil
	}
	return update(m, tea.WindowSizeMsg{Width: 150, Height: 40}), made
}

// enter presses openKey, and returns the board before and after what comes of that.
func enter(m model) (during, after model) {
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	during = next.(model)
	if cmd == nil {
		return during, during
	}
	return during, update(during, cmd())
}

// strike presses keys as the terminal reports them: the names of keys, or a text letter by letter.
func strike(m model, keys ...string) model {
	for _, key := range keys {
		msg, named := taps[key]
		if special := (map[string]tea.KeyPressMsg{
			eraseKey: {Code: tea.KeyBackspace}, backStateKey: {Code: tea.KeyTab, Mod: tea.ModShift}, stopKey: {Code: 'c', Mod: tea.ModCtrl},
		})[key]; special.Code != 0 {
			msg, named = special, true
		}
		if named && msg.Text == "" {
			m = update(m, msg)
			continue
		}
		for _, r := range key {
			m = update(m, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	return m
}

// saidBelow returns the lines of the footer without their styles.
func saidBelow(m model) string { return ansi.Strip(strings.Join(m.footerLines(), "\n")) }

// newKey asks for the title of a project, with the name of the session to edit, and openKey makes
// the project. The session stays selected, and then leads to its card among the active ones.
func TestAProjectFromASession(t *testing.T) {
	m, made := newProjects(t, nil)
	m = onTab(t, m, "A1") // tax forms
	if row := buttonsOf(m, detailWide, detailHigh); row != "  "+" enter"+openButton+keyGap+"P New project"+keyGap+"c Mark unread" {
		t.Errorf("the detail has %q", row)
	}
	m = press(m, newKey)
	if got := saidBelow(m); got != "new project: tax forms_" {
		t.Fatalf("the footer asks %q", got)
	}
	// Every letter is text, also those that are keys of the board.
	m = strike(m, eraseKey, eraseKey, "qpP?/n", eraseKey, eraseKey)
	if got := saidBelow(m); got != "new project: tax forqpP?_" || m.view != sessionsView || m.helping || m.finding {
		t.Fatalf("after letters the footer asks %q", got)
	}
	m = strike(m, emptyKey, "Tax 2")
	during, after := enter(m)
	if got := saidBelow(during); got != "making the project: Tax 2_" {
		t.Errorf("while it is made the footer has %q", got)
	}
	if want := []New{{Title: "Tax 2", Session: "s5", Dir: m.rows[m.row()].dir}}; !slices.Equal(*made, want) {
		t.Fatalf("made %+v, want %+v", *made, want)
	}
	s, _ := after.chosenRow()
	if s.id != "s5" || s.project.Name != "P-050 Tax 2" || saidBelow(after) != "P-050 Tax 2: linked." || after.failed {
		t.Fatalf("afterwards %s of %q is selected, and the footer has %q", s.id, s.project.Name, saidBelow(after))
	}
	if row := buttonsOf(after, detailWide, detailHigh); !strings.Contains(row, keyGap+toCard) || strings.Contains(row, "New project") {
		t.Errorf("the detail then has %q", row)
	}
	to := press(after, viewKey)
	if p := to.selected(); p == nil || p.Name != "P-050 Tax 2" || to.column != active {
		t.Errorf("%s leads to %+v in column %d", viewKey, p, to.column)
	}

	// The key with shift reported apart, and a click on the hint, ask the same. escKey takes it back.
	x, last, y := cellOf(t, onTab(t, after, "E1"), "P New project")
	for at := x; at <= last; at++ {
		if on := letGoAt(pressAt(onTab(t, after, "E1"), at, y), at, y); saidBelow(on) != "new project: old notes_" {
			t.Errorf("a click at %d of the hint: %q", at-x, saidBelow(on))
		}
	}
	on := press(onTab(t, after, "E1"), shift+"p")
	if saidBelow(on) != "new project: old notes_" {
		t.Errorf("with shift: %q", saidBelow(on))
	}
	if left := strike(on, escKey); saidBelow(left) != "" || left.naming != (naming{}) || len(*made) != 1 || chosenTab(left) != "E1" {
		t.Errorf("after %s the footer has %q", escKey, saidBelow(left))
	}
}

// newKey says why it does nothing.
func TestNoProjectFromThere(t *testing.T) {
	m, made := newProjects(t, nil)
	noID := listLook()
	open := noID.sessions["s5"]
	open.Pane, open.Claude = "pane5", ""
	delete(noID.sessions, "s5")
	noID.sessions["pane5"] = open
	for name, tt := range map[string]struct {
		m    model
		want string
	}{
		"a session of a project":   {onTab(t, m, "B1"), "belongs to P-001 Garden shed already"},
		"the projects":             {press(m, viewKey), "in the list of sessions"},
		"a session without an ID":  {onTab(t, update(m, noID), "A1"), "has no ID yet"},
		"a list without a session": {update(m, sessionsMsg{sessions: map[string]sessions.OpenSession{}}), "no session is selected"},
	} {
		if tt.m.view == sessionsView && len(tt.m.rows) > 0 && strings.Contains(buttonsOf(tt.m, detailWide, detailHigh), "New project") {
			t.Errorf("%s: the detail offers a new project", name)
		}
		on := press(tt.m, newKey)
		if on.naming.key != "" || !strings.Contains(saidBelow(on), tt.want) {
			t.Errorf("%s: the footer has %q, want %q", name, saidBelow(on), tt.want)
		}
	}
	if len(*made) > 0 {
		t.Errorf("made %+v", *made)
	}
}

// While the question is up nothing but a key and a paste reaches the board, and it stays through a
// look. A second openKey makes no second project.
func TestTheTitleStays(t *testing.T) {
	t.Parallel()
	m, made := newProjects(t, nil)
	m = strike(onTab(t, m, "A1"), newKey, emptyKey, "K")
	m = update(m, tea.PasteMsg{Content: "iln\r\nand\tpots\x1b[31m\u202e"})
	want := "new project: Kiln and pots[31m_"
	for y := range m.height - 1 {
		for x := 0; x < m.width; x += 7 {
			on := letGoAt(pressAt(m, x, y), x, y)
			if saidBelow(on) != want || on.view != sessionsView || chosenTab(on) != "A1" {
				t.Fatalf("a click at %d,%d: %q", x, y, saidBelow(on))
			}
		}
	}
	on := update(update(m, tea.MouseWheelMsg{X: 3, Y: 9, Button: tea.MouseWheelDown}), listLook())
	if saidBelow(on) != want || chosenTab(on) != "A1" {
		t.Errorf("after the wheel and a look: %q", saidBelow(on))
	}
	during, _ := enter(on)
	again, cmd := during.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil || len(*made) != 1 {
		t.Errorf("a second %s makes %d projects", openKey, len(*made))
	}
	if typed := strike(again.(model), "x", escKey); saidBelow(typed) != "making the project: Kiln and pots[31m_" {
		t.Errorf("a key while it is made: %q", saidBelow(typed))
	}
}

// What makes nothing leaves the question up with the text and the reason, until the next key. A
// project without its session ends it, with the command that links them.
func TestAProjectThatIsNotMade(t *testing.T) {
	no := errors.New("mkdir P-050 x: no space left on device")
	m, made := newProjects(t, func(New) (project.Project, string, error) { return project.Project{}, "", no })
	m = press(onTab(t, m, "A1"), newKey)
	for _, empty := range []string{"", " "} {
		on := strike(m, emptyKey)
		if empty != "" {
			on = strike(on, empty)
		}
		if _, on = enter(on); len(*made) != 0 || !strings.Contains(saidBelow(on), "\na project needs a title") {
			t.Errorf("an empty title: %q", saidBelow(on))
		}
	}
	_, on := enter(m)
	if saidBelow(on) != "new project: tax forms_\n"+no.Error() {
		t.Errorf("the footer has %q", saidBelow(on))
	}
	if on = strike(on, "2"); saidBelow(on) != "new project: tax forms2_" {
		t.Errorf("after a key the footer has %q", saidBelow(on))
	}
	if enter(on); len(*made) != 2 {
		t.Errorf("tried %d times", len(*made))
	}

	const command = `to link it, run this CLI command: proj record "P-050" --session s5`
	m, _ = newProjects(t, func(New) (project.Project, string, error) {
		return project.Project{Name: "P-050 tax forms", Dir: "/w/P-050 tax forms"}, "P-050 tax forms is made, without its session: full\n" + command, no
	})
	_, on = enter(press(onTab(t, m, "A1"), newKey))
	if s, _ := on.chosenRow(); on.naming.key != "" || !on.failed || !strings.HasSuffix(saidBelow(on), command) || !isNoProject(s.project) || chosenTab(on) != "A1" {
		t.Errorf("without the link the footer has %q", saidBelow(on))
	}
	if !slices.ContainsFunc(on.all, func(p project.Project) bool { return p.Name == "P-050 tax forms" }) {
		t.Error("the project that was made is not on the board")
	}
}

// A session that ends, that gives way to another in its tab, or that gets a project, while the question
// is up makes none, and the footer says which of these it was.
func TestTheSessionChangesDuringTheQuestion(t *testing.T) {
	m, made := newProjects(t, nil)
	m = press(onTab(t, m, "A1"), newKey)
	closed := listLook()
	delete(closed.sessions, "s5")
	linked := m
	linked.place(append(slices.Clone(m.all), project.Project{Name: "P-060 Taxes", Dir: "/w/P-060 Taxes", Session: "s5", Status: project.Active}))
	// Claude Code starts another session in the tab, as after /clear.
	other := listLook()
	other.sessions["s9"] = other.sessions["s5"]
	delete(other.sessions, "s5")
	for name, tt := range map[string]struct {
		on   model
		says string
	}{
		"closed":          {update(m, closed), "tax forms is not in that tab any more, so nothing was made"},
		"another session": {update(m, other), "tax forms is not in that tab any more, so nothing was made"},
		"linked":          {linked, "this session belongs to P-060 Taxes now, so nothing was made"},
	} {
		on := tt.on
		if !strings.HasPrefix(saidBelow(on), "new project: tax forms_") {
			t.Errorf("%s: the question is gone: %q", name, saidBelow(on))
		}
		if _, on = enter(on); len(*made) != 0 || on.naming.key != "" || !strings.HasPrefix(saidBelow(on), tt.says) {
			t.Errorf("%s: made %d, and the footer has %q", name, len(*made), saidBelow(on))
		}
	}
}

// With categories the question names the one that the projects view shows, or the first when that
// shows all, and stateKey goes to the next.
func TestTheCategoryOfANewProject(t *testing.T) {
	m, made := newProjects(t, nil)
	m.categories, m.category = []string{"", "career", "home"}, "home"
	m = press(onTab(t, m, "A1"), newKey)
	if got := saidBelow(m); got != "new project in home: tax forms_" || !strings.Contains(ansi.Strip(m.render()), "tab another category") {
		t.Errorf("the footer asks %q", got)
	}
	for _, want := range []string{"career", "home", "career"} {
		if m = strike(m, stateKey); saidBelow(m) != "new project in "+want+": tax forms_" {
			t.Errorf("after %s the footer asks %q, want %s", stateKey, saidBelow(m), want)
		}
	}
	if back := strike(m, backStateKey); back.naming.to != "home" {
		t.Errorf("%s leads to %s", backStateKey, back.naming.to)
	}
	if enter(m); len(*made) != 1 || (*made)[0].Category != "career" {
		t.Errorf("made %+v", *made)
	}
	all := strike(m, escKey)
	all.category = project.All
	if all = press(all, newKey); all.naming.to != "career" {
		t.Errorf("from all categories the question proposes %q", all.naming.to)
	}
	one := strike(m, escKey)
	one.categories, one.category = []string{"home"}, "home"
	if one = press(one, newKey); one.naming.to != "home" || strings.Contains(ansi.Strip(one.render()), "another category") {
		t.Errorf("with one category the board reads:\n%s", ansi.Strip(one.render()))
	}
}

// The end of the title and the cursor show in every width, and no line is wider than the terminal.
// The question works without room for the detail.
func TestALongTitleInANarrowTerminal(t *testing.T) {
	t.Parallel()
	for _, title := range []string{strings.Repeat("long title ", 40) + "END", strings.Repeat("\u7a6f", 60) + "END", "END"} {
		for _, width := range []int{20, 24, 33, 60, 80, 150} {
			for _, height := range []int{9, 12, 40} {
				m, made := newProjects(t, func(New) (project.Project, string, error) {
					return project.Project{}, "", errors.New("mkdir " + title + ": file name too long")
				})
				m.categories, m.category = []string{"a category with a long name", "home"}, "a category with a long name"
				m = update(m, tea.WindowSizeMsg{Width: width, Height: height})
				m = strike(onTab(t, m, "A1"), newKey, emptyKey)
				m = update(m, tea.PasteMsg{Content: title})
				if first := strings.Split(saidBelow(m), "\n")[0]; !strings.HasSuffix(first, "_") || width > 24 && !strings.HasSuffix(first, "END_") {
					t.Errorf("%dx%d: the footer asks %q", width, height, first)
				}
				if line := ansi.Strip(m.render()); width >= 33 && !strings.Contains(line, "esc leave it") {
					t.Errorf("%dx%d: nothing says how to leave the question", width, height)
				}
				_, refused := enter(m)
				for _, on := range []model{m, refused} {
					screen := strings.Split(ansi.Strip(on.render()), "\n")
					if len(screen) > height {
						t.Errorf("%dx%d: the board has %d lines", width, height, len(screen))
					}
					for _, line := range on.footerLines() {
						if ansi.StringWidth(line) > width {
							t.Errorf("%dx%d: %q is too wide", width, height, ansi.Strip(line))
						}
					}
				}
				if len(*made) != 1 || (*made)[0].Title != title {
					t.Errorf("%dx%d: made %d", width, height, len(*made))
				}
			}
		}
	}
}

// A load that finds the new folder before the board hears of it leaves one card of the project.
func TestANewProjectShowsOnce(t *testing.T) {
	m, _ := newProjects(t, nil)
	made := project.Project{Name: "P-050 x", Dir: "/w/P-050 x", Status: project.Active}
	m = update(m, projectsMsg{projects: append(slices.Clone(m.all), made), edits: m.edits})
	m = update(m, createdMsg{key: "s5", project: made})
	n := 0
	for _, p := range m.all {
		if p.Dir == made.Dir {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the board has it %d times", n)
	}
}
