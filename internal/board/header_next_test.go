package board

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A click on the key under the name of the provider that is up goes to the next one, as the key does.
// Another provider that warns has its name there, and a click on that goes to it, however many others
// come before it.
func TestAClickOnTheNextProvider(t *testing.T) {
	at := func(m model, text string) (x, y int) {
		t.Helper()
		for y, line := range strings.Split(ansi.Strip(m.header()), "\n") {
			if before, _, found := strings.Cut(line, text); found {
				return ansi.StringWidth(before) + 1, y
			}
		}
		t.Fatalf("the header has no %q:\n%s", text, ansi.Strip(m.header()))
		return 0, 0
	}
	for _, v := range []view{sessionsView, projectsView} {
		m := providersBoard(t, "Claude Codex", weekOf("Week", 20), weekOf("Week", 30))
		if v == projectsView {
			m = onProjects(m)
		}
		x, y := at(m, nextHint)
		if m = clickedAt(m, x, y); m.provider().Name != "Codex" {
			t.Errorf("view %d: a click on %q leaves %s up", v, nextHint, m.provider().Name)
		}
		if on := clickedAt(m, x-3, y); on.provider().Name != "Codex" || on.render() != m.render() {
			t.Errorf("view %d: a click before the key goes to %s", v, on.provider().Name)
		}
		m = tell(m, weekOf("Week", 99), weekOf("Week", 30))
		x, y = at(m, warnMark+"Claude")
		if on := clickedAt(m, x-3, y); on.provider().Name != "Codex" {
			t.Errorf("view %d: a click before the provider that warns goes to %s", v, on.provider().Name)
		}
		if on := clickedAt(m, x, y); on.provider().Name != "Claude" || on.shown != "Claude" {
			t.Errorf("view %d: a click on the provider that warns goes to %s", v, on.provider().Name)
		}
		// A terminal that is too low for a header has nothing there to click.
		for _, height := range []int{minHeight - 1, minChipsHeight - 1, 1} {
			low := update(m, tea.WindowSizeMsg{Width: 160, Height: height})
			if on := clickedAt(low, x, 0); on.provider().Name != "Codex" {
				t.Errorf("view %d, %d rows: a click goes to %s", v, height, on.provider().Name)
			}
		}
	}
	// With Amp up, Grok warns and so does Claude: the name is Grok's, with a count after it, and Codex
	// is between the two in the order of usageKey.
	m := providersBoard(t, "Amp Claude Codex Grok", weekOf("Week", 20), weekOf("Week", 45), weekOf("Week", 30), weekOf("Week", 99))
	for _, text := range []string{warnMark + "Grok", moreProviders(1)} {
		x, y := at(m, text)
		if on := clickedAt(m, x, y); on.provider().Name != "Grok" {
			t.Errorf("a click on %q goes to %s:\n%s", text, on.provider().Name, ansi.Strip(m.header()))
		}
	}
}
