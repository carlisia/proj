package board

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
)

// cloudBoard is a board over projects that a test can take to iCloud and bring back.
func cloudBoard(t *testing.T) (m model, look func(m model, why string, away ...string) model) {
	t.Helper()
	m, root := newBoard(t, map[string]string{"P-001 one": "backlog", "P-002 two": "backlog", "P-003 three": "waiting"}, Options{})
	look = func(m model, why string, away ...string) model {
		projects, err := project.Current(root)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range projects {
			for _, name := range away {
				if p.Name == name {
					projects[i] = project.Project{Name: p.Name, Dir: p.Dir, Rank: p.Rank, Away: project.InCloud{Name: name, Why: why}}
				}
			}
		}
		return update(m, projectsMsg{projects: projects, edits: m.edits})
	}
	return onProjects(m), look
}

// lastLines is the footer as text.
func lastLines(m model) string {
	return ansi.Strip(m.footer(m.name(*m.selected())))
}

// A project whose README.md goes to iCloud keeps its card where it is, and the board says so in one
// calm line. The line goes once the README.md is back, and what that says by then shows.
func TestAProjectInICloudKeepsItsPlace(t *testing.T) {
	m, look := cloudBoard(t)
	quiet := lastLines(m)
	m = look(m, "", "P-003 three")
	if len(m.cards[waiting]) != 1 || len(m.cards[unsorted]) != 0 || m.failed || m.message != "" {
		t.Errorf("waiting has %v, unsorted %v; the message is %q", m.cards[waiting], m.cards[unsorted], m.message)
	}
	if footer := lastLines(m); !strings.Contains(footer, "P-003 three is still in iCloud") || strings.Contains(footer, "online") {
		t.Errorf("the footer is\n%s", footer)
	}
	if card := ansi.Strip(m.renderClosed(m.cards[waiting][0], 40, false)); !strings.Contains(card, "in iCloud") {
		t.Errorf("the card is\n%s", card)
	}
	if screen := ansi.Strip(m.render()); strings.Contains(screen, "README.md") {
		t.Errorf("the board is\n%s", screen)
	}
	m = look(m, "", "P-001 one", "P-003 three")
	if footer := lastLines(m); !strings.Contains(footer, "2 projects are still in iCloud") {
		t.Errorf("the footer is\n%s", footer)
	}
	if m = look(m, ""); lastLines(m) != quiet || m.cards[waiting][0].Away != nil {
		t.Errorf("once all is here, the footer is\n%s", lastLines(m))
	}
}

// A board that comes up while a README.md is away has the project by its name, and puts it in its
// column by itself.
func TestAProjectThatWasNeverRead(t *testing.T) {
	m, look := cloudBoard(t)
	m.all, m.cards, m.loaded = nil, make([][]project.Project, len(columns)), false
	m = look(m, "", "P-003 three")
	if len(m.cards[unsorted]) != 1 || m.cards[unsorted][0].Name != "P-003 three" {
		t.Errorf("unsorted has %v", m.cards[unsorted])
	}
	if m = look(m, ""); len(m.cards[unsorted]) != 0 || len(m.cards[waiting]) != 1 {
		t.Errorf("unsorted has %v, waiting %v", m.cards[unsorted], m.cards[waiting])
	}
}

// Without a network the line says that nothing comes, and is still no error.
func TestADownloadThatFailsOnTheBoard(t *testing.T) {
	m, look := cloudBoard(t)
	m = look(m, "its README.md did not arrive in 15s", "P-001 one", "P-002 two", "P-003 three")
	if footer := lastLines(m); m.failed || !strings.Contains(footer, "3 projects are still in iCloud; no download yet, is this Mac online?") {
		t.Errorf("failed = %v, the footer is\n%s", m.failed, footer)
	}
}

// A project that iCloud does not have keeps its place in the same way. Its card and the footer do not say
// that it is in iCloud, and the footer says what to do once a download failed.
func TestAProjectOnAnotherCloudDrive(t *testing.T) {
	m, look := cloudBoard(t)
	quiet, column := lastLines(m), m.column
	elsewhere := func(why string, away ...string) {
		t.Helper()
		m = look(m, why, away...)
		projects := slices.Clone(m.all)
		for i, p := range projects {
			if in, is := errors.AsType[project.InCloud](p.Away); is {
				in.Elsewhere = p.Name != "P-001 one" // which stays in iCloud
				projects[i].Away = in
			}
		}
		m = update(m, projectsMsg{projects: projects, edits: m.edits})
		if screen := ansi.Strip(m.render()); m.failed || strings.Contains(screen, "still in iCloud") {
			t.Errorf("failed = %v, the board is\n%s", m.failed, screen)
		}
	}
	elsewhere("", "P-003 three")
	if footer := lastLines(m); !strings.Contains(footer, "P-003 three is still on your cloud drive") || strings.Contains(footer, "Finder") {
		t.Errorf("the footer is\n%s", footer)
	}
	if len(m.cards[waiting]) != 1 || len(m.cards[unsorted]) != 0 {
		t.Fatalf("waiting has %v, unsorted %v", m.cards[waiting], m.cards[unsorted])
	}
	if card := ansi.Strip(m.renderClosed(m.cards[waiting][0], 40, false)); !strings.Contains(card, "cloud drive") {
		t.Errorf("the card is\n%s", card)
	}
	m.column = waiting
	if note := ansi.Strip(m.withClosedNote("P-003 three", 100)); !strings.Contains(note, "still on your cloud drive") {
		t.Errorf("the note of the selected card is %q", note)
	}
	m.column = column
	elsewhere("macOS did not download its README.md", "P-003 three")
	if footer := lastLines(m); !strings.Contains(footer, "P-003 three is still on your cloud drive: open its README.md in Finder") {
		t.Errorf("the footer is\n%s", footer)
	}
	elsewhere("macOS did not download its README.md", "P-001 one", "P-003 three")
	if footer := lastLines(m); !strings.Contains(footer, "2 projects are still on your cloud drive: open each README.md in Finder") {
		t.Errorf("the footer is\n%s", footer)
	}
	if m = look(m, ""); lastLines(m) != quiet || m.cards[waiting][0].Away != nil {
		t.Errorf("once all is here, the footer is\n%s", lastLines(m))
	}
}

// The line shows on the list of sessions too, whose footer has no such line at other times, and the
// board fits the terminal.
func TestTheLineOfICloudBesideTheDetail(t *testing.T) {
	m, _ := listBoard(t)
	m = update(m, tea.WindowSizeMsg{Width: 150, Height: 40})
	if m.view != sessionsView || m.footerHeight() != quietFooter {
		t.Fatalf("view %v with a footer of %d lines", m.view, m.footerHeight())
	}
	projects := append([]project.Project{{Name: "P-099 away", Dir: "/w/P-099 away", Away: project.InCloud{Name: "P-099 away"}}}, m.all...)
	m = update(m, projectsMsg{projects: projects, categories: m.categories, edits: m.edits})
	screen := ansi.Strip(m.render())
	if lines := strings.Split(screen, "\n"); len(lines) != 40 || !strings.Contains(screen, "P-099 away is still in iCloud") {
		t.Errorf("%d lines:\n%s", len(lines), screen)
	}
}

// A folder whose list is off the disk is in that line too, whichever drive has it, and any other error
// stays one.
func TestAFolderInICloudBesideAnotherError(t *testing.T) {
	m, _ := cloudBoard(t)
	folder := project.InCloud{Name: filepath.Join("/w", "work"), Folder: true}
	m = update(m, projectsMsg{projects: m.all, edits: m.edits, err: errors.Join(nil, errors.Join(folder))})
	if m.failed || !strings.Contains(lastLines(m), "work is still on your cloud drive: open that folder in Finder") {
		t.Errorf("failed = %v, the footer is\n%s", m.failed, lastLines(m))
	}
	broken := errors.New("open /w/P-009: permission denied")
	m = update(m, projectsMsg{projects: m.all, edits: m.edits, err: errors.Join(folder, broken)})
	if !m.failed || m.message != broken.Error() {
		t.Errorf("failed = %v, message = %q", m.failed, m.message)
	}
}
