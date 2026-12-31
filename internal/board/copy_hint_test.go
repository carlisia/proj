package board

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/usage"
)

// copyHint is copyKey as the help line has it.
const copyHint = copyKey + " copy"

// hintBoard is the detail's world with a last message in each session, where every key that the help
// line can have is there: a board that closes tabs, reads messages, and has limits of two providers.
func hintBoard(t *testing.T) model {
	t.Helper()
	m := detailBoard(t)
	m.opts.CloseTab = func(sessions.OpenSession) (string, error) { return "", nil }
	m.opts.Unsaved = func(sessions.OpenSession, project.Project) (bool, error) { return false, nil }
	m.opts.Message = func(string) (string, error) { return "Built **it**.", nil }
	m.providers = []provider{{Provider: Provider{Name: "Claude"}}, {Provider: Provider{Name: "Codex"}}}
	look := detailLook()
	look.limits = []usage.Limits{weekOf("All models", 22), weekOf("All models", 8)}
	for id := range look.sessions {
		did := look.did[id]
		did.Said = []string{"Built it."}
		look.did[id] = did
	}
	return update(m, look)
}

// The help line has copyKey while the selected session has a last message to copy, and a click on
// it copies that.
func TestTheHelpLineOffersACopyOfTheMessage(t *testing.T) {
	m := update(hintBoard(t), tea.WindowSizeMsg{Width: 200, Height: 40})
	copied := ""
	m.opts.Copy = func(text string) error { copied = text; return nil }
	x, y := textAt(t, m, copyHint)
	m = through(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m = through(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}); copied != "Built **it**." {
		t.Errorf("a click on it copies %q, and the board says %q", copied, m.message)
	}
	if projects := onProjects(m); strings.Contains(projects.help(), copyHint) {
		t.Errorf("the projects offer a copy: %q", projects.help())
	}
	unread := m
	unread.opts.Message = nil
	silent := update(m, detailLook())
	for what, m := range map[string]model{"a board that reads no message": unread, "a session without one": detailOn(t, silent, "A1")} {
		if strings.Contains(m.help(), copyHint) {
			t.Errorf("%s offers a copy: %q", what, m.help())
		}
	}
}

// copyKey takes the room that the other keys leave: at no width, and on no session, does it hide one
// of them or move one.
func TestTheCopyTakesNoRoomOfAnotherKey(t *testing.T) {
	m := hintBoard(t)
	for width := len("q quit"); width <= 240; width++ {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 40})
		offers := 0
		for _, s := range m.rows {
			with := detailOn(t, m, s.tab)
			without := with
			without.opts.Message = nil
			hints := with.hints()
			others := slices.DeleteFunc(slices.Clone(hints), func(h hint) bool { return h.press == copyKey })
			if len(others) < len(hints) {
				offers++
			}
			if !slices.Equal(others, without.hints()) {
				t.Fatalf("%d columns, %s: %q, and without the copy %q", width, s.tab, with.help(), without.help())
			}
		}
		if width >= 200 && offers != len(m.rows) {
			t.Errorf("%d columns: %d of %d sessions offer a copy", width, offers, len(m.rows))
		}
	}
}
