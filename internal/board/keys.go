package board

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The keys of the board. A key has one name, on a line of its own, and an entry in leadKeys
// or in the help line of each view that names it. What it does is in the file of the area
// that owns the view that is up: listKey for the list of sessions, projectsKey for the
// projects, and press for a key that means the same in both.
const (
	// The keys that select: a card and a column of the projects, a row of the list.
	leftKey  = "h"
	downKey  = "j"
	upKey    = "k"
	rightKey = "l"
	firstKey = "g"
	lastKey  = "G"

	// The keys that move the selected card: to the column beside its own, or along its own.
	moveLeftKey  = "H"
	moveDownKey  = "J"
	moveUpKey    = "K"
	moveRightKey = "L"

	tabKey     = "tab"          // the next category of the projects, or group of the list
	backTabKey = shift + tabKey // the one before

	filterKey   = "f" // the next filter of the projects
	moveToKey   = "m" // moves the selected project to another category, which it asks for
	inactiveKey = "x" // makes the selected project inactive, once the user has said yes

	openKey     = "enter"     // opens the session of what is selected
	freshKey    = "R"         // starts a new session of the project, from its checkpoint
	findKey     = "/"         // starts a search
	needsYouKey = "n"         // selects the next session that waits for the user
	clearKey    = "c"         // clears what the selected session waits for
	viewKey     = "p"         // goes from one view to the other
	usageKey    = "u"         // shows the limits of the next provider
	quitKey     = "q"         // quits the board
	escKey      = "esc"       // quits the board too, and ends a search
	stopKey     = "ctrl+c"    // quits the board, in a search as well
	eraseKey    = "backspace" // takes the last letter off a search

	// The arrows, and the keys beside them. A search selects with the arrows, since a
	// letter there is part of what it looks for.
	leftArrow  = "left"
	downArrow  = "down"
	upArrow    = "up"
	rightArrow = "right"
	homeKey    = "home"
	endKey     = "end"

	// shift comes before the name of a key that the terminal reports as held with shift.
	shift = "shift+"
)

// keyNames has the name of each key that the terminal can tell of in another way: an arrow
// or a key beside the arrows that does what a letter does, and a capital letter that comes
// as shift with the small one.
var keyNames = map[string]string{
	leftArrow:          leftKey,
	downArrow:          downKey,
	upArrow:            upKey,
	rightArrow:         rightKey,
	homeKey:            firstKey,
	endKey:             lastKey,
	shift + firstKey:   lastKey,
	shift + leftKey:    moveLeftKey,
	shift + downKey:    moveDownKey,
	shift + upKey:      moveUpKey,
	shift + rightKey:   moveRightKey,
	shift + "r":        freshKey,
	shift + leftArrow:  moveLeftKey,
	shift + downArrow:  moveDownKey,
	shift + upArrow:    moveUpKey,
	shift + rightArrow: moveRightKey,
}

// keyName returns the name of a key as the terminal tells of it.
func keyName(told string) string {
	if name, known := keyNames[told]; known {
		return name
	}
	return told
}

type shortcut struct {
	press, does string
	rank        int
}

// lastRank is the rank of the key that stays when there is no room for any other.
const lastRank = -1

// The keys that select a card of the projects, and a row of the list.
const (
	cardKeys = leftKey + downKey + upKey + rightKey + " " + firstKey + lastKey
	rowKeys  = downKey + upKey + " " + firstKey + lastKey
)

// room is how many columns a key takes in the help line. rowKeys take as many as cardKeys, so
// that the keys after them are in the same columns in both views.
func (k shortcut) room() int {
	if k.press == rowKeys {
		k.press = cardKeys
	}
	return lipgloss.Width(k.press + " " + k.does)
}

// leadKeys are the first keys of the help line in both views, in the same columns. The highest
// rank goes first where there is no room, by the width of the board alone: a view that has
// more keys than the other loses those before any of these.
var leadKeys = []shortcut{
	{cardKeys, "select", 4},
	{openKey, "open", 0},
	{freshKey, "reset", 5},
	{findKey, "search", 2},
	{needsYouKey, "needs you", 1},
}

// besideKeys are the keys that leadKeys leave room for, whether they show or not, each with the
// longest name that it has in the two views. leadKeys of the rank here and above do so.
var besideKeys = []shortcut{
	{clearKey, "clear", 1},
	{tabKey, "category", 4},
	{viewKey, "sessions", 4},
	{quitKey, "quit", lastRank},
}

// projectsKeys is the projects' help line after leadKeys. The highest rank goes first where
// there is no room.
var projectsKeys = []shortcut{
	{filterKey, "filter", 4},
	{moveLeftKey + moveDownKey + moveUpKey + moveRightKey, "move", 5},
	{moveToKey, "move to", 5},
	{inactiveKey, "inactive", 6},
	{usageKey, "usage", 7},
	{tabKey, "category", 3},
	{viewKey, "sessions", 2},
	{quitKey, "quit", lastRank},
}

// listKeys is the help line of the list of sessions after leadKeys.
var listKeys = []shortcut{
	{usageKey, "usage", 4},
	{tabKey, "group", 3},
	{viewKey, "projects", 2},
	{quitKey, "quit", lastRank},
}

// rightKeys are the keys of the view itself, which the help line sets apart from those of
// the selection: at the right edge of the board. They come last in the line of each view.
var rightKeys = []string{usageKey, tabKey, viewKey, quitKey}

// findKeys is the help line while the user names a project.
var findKeys = []shortcut{
	{openKey, "open", 0},
	{"arrows", "select", 0},
	{escKey, "back to the board", 0},
}

// aimKeys is the help line while the board asks where a project goes.
var aimKeys = []shortcut{
	{openKey, "move it", 0},
	{moveToKey, "another category", 0},
	{escKey, "leave it", 0},
}

// inactiveKeys is the help line while the board asks whether to make a project inactive.
var inactiveKeys = []shortcut{
	{openKey, "make it inactive", 0},
	{escKey, "leave it", 0},
}

// moveKeys are the keys that move a card to a column beside its own. They are all that the
// help line names for a column whose cards the board keeps in order.
const moveKeys = moveLeftKey + moveRightKey

// taps has the key that a click on a hint presses. A hint that names several keys, such as
// the ones that select, is not in it: a click cannot tell which of them is meant.
var taps = map[string]tea.KeyPressMsg{
	openKey:     {Code: tea.KeyEnter},
	escKey:      {Code: tea.KeyEscape},
	tabKey:      {Code: tea.KeyTab},
	freshKey:    {Code: rune(freshKey[0]), Text: freshKey},
	findKey:     {Code: rune(findKey[0]), Text: findKey},
	needsYouKey: {Code: rune(needsYouKey[0]), Text: needsYouKey},
	quitKey:     {Code: rune(quitKey[0]), Text: quitKey},
	clearKey:    {Code: rune(clearKey[0]), Text: clearKey},
	viewKey:     {Code: rune(viewKey[0]), Text: viewKey},
	usageKey:    {Code: rune(usageKey[0]), Text: usageKey},
	filterKey:   {Code: rune(filterKey[0]), Text: filterKey},
	moveToKey:   {Code: rune(moveToKey[0]), Text: moveToKey},
	inactiveKey: {Code: rune(inactiveKey[0]), Text: inactiveKey},
}

// press takes a key on the board, as the terminal tells of it. The area that owns the view
// that is up has it first, by its name, and a key that means the same in both views is done
// here.
func (m model) press(key string) (model, tea.Cmd) {
	m.hush()
	key = keyName(key)
	if m.aimKey(key) || m.areaKey(key) {
		return m, nil
	}
	switch key {
	case quitKey, escKey, stopKey:
		return m, tea.Quit
	case findKey:
		m.finding, m.query = true, ""
	case needsYouKey:
		m.nextNeedsYou()
	case clearKey:
		m.clear()
	case viewKey:
		m.show(m.other())
	case usageKey:
		m.nextProvider()
	case openKey:
		return m.open(false)
	case freshKey:
		return m.open(true)
	}
	return m, nil
}

// areaKey hands a key, by its name, to the area that owns the view that is up, and reports
// whether that area took it.
func (m *model) areaKey(key string) bool {
	if m.view == sessionsView {
		return m.listKey(key)
	}
	return m.projectsKey(key)
}
