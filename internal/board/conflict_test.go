package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
)

// A project whose README.md gets a git conflict in its frontmatter keeps its card where it is, with
// the reason on it and in the footer. A key that would write its status or its rank says what to do
// and changes no byte of the note. A board that comes up later has the card too, and the reason goes
// once the conflict is resolved.
func TestAProjectWithAConflictKeepsItsPlace(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 one": "waiting", "P-002 two": "backlog", "P-003 three": "backlog"}, Options{})
	m = onProjects(m)
	readme := filepath.Join(root, "P-003 three", "README.md")
	unmerged := "---\n<<<<<<< HEAD\nstatus: backlog\n=======\nstatus: done\n>>>>>>> theirs\n---\n"
	if err := os.WriteFile(readme, []byte(unmerged), 0o644); err != nil {
		t.Fatal(err)
	}
	says := func(m model, column int) {
		t.Helper()
		at := -1
		for i, p := range m.cards[column] {
			if p.Name == "P-003 three" {
				at = i
			}
		}
		if at < 0 || m.failed {
			t.Fatalf("the cards are %v, and the message is %q", m.cards, m.message)
		}
		if footer := lastLines(m); !strings.Contains(footer, "P-003 three has a git conflict in its README.md: resolve it first") {
			t.Errorf("the footer is\n%s", footer)
		}
		if card := ansi.Strip(m.renderClosed(m.cards[column][at], 40, false)); !strings.Contains(card, "git conflict") {
			t.Errorf("the card is\n%s", card)
		}
	}
	m = update(m, m.loadProjects()())
	says(m, backlog)

	for range columns {
		if m.selected() == nil || m.selected().Name != "P-003 three" {
			m = press(m, rightKey)
		}
	}
	for _, key := range []string{moveRightKey, moveLeftKey, moveDownKey} {
		m = press(m, key)
		if !m.failed || !strings.Contains(m.message, "has a git conflict: resolve it first") {
			t.Errorf("after %s the message is %q, failed = %v", key, m.message, m.failed)
		}
		if now, err := os.ReadFile(readme); err != nil || string(now) != unmerged {
			t.Fatalf("%s changed the note to\n%s\n%v", key, now, err)
		}
		if names := m.cards[backlog]; len(names) != 2 || names[0].Name != "P-003 three" {
			t.Fatalf("after %s backlog has %v", key, names)
		}
	}

	later := newModel(Options{Load: func() ([]project.Project, error) { return project.Current(root) }})
	later = update(later, tea.WindowSizeMsg{Width: 130, Height: 30})
	says(onProjects(update(later, later.loadProjects()())), unsorted)

	other := filepath.Join(root, "P-002 two", "README.md")
	for _, step := range [][2]string{
		{unmerged, "2 projects have a git conflict in their README.md: resolve each first"},
		{"---\nstatus: backlog\n---\n", "P-003 three has a git conflict in its README.md: resolve it first"},
	} {
		text, want := step[0], step[1]
		if err := os.WriteFile(other, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if m = update(m, m.loadProjects()()); m.cloud != want || len(m.cards[backlog]) != 2 {
			t.Errorf("the footer says %q, want %q, and backlog has %v", m.cloud, want, m.cards[backlog])
		}
	}
	if err := os.WriteFile(readme, []byte("---\nstatus: done\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m = update(m, m.loadProjects()()); len(m.cards[done]) != 1 || m.cloud != "" {
		t.Errorf("once it is resolved, done has %v and the footer says %q", m.cards[done], m.cloud)
	}
}
