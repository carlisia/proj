package board

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

// twinBoard returns a board of two projects and three sessions, with the list up: one session
// of a project that is open in two tabs, one of no project that is as well, and one that is
// open once. The second tabs are B2 and C2. The board adds what it opens to opened.
func twinBoard(t *testing.T, opened *[]project.Project) model {
	t.Helper()
	panes := func() (map[string]rex.Pane, error) {
		return map[string]rex.Pane{
			"s1": {ID: "b1", Claude: "s1", Label: "B1 - P-001 Garden shed", State: "idle"},
			"b2": {ID: "b2", Claude: "s1", Label: "B2 - claude", State: "idle"},
			"s2": {ID: "a1", Claude: "s2", Label: "A1 - P-002 Bread", State: "idle"},
			"s3": {ID: "c1", Claude: "s3", Label: "C1 - seed list", State: "idle"},
			"b3": {ID: "b3", Claude: "s3", Label: "C2 - seeds again", State: "idle"},
		}, nil
	}
	m, _ := newBoard(t, map[string]string{"P-001 Garden shed": "active", "P-002 Bread": "active"}, Options{
		Panes: panes,
		Activity: func(session string) claude.Activity {
			return map[string]claude.Activity{
				"s1": {
					Model: "Fable 5.2", Dir: "/code/lumber", Branch: "main", Text: "The posts are in.",
					About: "Goal: We're building the shed.", Next: "Order the roof.", Said: []string{"The posts are in."},
				},
				"s3": {Model: "Haiku 5.5", About: "We count the seeds.", Text: "Forty so far.", Said: []string{"Forty so far."}},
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
	return update(m, m.loadPanes()())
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

// A second tab on a session tells of that session what the first one does: on its row the
// name of the project, the model, and the folder and branch, and in its detail the goal, the
// next step and the last message.
func TestSecondTabTellsOfItsSession(t *testing.T) {
	m := twinBoard(t, new([]project.Project))
	if got := tabs(m); got != "A1 B1 B2 C1 C2" {
		t.Errorf("rows %s", got)
	}
	rows := strings.Split(listText(m), "\n")
	for tab, want := range map[string][]string{
		"B1": {"P-001 Garden shed", "lumber/ @ main", "fable 5.2"},
		"B2": {"P-001 Garden shed", "lumber/ @ main", "fable 5.2"},
		"C1": {"seed list", "haiku 5.5"},
		"C2": {"seeds again", "haiku 5.5"},
	} {
		at := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, " "+tab+" ") })
		for _, has := range want {
			if at < 0 || !strings.Contains(rows[at], has) {
				t.Errorf("the row of tab %s lacks %q:\n%s", tab, has, listText(m))
			}
		}
	}
	for tab, want := range map[string][]string{
		"B2": {"P-001 Garden shed", "tab B2   lumber/ @ main   fable 5.2", goalLabel + "  We're building the shed.", stepLabel + "  Order the roof.", saidHeading, "The posts are in."},
		"C2": {"seeds again", "tab C2   haiku 5.5", goalLabel + "  We count the seeds.", saidHeading, "Forty so far."},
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
	m := twinBoard(t, &opened)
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
		if keys := strings.Join(detailText(onTab(t, m, tab)), "\n"); strings.Contains(keys, freshKey+" fresh") != offers {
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
	m, _ := newBoard(t, map[string]string{"P-001 a": "active"}, Options{
		Panes: func() (map[string]rex.Pane, error) {
			return map[string]rex.Pane{"s1": {Claude: "s1"}, "b2": {Claude: "s1"}, "b3": {}}, nil
		},
		Activity: func(session string) claude.Activity { read[session]++; return claude.Activity{} },
	})
	if m.loadPanes()(); len(read) != 2 || read["s1"] != 1 || read["b3"] != 1 {
		t.Errorf("one look reads %v, want s1 and b3 once each", read)
	}
}
