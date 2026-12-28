package board

import tea "charm.land/bubbletea/v2"

// The keys of the board. A key has one name, on a line of its own, and an entry of its own
// in the help line of each view that names it. What a key does is in the file of the area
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

	tabKey     = "tab"          // the next filter of the projects, or group of the list
	backTabKey = shift + tabKey // the one before

	categoryKey = "s" // shows the projects of the next category
	moveToKey   = "m" // moves the selected project to another category, which it asks for
	inactiveKey = "x" // makes the selected project inactive, once the user has said yes

	openKey     = "enter"     // opens the session of what is selected
	freshKey    = "F"         // starts a new session of the project, from its checkpoint
	findKey     = "/"         // starts a search
	needsYouKey = "n"         // selects the next session that waits for the user
	clearKey    = "c"         // clears what the selected session waits for
	viewKey     = "p"         // goes from one view to the other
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
	shift + "f":        freshKey,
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

// projectsKeys is the projects' help line. The highest rank goes first where there is no
// room.
var projectsKeys = []shortcut{
	{leftKey + downKey + upKey + rightKey + " " + firstKey + lastKey, "select", 4},
	{moveLeftKey + moveDownKey + moveUpKey + moveRightKey, "move", 5},
	{openKey, "open", 0},
	{freshKey, "fresh", 6},
	{findKey, "find", 2},
	{needsYouKey, "needs you", 1},
	{categoryKey, "category", 2},
	{moveToKey, "move to", 5},
	{inactiveKey, "inactive", 6},
	{tabKey, "filter", 3},
	{viewKey, "sessions", 2},
	{quitKey, "quit", lastRank},
}

// listKeys is the help line of the list of sessions.
var listKeys = []shortcut{
	{downKey + upKey + " " + firstKey + lastKey, "select", 4},
	{openKey, "open", 0},
	{freshKey, "fresh", 6},
	{findKey, "find", 2},
	{needsYouKey, "needs you", 1},
	{tabKey, "group", 3},
	{viewKey, "projects", 2},
	{quitKey, "quit", lastRank},
}

// rightKeys are the keys of the view itself, which the help line sets apart from those of
// the selection: at the right edge of the board. They come last in the line of each view.
var rightKeys = []string{tabKey, viewKey, quitKey}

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
	categoryKey: {Code: rune(categoryKey[0]), Text: categoryKey},
	moveToKey:   {Code: rune(moveToKey[0]), Text: moveToKey},
	inactiveKey: {Code: rune(inactiveKey[0]), Text: inactiveKey},
}

// press takes a key on the board, as the terminal tells of it. The area that owns the view
// that is up has it first, by its name, and a key that means the same in both views is done
// here.
func (m model) press(key string) (model, tea.Cmd) {
	m.report("", nil)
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
