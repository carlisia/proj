package board

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// A key that moves the selection, and the board drawn after it, with 200 projects and 8 open sessions.
func BenchmarkKey(b *testing.B) {
	for name, up := range map[string]view{"projects": projectsView, "sessions": sessionsView} {
		b.Run(name, func(b *testing.B) {
			var all []project.Project
			look := sessionsMsg{sessions: map[string]sessions.OpenSession{}, did: map[string]claude.Activity{}}
			for i := range 200 {
				id := fmt.Sprint("s", i)
				all = append(all, project.Project{
					Name: fmt.Sprintf("P-%03d Some project with a title", i+1), Dir: fmt.Sprintf("/w/work/P-%03d", i+1),
					Category: "work", Status: []string{"active", "backlog", "waiting"}[i%3], Rank: float64(i), Session: id,
				})
				if i < 8 {
					look.sessions[id] = sessions.OpenSession{Pane: id, Tab: id, Claude: id, Label: fmt.Sprintf("A%d - tab", i), State: "done", Since: time.Now()}
					look.did[id] = claude.Activity{Text: "The tests pass now.", Said: []string{"The **tests** pass now."}, Dir: "/code/app", Branch: "main"}
				}
			}
			m := newModel(Options{
				SeenFile: filepath.Join(b.TempDir(), "seen.json"),
				Load:     func() ([]project.Project, error) { return all, nil },
				Sessions: func() (map[string]sessions.OpenSession, error) { return look.sessions, nil },
			})
			m = update(update(update(m, tea.WindowSizeMsg{Width: 180, Height: 50}), m.loadProjects()()), look)
			m.show(up)
			var board tea.Model = inMargins{model: m}
			keys := []tea.KeyPressMsg{{Code: tea.KeyDown}, {Code: tea.KeyDown}, {Code: tea.KeyUp}, {Code: tea.KeyUp}}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				board, _ = board.Update(keys[i%len(keys)])
				_ = board.View()
			}
		})
	}
}
