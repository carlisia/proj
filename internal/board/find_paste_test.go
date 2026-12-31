package board

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Text from a table that a terminal drew is found by its words, in both views and wherever its
// lines are. Any other character is part of what is looked for.
func TestAPasteFromADrawnTable(t *testing.T) {
	list, _ := listBoard(t)
	projects := onProjects(list)
	naming, _ := newProjects(t, nil)
	naming = strike(onTab(t, naming, "A1"), newKey, emptyKey)
	for pasted, want := range map[string]string{
		"\u2502 garden shed":                       "garden shed",
		"garden shed \u2502":                       "garden shed",
		"\u2502garden\u2502shed\u2502":             "garden shed",
		"\u2502 garden   \u2502   shed \u2502\r\n": "garden shed",
		"\u250c\u2500\u2500\u2510\n\u2551 garden shed \u2551\n\u2514\u2500\u2500\u257f": "garden shed",
		"\u2502 P-001 \u2502":     "P-001",
		"\u2502\u2500":            "",
		"| recipe - book? \u2580": "| recipe - book? \u2580",
	} {
		for name, m := range map[string]model{"list": list, "projects": projects} {
			got := update(press(m, findKey), tea.PasteMsg{Content: pasted})
			if got.query != want {
				t.Errorf("%s: %q pastes %q, want %q", name, pasted, got.query, want)
			}
			if p := got.selected(); strings.HasPrefix(want, "garden") || want == "P-001" {
				if p == nil || p.Name != "P-001 Garden shed" {
					t.Errorf("%s: %q finds %+v", name, pasted, p)
				}
			}
		}
		if got := update(naming, tea.PasteMsg{Content: pasted}); got.naming.title != want {
			t.Errorf("a new project: %q pastes %+v, want %q", pasted, got.naming, want)
		}
	}
	for pasted, want := range map[string]string{"\u2502 book": "recipe book", "s\u2502": "recipes", "\u2502": "recipe"} {
		if got := update(typed(press(list, findKey), "recipe"), tea.PasteMsg{Content: pasted}); got.query != want {
			t.Errorf("after a word, %q makes %q, want %q", pasted, got.query, want)
		}
	}
	if got := typed(press(list, findKey), "\u2502 recipe"); got.query != "\u2502 recipe" {
		t.Errorf("typed by hand, the query is %q", got.query)
	}
}
