package board

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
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

// What one look cannot read stays on the board as it was, with the error, and the same card stays
// selected: a key that moves it means that one. A project whose folder is gone leaves the board, and one
// whose folder has its name in another letter case now is there once.
func TestAFailedLookKeepsTheCards(t *testing.T) {
	for what, hidden := range map[string]string{"a category": "work", "a README.md": "work/P-002 c/README.md"} {
		m, root := filedBoard(t, Options{}, "home/P-001 a", "home/P-005 e", "work/P-001 b", "work/P-002 c", "work/P-003 d", "work/P-004 e")
		m = press(onProjects(m), categoryKey)
		for m.card().Name != "P-002 c" {
			m = press(m, downKey)
		}
		if err := os.Chmod(filepath.Join(root, hidden), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, hidden), 0o755) })
		m = reload(m)
		if m.category != "work" || m.card() == nil || m.card().Name != "P-002 c" || cards(m) != "P-001 b, P-002 c, P-003 d, P-004 e" {
			t.Errorf("without %s, %q has %q with %v selected", what, m.category, cards(m), m.card())
			continue
		}
		// A category that stays closed says so beside the selection, which the footer goes on naming.
		said := strings.TrimSpace(strings.Split(lastLines(m), "\n")[1])
		if closed := hidden == "work"; closed && said != "P-002 c   session closed, enter resumes it   work cannot be read: permission denied" || m.failed == closed {
			t.Errorf("without %s the footer says %q, and failed is %v", what, said, m.failed)
		}
		m = press(m, moveRightKey)
		for _, p := range m.all {
			if p.Status != project.Active {
				t.Errorf("without %s, the key moved %s", what, p.FullName())
			}
		}
		for was, now := range map[string]string{"home/P-001 a": "home/x_P-001 a", "home/P-005 e": "home/P-005 E"} {
			if err := os.Rename(filepath.Join(root, was), filepath.Join(root, now)); err != nil {
				t.Fatal(err)
			}
		}
		if m = press(reload(m), backCategoryKey); cards(m) != "P-005 E" {
			t.Errorf("without %s, home has %q", what, cards(m))
		}
		if err := os.Chmod(filepath.Join(root, hidden), 0o755); err != nil {
			t.Fatal(err)
		}
		if m = press(reload(m), categoryKey); m.failed || m.card().Name != "P-002 c" || cards(m) != "P-001 b, P-002 c, P-003 d, P-004 e" {
			t.Errorf("with %s again, failed is %v, and work has %q with %v selected", what, m.failed, cards(m), m.card())
		}
	}
}

// Two categories that cannot be read have one line, and an error beside them is still shown as one.
func TestCategoriesThatCannotBeRead(t *testing.T) {
	m, root := filedBoard(t, Options{}, "home/P-001 a", "side/P-001 b", "work/P-001 c")
	shut := func(mode os.FileMode, names ...string) {
		t.Helper()
		for _, name := range names {
			if err := os.Chmod(filepath.Join(root, name), mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() { shut(0o755, "home", "work") })
	shut(0, "home", "work")
	if m = reload(m); m.failed || m.cloud != "2 categories cannot be read" {
		t.Errorf("failed = %v, message = %q beside %q", m.failed, m.message, m.cloud)
	}
	shut(0o755, "work")
	shut(0, "side/P-001 b/README.md")
	if m = reload(m); !m.failed || !strings.Contains(m.message, "README.md") || m.cloud != "home cannot be read: permission denied" {
		t.Errorf("failed = %v, message = %q beside %q", m.failed, m.message, m.cloud)
	}
	shut(0o755, "home")
	shut(0o644, "side/P-001 b/README.md")
	if m = reload(m); m.failed || m.message != "" || m.cloud != "" {
		t.Errorf("once all can be read: failed = %v, message = %q beside %q", m.failed, m.message, m.cloud)
	}
}

// A project that goes to another category while its README.md is off the disk stays in its column.
func TestAMoveOfAProjectInICloud(t *testing.T) {
	m, _ := filedBoard(t, Options{}, "home/P-001 a", "work/P-001 b")
	was := project.Cloud
	project.WaitForCloud(false)
	t.Cleanup(func() {
		project.Cloud = was
		project.WaitForCloud(true)
	})
	// The download can go on after the test, so what it calls does not read project.Cloud.
	missing := func(file string) bool { return strings.HasSuffix(filepath.Dir(file), " a") }
	project.Cloud.Missing = missing
	project.Cloud.Ask = func(ctx context.Context, _ string) error { return errors.New("no network") }
	project.Cloud.Read = func(file string) ([]byte, error) {
		if missing(file) {
			return nil, errors.New("no network")
		}
		return os.ReadFile(file)
	}
	m = press(reload(onProjects(m)), moveToKey, openKey, categoryKey)
	for _, when := range []string{"after the move", "at the next look"} {
		if len(m.cards[active]) != 2 || len(m.cards[unsorted]) != 0 {
			t.Errorf("%s, active has %d cards and unsorted %d: %q", when, len(m.cards[active]), len(m.cards[unsorted]), m.message)
		}
		m = reload(m)
	}
}

// The error of a category that is a link has where the link leads, which is text as it is in the folder.
func TestAClosedCategoryIsSaidInPlainText(t *testing.T) {
	m, root := filedBoard(t, Options{}, "home/P-001 a")
	if err := os.Symlink("/gone/\x1b[31m\u202ework", filepath.Join(root, "work")); err != nil {
		t.Fatal(err)
	}
	m = reload(m)
	if !strings.HasPrefix(m.cloud, "work cannot be read: ") || m.cloud != text.Shown(m.cloud) {
		t.Errorf("the footer says %q", m.cloud)
	}
}
