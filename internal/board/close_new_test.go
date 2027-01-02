package board

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

const (
	asksSeeds   = "close the tab C1 of seed list? It has no project to save a checkpoint in: P makes one first."
	asksKiln    = "close the tab C1 of P-050 Kiln? It has no checkpoint: s saves one first."
	keysOfNone  = "enter close the tab   P new project first   esc leave it"
	keysOfOne   = "enter close the tab   esc leave it   s checkpoint first"
	seedsAreOut = "seed list is not in that tab any more, so there is no tab to close"
)

// closeNewBoard is closeBoard as one that can make a project too: P-050, linked to its session, unless
// result says otherwise. The session of tab C1, which is of no project, is selected.
func closeNewBoard(t *testing.T, result func(New) (project.Project, string, error)) (model, *rexTabs, *[]New) {
	t.Helper()
	m, r := closeBoard(t)
	made := new([]New)
	m.opts.Create = func(n New) (project.Project, string, error) {
		*made = append(*made, n)
		if result != nil {
			return result(n)
		}
		p := project.Project{Name: "P-050 " + n.Title, Dir: "/w/P-050 " + n.Title, Status: project.Active, Session: n.Session, Rank: 50}
		return p, p.Name + ": linked.", nil
	}
	return onTab(t, m, "C1"), r, made
}

// below is overKeys for a footer that can have nothing over the keys.
func below(t *testing.T, m model) string {
	t.Helper()
	if m.footerHeight() == quietFooter {
		return ""
	}
	return overKeys(t, m)
}

// through gives the board a message, and does all that this leads to.
func through(m model, msg tea.Msg) model {
	next, cmd := m.Update(msg)
	return drained(next.(model), cmd)
}

func drained(m model, cmd tea.Cmd) model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, isBatch := msg.(tea.BatchMsg); isBatch {
		for _, one := range batch {
			m = drained(m, one)
		}
		return m
	}
	return through(m, msg)
}

// keyed presses keys as the terminal reports them, and does all that each leads to.
func keyed(m model, keys ...string) model {
	for _, key := range keys {
		m = through(m, taps[key])
	}
	return m
}

// The question about a session of no project offers to make one. That done, it comes back by itself for
// a session of the project, and nothing closes before its last answer.
func TestCloseOffersANewProject(t *testing.T) {
	for name, ask := range map[string]func(*testing.T, model) model{
		"the key": func(_ *testing.T, m model) model { return keyed(m, newKey) },
		"the hint": func(t *testing.T, m model) model {
			m, cmd := clickText(t, m, "P new project first")
			return drained(m, cmd)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, r, made := closeNewBoard(t, nil)
			m = keyed(m, closeKey)
			if said := below(t, m); said != asksSeeds || helpLine(m) != keysOfNone {
				t.Fatalf("the board says %q with the keys %q", said, helpLine(m))
			}
			m = ask(t, m)
			if said := below(t, m); said != "new project: seed list_" || !strings.HasPrefix(helpLine(m), "enter make it   esc leave it") {
				t.Fatalf("after P the board says %q with the keys %q", said, helpLine(m))
			}
			m = keyed(strike(m, emptyKey, "Kiln"), openKey)
			if want := []New{{Title: "Kiln", Session: "s3"}}; !slices.Equal(*made, want) {
				t.Fatalf("made %+v, want %+v", *made, want)
			}
			if said := below(t, m); said != asksKiln || helpLine(m) != keysOfOne {
				t.Fatalf("with a project the board says %q with the keys %q", said, helpLine(m))
			}
			if left := keyed(m, escKey); below(t, left) != "P-050 Kiln: linked." || chosenTab(left) != "C1" {
				t.Errorf("after esc the board says %q", below(t, left))
			}
			if len(r.closed)+len(r.saved) != 0 {
				t.Fatalf("closed %q and saved %q without a yes", r.closed, r.saved)
			}
			saved := project.Project{}
			save := m.opts.Save
			m.opts.Save = func(ctx context.Context, on sessions.OpenSession, p project.Project) error {
				saved = p
				return save(ctx, on, p)
			}
			m = keyed(m, saveKey)
			if saved.Name != "P-050 Kiln" || !slices.Equal(r.saved, []string{"c1"}) || !slices.Equal(r.closed, []string{"c1"}) {
				t.Errorf("saved %q of %q and closed %q; the board says %q", r.saved, saved.Name, r.closed, below(t, m))
			}
		})
	}
}

// The question that comes back is of its own time: it says what the session has by then, whatever the
// first one said.
func TestTheCloseQuestionComesBackAsItIsNow(t *testing.T) {
	for name, tt := range map[string]struct {
		change         func(*rexTabs)
		left, projects string // the question after esc at the title, and once there is a project
	}{
		"as it was": {func(*rexTabs) {}, asksSeeds, asksKiln},
		"at work": {
			func(r *rexTabs) { r.change("c1", func(s *sessions.OpenSession) { s.State = "working" }) },
			"close the tab C1 of seed list? It is at work. It has no project to save a checkpoint in: P makes one first.",
			"close the tab C1 of P-050 Kiln? It is at work. To save a checkpoint first, run /rex-proj-checkpoint there yourself: it is at work.",
		},
		"the board": {
			func(r *rexTabs) { r.change("c1", func(s *sessions.OpenSession) { s.WithBoard = true }) },
			"close the tab C1 of seed list? This board closes too. It has no project to save a checkpoint in: P makes one first.",
			"close the tab C1 of P-050 Kiln? This board closes too. It has no checkpoint: s saves one first.",
		},
		"unsent text": {
			func(r *rexTabs) { r.typed, r.unread = "and", errors.New("its prompt has text in it") },
			"close the tab C1 of seed list? The unsent text in its prompt is lost. It has no project to save a checkpoint in: P makes one first.",
			"close the tab C1 of P-050 Kiln? The unsent text in its prompt is lost. To save a checkpoint first, send or clear that text and run /rex-proj-checkpoint there yourself.",
		},
		"another program": {
			func(r *rexTabs) {
				r.unread = errors.New("another program takes the keys in its tab")
				r.blind = r.unread
			},
			asksSeeds,
			"close the tab C1 of P-050 Kiln? To save a checkpoint first, run /rex-proj-checkpoint there yourself: another program takes the keys in its tab.",
		},
	} {
		m, r, made := closeNewBoard(t, nil)
		m = keyed(m, closeKey, newKey)
		tt.change(r)
		m = strike(update(m, m.loadSessions()()), emptyKey, "Kiln")
		left := keyed(m, escKey)
		if said := below(t, left); said != tt.left || helpLine(left) != keysOfNone || len(*made)+len(r.closed) != 0 {
			t.Errorf("%s: after esc the board says %q with the keys %q, made %d and closed %q", name, said, helpLine(left), len(*made), r.closed)
		}
		if again := keyed(left, newKey); below(t, again) != "new project: seed list_" {
			t.Errorf("%s: P once more: %q", name, below(t, again))
		}
		on := keyed(m, openKey)
		if said := below(t, on); said != tt.projects || strings.Contains(helpLine(on), "checkpoint first") != strings.Contains(said, "s saves") || len(r.closed) != 0 {
			t.Errorf("%s: with a project the board says %q with the keys %q and closed %q", name, said, helpLine(on), r.closed)
		}
		// What the question named closes with the tab.
		if on = keyed(on, openKey); !slices.Equal(r.closed, []string{"c1"}) {
			t.Errorf("%s: enter closed %q, and the board says %q", name, r.closed, below(t, on))
		}
	}
}

// A project that could not be made leads back to the question, with the reason, and P goes on with what
// the user typed.
func TestCloseWithAProjectThatIsNotMade(t *testing.T) {
	full := errors.New("mkdir P-050 Kiln: no space left on device")
	m, r, made := closeNewBoard(t, func(New) (project.Project, string, error) { return project.Project{}, "", full })
	m.categories, m.category = []string{"career", "home"}, "home"
	m = keyed(strike(keyed(m, closeKey, newKey), stateKey, emptyKey, "Kiln"), openKey)
	want := "close the tab C1 of seed list? No project was made: mkdir P-050 Kiln: no space left on device. P tries again."
	if said := below(t, m); said != want || helpLine(m) != keysOfNone {
		t.Fatalf("the board says %q with the keys %q", said, helpLine(m))
	}
	if again := keyed(m, newKey); below(t, again) != "new project in career: Kiln_" {
		t.Errorf("P once more: %q", below(t, again))
	}
	if left := keyed(m, escKey); below(t, left) != "no project was made: "+full.Error() || !left.failed {
		t.Errorf("after esc the board says %q", below(t, left))
	}
	if len(*made) != 1 || len(r.closed) != 0 {
		t.Errorf("tried %d times and closed %q", len(*made), r.closed)
	}
	if m = keyed(m, openKey); !slices.Equal(r.closed, []string{"c1"}) {
		t.Errorf("enter closed %q, and the board says %q", r.closed, below(t, m))
	}

	// An empty title is no try, so the title is still asked for.
	m, _, made = closeNewBoard(t, nil)
	m = keyed(strike(keyed(m, closeKey, newKey), emptyKey), openKey)
	if said := below(t, m); said != "new project: _ a project needs a title" || len(*made) != 0 {
		t.Errorf("with an empty title the board says %q", said)
	}

	// A folder without the link has its command in the footer, and a question over that would hide it
	// and offer a second project.
	const command = `to link it, run this CLI command: proj record "P-050" --session s3`
	m, r, _ = closeNewBoard(t, func(New) (project.Project, string, error) {
		return project.Project{Name: "P-050 Kiln", Dir: "/w/P-050 Kiln"}, "P-050 Kiln is made, without its session: full\n" + command, full
	})
	m = keyed(m, closeKey, newKey, openKey)
	if said := below(t, m); !strings.HasSuffix(said, command) || m.input() != viewInput || !m.failed || len(r.closed) != 0 {
		t.Errorf("without the link the board says %q", said)
	}
}

// A session that left its tab meanwhile has none to ask about, and the footer says so along with what
// became of the project.
func TestCloseAfterTheSessionLeft(t *testing.T) {
	for name, change := range map[string]func(*rexTabs){
		"closed":          func(r *rexTabs) { delete(r.open, "s3") },
		"in another tab":  func(r *rexTabs) { r.change("c1", func(s *sessions.OpenSession) { s.Tab = "w-x" }) },
		"another session": func(r *rexTabs) { r.change("c1", func(s *sessions.OpenSession) { s.Claude = "s9" }) },
	} {
		m, r, _ := closeNewBoard(t, nil)
		m = keyed(m, closeKey, newKey)
		during, create := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		change(r)
		look := m.loadSessions()()
		gone := keyed(update(m, look), escKey)
		if said := below(t, gone); said != seedsAreOut || gone.input() != viewInput {
			t.Errorf("%s: after esc the board says %q", name, said)
		}
		gone = drained(update(during.(model), look), create)
		if said := below(t, gone); said != "P-050 seed list: linked. "+seedsAreOut || gone.input() != viewInput || len(r.closed) != 0 {
			t.Errorf("%s: with a project the board says %q and closed %q", name, said, r.closed)
		}
		m.opts.Create = func(New) (project.Project, string, error) { return project.Project{}, "", errors.New("full") }
		failed, refuse := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		gone = drained(update(failed.(model), look), refuse)
		if said := below(t, gone); said != "no project was made: full; "+seedsAreOut || gone.input() != viewInput || !gone.failed {
			t.Errorf("%s: without a project the board says %q", name, said)
		}
	}
}

// The question comes up over nothing that began while the project was made.
func TestTheCloseQuestionDoesNotInterrupt(t *testing.T) {
	for name, begin := range map[string]func(*model){
		"a search":         func(m *model) { m.finding = true },
		"the listing":      func(m *model) { m.helping = true },
		"another question": func(m *model) { m.aimed = aim{key: "x", fresh: true} },
		"the other view":   func(m *model) { m.view = projectsView },
		"another session":  func(m *model) { m.chosen = "s1" },
	} {
		for _, fails := range []bool{false, true} {
			m, r, _ := closeNewBoard(t, nil)
			if fails {
				m.opts.Create = func(New) (project.Project, string, error) { return project.Project{}, "", errors.New("full") }
			}
			next, create := keyed(m, closeKey, newKey).Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			m = next.(model)
			begin(&m)
			was := m.aimed
			m = drained(m, create)
			said := "P-050 seed list: linked."
			if fails {
				said = "no project was made: full"
			}
			if m.naming.key != "" || m.aimed != was || m.message != said || len(r.closed) != 0 {
				t.Errorf("%s, fails %v: the board asks %+v and says %q", name, fails, m.aimed, m.message)
			}
		}
	}
}

// Where P cannot make a project the question has no word of it, and P does what it does without the
// question: it says what stands in the way.
func TestCloseWhereNoProjectCanBeMade(t *testing.T) {
	const bare = "enter close the tab   esc leave it"
	m, r, _ := closeNewBoard(t, nil)
	r.open["c1"] = sessions.OpenSession{Pane: "c1", Claude: "", Label: "C1 - seed list", State: "idle", Tab: "w-c1"}
	delete(r.open, "s3")
	m = onTab(t, update(m, m.loadSessions()()), "C1")
	noID := keyed(m, closeKey)
	if said := below(t, noID); said != "close the tab C1 of seed list?" || helpLine(noID) != bare {
		t.Errorf("without an ID the board says %q with the keys %q", said, helpLine(noID))
	}
	if on := keyed(noID, newKey); on.input() != viewInput || !strings.Contains(below(t, on), "has no ID yet") {
		t.Errorf("without an ID P says %q", below(t, on))
	}
	m, _, _ = closeNewBoard(t, nil)
	m.opts.Create = nil
	none := keyed(m, closeKey)
	if said := below(t, none); said != "close the tab C1 of seed list?" || helpLine(none) != bare {
		t.Errorf("on a board that makes none the board says %q with the keys %q", said, helpLine(none))
	}
	// A session of a project has no such offer, and P leaves the question as ever.
	m, _, _ = closeNewBoard(t, nil)
	if on := keyed(onTab(t, m, "A1"), closeKey, newKey); on.input() != viewInput || !strings.Contains(below(t, on), "belongs to P-002 Bread already") {
		t.Errorf("for a session of a project P says %q", below(t, on))
	}
}

// Enter and esc are whole in every width that has room for the two, and the key between them goes first.
func TestTheCloseKeysOnANarrowTerminal(t *testing.T) {
	for _, width := range []int{170, 80, 56, 55, 54, 40, 34} {
		m, _, _ := closeNewBoard(t, nil)
		m = keyed(update(m, tea.WindowSizeMsg{Width: width, Height: 24}), closeKey)
		one := keyed(strike(keyed(m, newKey), emptyKey, "Kiln"), openKey)
		for on, all := range map[*model]string{&m: keysOfNone, &one: keysOfOne} {
			want := all
			if len(all) > width {
				want = "enter close the tab   esc leave it"
			}
			said := below(t, *on)
			if helpLine(*on) != want || !strings.HasPrefix(said, "close the tab C1 of ") {
				t.Errorf("at %d columns the board says %q with the keys %q, want %q", width, said, helpLine(*on), want)
			}
			if width >= 40 && !strings.HasSuffix(said, "one first.") {
				t.Errorf("at %d columns the offer is cut: %q", width, said)
			}
		}
	}
}

// A load of the projects that began before the new one was made does not take it off the board, and the
// question stays one of a session of a project.
func TestTheCloseQuestionKnowsTheNewProject(t *testing.T) {
	m, r, _ := closeNewBoard(t, nil)
	before := projectsMsg{projects: slices.Clone(m.all), edits: m.edits}
	m = keyed(strike(keyed(m, closeKey, newKey), emptyKey, "Kiln"), openKey)
	m = update(m, before)
	m = update(m, m.loadSessions()())
	if said := below(t, m); said != asksKiln || helpLine(m) != keysOfOne {
		t.Errorf("after a load the board says %q with the keys %q", said, helpLine(m))
	}
	if m = keyed(m, saveKey); !slices.Equal(r.closed, []string{"c1"}) {
		t.Errorf("s closed %q, and the board says %q", r.closed, below(t, m))
	}
}

// Another board can link the session to a project while the title is up. Nothing is made then, and the
// question comes back for a session of that project.
func TestCloseWithASessionThatGotAProject(t *testing.T) {
	for _, key := range []string{escKey, openKey} {
		m, r, made := closeNewBoard(t, nil)
		m = keyed(m, closeKey, newKey)
		m.place(append(slices.Clone(m.all), project.Project{Name: "P-060 Seeds", Dir: "/w/P-060 Seeds", Session: "s3", Status: project.Active}))
		m = keyed(m, key)
		if said := below(t, m); said != "close the tab C1 of P-060 Seeds? It has no checkpoint: s saves one first." || len(*made)+len(r.closed) != 0 {
			t.Errorf("%s: the board says %q, made %d and closed %q", key, said, len(*made), r.closed)
		}
	}
}

// Of a session that is open in two tabs, the question comes back for the tab that it was about.
func TestTheCloseQuestionKeepsToItsTab(t *testing.T) {
	m, r, _ := closeNewBoard(t, nil)
	m = keyed(strike(keyed(onTab(t, m, "C2"), closeKey, newKey), emptyKey, "Kiln"), openKey)
	if said := below(t, m); !strings.HasPrefix(said, "close the tab C2 of P-050 Kiln?") || helpLine(m) != keysOfOne {
		t.Errorf("the board says %q with the keys %q", said, helpLine(m))
	}
	if m = keyed(m, openKey); !slices.Equal(r.closed, []string{"b3"}) {
		t.Errorf("enter closed %q, and the board says %q", r.closed, ansi.Strip(m.message))
	}
	if open := slices.Sorted(maps.Keys(r.open)); !slices.Contains(open, "s3") {
		t.Errorf("open are %q", open)
	}
}

// The second tab of a session goes by another key once the first one closes or is cleared. A title
// that was asked for in it still makes the project of that session. Where another session is in the
// pane by then, nothing is made for it.
func TestANewProjectForATabWhoseKeyChanged(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(*rexTabs)
		makes  bool
	}{
		"the first tab closes": {func(r *rexTabs) {
			s := r.open["b3"]
			delete(r.open, "b3")
			r.open["s3"] = s
		}, true},
		"the first tab is cleared": {func(r *rexTabs) {
			first, s := r.open["s3"], r.open["b3"]
			first.Claude = "s9"
			delete(r.open, "b3")
			r.open["s3"], r.open["s9"] = s, first
		}, true},
		"another session is in the pane": {func(r *rexTabs) {
			first, s := r.open["s3"], r.open["b3"]
			first.Claude, s.Claude = "s9", "s9"
			delete(r.open, "s3")
			r.open["s9"], r.open["b3"] = first, s
		}, false},
	} {
		m, r, made := closeNewBoard(t, nil)
		m = press(onTab(t, m, "C2"), newKey)
		if m.input() != namingInput {
			t.Fatalf("%s: the board asks for no title: %q", name, m.message)
		}
		tt.change(r)
		m = update(m, m.loadSessions()())
		next, create := m.create()
		if create != nil {
			next = update(next, create())
		}
		if linked := len(*made) == 1 && (*made)[0].Session == "s3"; linked != tt.makes || !tt.makes && len(*made) > 0 {
			t.Errorf("%s: made %+v, and the board says %q", name, *made, next.message)
		}
	}
}
