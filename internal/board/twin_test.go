package board

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// twinBoard returns a board of two projects and three sessions, with the list up: one session
// of a project that is open in two tabs, one of no project that is as well, and one that is
// open once. The second tabs are B2 and C2. The board adds what it opens to opened.
func twinBoard(t *testing.T, opened *[]project.Project) model {
	t.Helper()
	sessions := func() (map[string]sessions.OpenSession, error) {
		return map[string]sessions.OpenSession{
			"s1": {Pane: "b1", Claude: "s1", Label: "B1 - P-001 Garden shed", State: "idle"},
			"b2": {Pane: "b2", Claude: "s1", Label: "B2 - claude", State: "idle"},
			"s2": {Pane: "a1", Claude: "s2", Label: "A1 - P-002 Bread", State: "idle"},
			"s3": {Pane: "c1", Claude: "s3", Label: "C1 - seed list", State: "idle"},
			"b3": {Pane: "b3", Claude: "s3", Label: "C2 - seeds again", State: "idle"},
		}, nil
	}
	m, _ := newBoard(t, map[string]string{"P-001 Garden shed": "active", "P-002 Bread": "active"}, Options{
		Sessions: sessions,
		Activity: func(session string) claude.Activity {
			return map[string]claude.Activity{
				"s1": {
					Model: "Fable 5.2", Dir: "/code/lumber", Branch: "main", Text: "The posts are in.",
					Goal: "Goal: We're building the shed.", Next: "Order the roof.", Said: []string{"The posts are in."},
				},
				"s3": {Model: "Haiku 5.5", Goal: "We count the seeds.", Text: "Forty so far.", Said: []string{"Forty so far."}},
			}[session]
		},
		Open: func(p project.Project, fresh bool) (string, error) {
			if *opened = append(*opened, p); fresh {
				(*opened)[len(*opened)-1].Name += ", fresh"
			}
			return "", nil
		},
	})
	for i, p := range m.all {
		m.all[i].Session = "s" + p.Name[4:5]
	}
	return update(m, m.loadSessions()())
}

// onTab selects the row of a tab in the list.
func onTab(t *testing.T, m model, tab string) model {
	t.Helper()
	m = press(m, "g")
	for range m.rows {
		if chosenTab(m) == tab {
			return m
		}
		m = press(m, "j")
	}
	t.Fatalf("no row of tab %s among %s", tab, tabs(m))
	return m
}

// A second tab on a session says about that session what the first one does: on its row the
// name of the project, and the folder and branch, and in its detail the model, the goal, the next
// step and the last message.
func TestSecondTabTellsOfItsSession(t *testing.T) {
	m := twinBoard(t, new([]project.Project))
	if got := tabs(m); got != "A1 B1 B2 C1 C2" {
		t.Errorf("rows %s", got)
	}
	rows := strings.Split(listText(m), "\n")
	for tab, want := range map[string][]string{
		"B1": {"Garden shed", "lumber/ @ main"},
		"B2": {"Garden shed", "lumber/ @ main"},
		"C1": {"seed list"},
		"C2": {"seeds again"},
	} {
		at := slices.IndexFunc(rows, func(row string) bool { return strings.HasSuffix(row, " "+tab) })
		for _, has := range want {
			if at < 0 || !strings.Contains(rows[at], has) {
				t.Errorf("the row of tab %s lacks %q:\n%s", tab, has, listText(m))
			}
		}
	}
	for tab, want := range map[string][]string{
		"B2": {"Garden shed", "P-001   B2   lumber/ @ main   fable 5.2", goalLabel + "      We're building the shed.", nextLabel + "      Order the roof.", saidHeading, "The posts are in."},
		"C2": {"seeds again", "C2   haiku 5.5", goalLabel + "      We count the seeds.", saidHeading, "Forty so far."},
	} {
		detail := strings.Join(detailText(onTab(t, m, tab)), "\n")
		for _, has := range want {
			if !strings.Contains(detail, has) {
				t.Errorf("the detail of tab %s lacks %q:\n%s", tab, has, detail)
			}
		}
	}
}

// A search by the number or the title of a project finds each tab of its session.
func TestSecondTabIsFoundByItsProject(t *testing.T) {
	for _, query := range []string{"shed", "001", "posts"} {
		m := typed(press(twinBoard(t, new([]project.Project)), findKey), query)
		if got := tabs(m); got != "B1 B2" {
			t.Errorf("%q finds the tabs %q", query, got)
		}
	}
}

// A key that opens a session switches to the tab of the row that it is pressed on, and one
// that starts a project fresh does so for the project of the session. A session of no project
// has no checkpoint to start from, in whichever tab it is.
func TestKeysOnASecondTab(t *testing.T) {
	var opened []project.Project
	m := withCheckpoints(twinBoard(t, &opened))
	shed := m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return p.Session == "s1" })]
	tap := func(tab, key string) model {
		next, cmd := onTab(t, m, tab).press(key)
		if opened = nil; cmd != nil {
			cmd()
		}
		return next
	}
	if tap("B1", openKey); len(opened) != 1 || opened[0].Dir != shed.Dir {
		t.Errorf("%s on the first tab opens %+v, want the project", openKey, opened)
	}
	if tap("B2", openKey); len(opened) != 1 || opened[0].Session != "b2" || opened[0].Dir != "" || opened[0].Name != shed.Name {
		t.Errorf("%s on the second tab opens %+v, want that tab, under the name of the project", openKey, opened)
	}
	if tap("B2", freshKey); len(opened) != 1 || opened[0].Dir != shed.Dir || opened[0].Name != shed.Name+", fresh" {
		t.Errorf("%s on the second tab opens %+v, want the project, fresh", freshKey, opened)
	}
	if next := tap("C2", freshKey); len(opened) != 0 || !next.failed && next.message == "" {
		t.Errorf("%s on a session of no project opens %+v and says %q", freshKey, opened, next.message)
	}
	for tab, offers := range map[string]bool{"B2": true, "C2": false} {
		if keys := strings.Join(detailText(onTab(t, m, tab)), "\n"); strings.Contains(keys, freshKey+" Fresh") != offers {
			t.Errorf("the detail of tab %s offers a fresh start: %v, want %v", tab, !offers, offers)
		}
	}
	// The project of the session has one card, and the way to the projects leads to it.
	cards := press(onTab(t, m, "B2"), viewKey)
	if p := cards.selected(); cards.view != projectsView || p == nil || p.Dir != shed.Dir {
		t.Errorf("from the second tab, %s selects %+v:\n%s", viewKey, p, ansi.Strip(cards.render()))
	}
}

// The board reads what Claude did in a session once a look, in however many tabs it is open.
func TestActivityIsReadOncePerSession(t *testing.T) {
	read := map[string]int{}
	var reading sync.Mutex
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {Claude: "s1"}, "b2": {Claude: "s1"}, "b3": {}}, nil
		},
		Activity: func(session string) claude.Activity {
			reading.Lock()
			defer reading.Unlock()
			read[session]++
			return claude.Activity{}
		},
	})
	if m.loadSessions()(); len(read) != 2 || read["s1"] != 1 || read["b3"] != 1 {
		t.Errorf("one look reads %v, want s1 and b3 once each", read)
	}
}

// What the transcript of a session says that it needs the user for is one thing, in however
// many tabs the session is open: the header, the terminal and the notices count it once, and
// clearing it on one row clears it on the other. What a tab waits for itself is its own.
func TestTwoTabsNeedYouOnce(t *testing.T) {
	question := claude.Activity{Text: "Paint it green?", Asks: true}
	commit := claude.Activity{Commit: claude.Commit{Title: "feat: Add the shed"}}
	both := claude.Activity{Text: question.Text, Asks: true, Commit: commit.Commit}
	idle, works := sessions.OpenSession{State: "idle"}, sessions.OpenSession{State: "working"}
	approval := sessions.OpenSession{State: "blocked", Kind: "permission", Message: "approve Bash: ls"}
	front := sessions.OpenSession{State: "idle", Active: true, Front: true}
	for name, tt := range map[string]struct {
		did           claude.Activity
		first, second sessions.OpenSession
		needs         int
		notices       []string
	}{
		"a question in plain text":              {question, idle, idle, 1, []string{"P-001 a needs you 1"}},
		"a commit to make":                      {commit, idle, idle, 1, []string{"P-001 a commit ready 1"}},
		"a commit to make and a question":       {both, idle, idle, 1, []string{"P-001 a commit ready 1"}},
		"a question, with the first in front":   {question, front, idle, 1, nil},
		"a question, with the second in front":  {question, idle, front, 1, nil},
		"an approval in each":                   {claude.Activity{}, approval, approval, 2, []string{"P-001 a needs you 2", "P-001 a needs you 2"}},
		"an approval in the first, a question":  {question, approval, idle, 2, []string{"P-001 a needs you 2", "P-001 a needs you 2"}},
		"an approval in the second, a question": {question, idle, approval, 2, []string{"P-001 a needs you 2", "P-001 a needs you 2"}},
		"a question while the first works":      {question, works, idle, 1, []string{"P-001 a needs you 1"}},
	} {
		t.Run(name, func(t *testing.T) {
			var notices []string
			first, second, did := works, works, claude.Activity{}
			m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
				Sessions: func() (map[string]sessions.OpenSession, error) {
					first.Claude, second.Claude = "s1", "s1"
					first.Label, second.Label = "B1 - a", "B2 - a"
					return map[string]sessions.OpenSession{"s1": first, "b2": second}, nil
				},
				Activity: func(string) claude.Activity { return did },
				Notify: func(n Notice) error {
					notices = append(notices, fmt.Sprintf("%s %s %d", n.Name, n.State, n.Count))
					return nil
				},
			})
			m.all[0].Session = "s1"
			m = update(m, m.loadSessions()())
			first, second, did = tt.first, tt.second, tt.did
			look := m.loadSessions()().(sessionsMsg)
			m.meet(look.sessions, look.did)
			if cmd := m.notify(); cmd != nil {
				msgs, several := cmd().(tea.BatchMsg)
				for _, give := range msgs {
					give()
				}
				if !several && len(notices) == 0 {
					t.Error("the notice is not given")
				}
			}
			if !slices.Equal(notices, tt.notices) {
				t.Errorf("notices %q, want %q", notices, tt.notices)
			}
			m = update(m, look)
			said := base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%d need you", tt.needs))
			if header := viewsText(m); !strings.Contains(header, fmt.Sprintf("SESSIONS 2  ! %d  ", tt.needs)) || !strings.Contains(m.statusReport(), said) {
				t.Errorf("the board does not count %d: %q, %q", tt.needs, header, m.statusReport())
			}
		})
	}
}

// Clearing the question of a session clears it in each of its tabs, and so does taking that
// back. An approval that another tab waits for stays.
func TestClearingGoesForEachTab(t *testing.T) {
	second := sessions.OpenSession{Claude: "s1", Label: "B2 - a", State: "idle"}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {Claude: "s1", Label: "B1 - a", State: "idle"}, "b2": second}, nil
		},
		Activity: func(string) claude.Activity { return claude.Activity{Text: "Paint it green?", Asks: true} },
	})
	m.all[0].Session = "s1"
	m = update(m, m.loadSessions()())
	for _, tab := range []string{"B1", "B2"} {
		cleared := press(onTab(t, m, tab), clearKey)
		if n := cleared.countOpen(needsYou); n != 0 {
			t.Errorf("cleared on %s, %d tabs still need you", tab, n)
		}
		if n := press(onTab(t, cleared, tab), clearKey).countOpen(needsYou); n != 2 {
			t.Errorf("taken back on %s, %d tabs need you, want both", tab, n)
		}
	}
	second.State, second.Kind, second.Message = "blocked", "permission", "approve Bash: ls"
	m = press(onTab(t, update(m, m.loadSessions()()), "B1"), clearKey)
	if m.looked["s1"].state.needsYou() || !m.looked["b2"].state.needsYou() {
		t.Errorf("the question is cleared: %v, and the approval of the other tab: %v", m.looked["s1"].cleared, m.looked["b2"].cleared)
	}
}

// A question that shows while the tab that asks it still counts as working gives one notice,
// and no second one once that session is idle too.
func TestOneNoticeWhenTheTabsRestInTurn(t *testing.T) {
	var got []string
	first, did := "working", claude.Activity{}
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Sessions: func() (map[string]sessions.OpenSession, error) {
			return map[string]sessions.OpenSession{"s1": {Claude: "s1", State: first}, "b2": {Claude: "s1", State: "idle"}}, nil
		},
		Activity: func(string) claude.Activity { return did },
		Notify:   func(n Notice) error { got = append(got, n.Name); return nil },
	})
	m.all[0].Session = "s1"
	look := func() {
		found := m.loadSessions()().(sessionsMsg)
		m.meet(found.sessions, found.did)
		if cmd := m.notify(); cmd != nil {
			cmd()
		}
	}
	look()
	did = claude.Activity{Text: "Paint it green?", Asks: true}
	look()
	if len(got) != 1 {
		t.Errorf("the question gave %d notices, want one", len(got))
	}
	first = "idle"
	if look(); len(got) != 1 {
		t.Errorf("once both tabs rest it gave %d notices, want one", len(got))
	}
}
