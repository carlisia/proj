package board

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// moveToKey says in the list why it does nothing there, as the other keys that move a card do.
func TestTheListSaysThatOnlyProjectsMove(t *testing.T) {
	m, _ := listBoard(t)
	for tab, want := range map[string]string{
		"B1": "only projects move, on their own view; p shows it",
		"A1": "only projects move; ask Claude in that session to run the CLI command \"proj record NUMBER\"",
	} {
		if on := press(onTab(t, m, tab), moveToKey); saysNow(on) != want || on.input() != viewInput {
			t.Errorf("on %s the board says %q", tab, saysNow(on))
		}
	}
}

// archiveKey says in the list why it does nothing there, in a workspace where it archives a
// project. In one without categories it does nothing on the projects either, and says nothing.
func TestTheListSaysThatOnlyProjectsCanBeArchived(t *testing.T) {
	m, _ := listBoard(t)
	if on := press(m, archiveKey); on.message != "" {
		t.Errorf("without categories the board says %q", on.message)
	}
	m.categories = []string{"", "work"}
	const want = "only projects can be archived, on their own view; p shows it"
	if on := press(m, archiveKey); saysNow(on) != want || on.input() != viewInput || chosenTab(on) != "B1" {
		t.Errorf("the board says %q, with %s selected", saysNow(on), chosenTab(on))
	}
}

// The keys of the detail say where that is on a board that is too narrow for it.
func TestTheKeysOfTheDetailOnANarrowBoard(t *testing.T) {
	const needs = "in the detail, which needs 120 columns"
	m, _ := listBoard(t)
	for _, key := range []string{moveUpKey, moveDownKey, idleKey} {
		narrow := press(update(m, tea.WindowSizeMsg{Width: 117, Height: 40}), key)
		if got := saysNow(narrow); !strings.Contains(got, needs) {
			t.Errorf("%s says %q", key, got)
		}
		wide := press(update(m, tea.WindowSizeMsg{Width: 118, Height: 40}), key)
		if got := saysNow(wide); wide.detailWidth() == 0 || strings.Contains(got, needs) {
			t.Errorf("beside the detail %s says %q", key, got)
		}
	}
}
