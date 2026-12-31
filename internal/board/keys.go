package board

import (
	"cmp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The keys of the board. A key has one name, on a line of its own, an entry in leadKeys or in
// the help line of each view that names it, and a line in explained, which the listing of the
// keys is drawn from. What it does is in the file of the area that owns the view that is up:
// listKey for the list of sessions, projectsKey for the projects, and press for a key that
// means the same in both.
const (
	// The keys that select: a card and a column of the projects, a row of the list.
	leftKey  = "h"
	downKey  = "j"
	upKey    = "k"
	rightKey = "l"
	firstKey = "g"
	lastKey  = "G"

	// The keys that move the selected card: to the column beside its own, or along its own. In the
	// list of sessions, which has no cards, the last two scroll the last message of the session.
	moveLeftKey  = "H"
	moveDownKey  = "J"
	moveUpKey    = "K"
	moveRightKey = "L"

	idleKey = "w" // shows the idle workers of the sessions in the detail, or takes them away
	copyKey = "y" // copies the last message of the selected session, all of it

	stateKey     = "tab"            // the next filter of the projects, or group of the list
	backStateKey = shift + stateKey // the one before

	categoryKey     = "f" // the next category of the projects
	backCategoryKey = "F" // the one before

	moveToKey   = "m" // moves the selected project to another category, which it asks for
	inactiveKey = "x" // makes the selected project inactive, once the user has said yes

	closeKey = "d" // closes the tab of the selected session, once the user has said yes
	saveKey  = "s" // has the session save a checkpoint before its tab closes, while closeKey asks

	openKey     = "enter"     // opens the session of what is selected
	freshKey    = "R"         // starts the project fresh, once the user has said yes to losing what is not in a checkpoint
	findKey     = "/"         // starts a search
	needsYouKey = "n"         // selects the next session that waits for the user
	clearKey    = "c"         // clears what the selected session waits for, or marks it as read or unread
	viewKey     = "p"         // goes from one view to the other
	newKey      = "P"         // makes a project from a session of no project, once the user gave it a title
	usageKey    = "u"         // shows the limits of the next provider
	quitKey     = "q"         // quits the board
	helpKey     = "?"         // puts the listing of the keys over the board, and takes it away
	escKey      = "esc"       // hides a floating board, ends a search
	stopKey     = "ctrl+c"    // quits the board, in a search as well
	eraseKey    = "backspace" // takes the last letter off a search or a title
	emptyKey    = "ctrl+u"    // takes all of a title off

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

// keyNames has the name of each key that the terminal can report in another way: an arrow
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
	shift + "p":        newKey,
	shift + "f":        backCategoryKey,
	shift + findKey:    helpKey,
	shift + leftArrow:  moveLeftKey,
	shift + downArrow:  moveDownKey,
	shift + upArrow:    moveUpKey,
	shift + rightArrow: moveRightKey,
}

// keyName returns the name of a key as the terminal reports it.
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

// markRank is above the rank of every key of projectsKeys and listKeys, and closeRank above that:
// where there is no room, copyKey goes before any other key, and closeKey before the rest.
const (
	markRank  = 8
	closeRank = 9
	copyRank  = 10
)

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
	{freshKey, "fresh", 5},
	{findKey, "search", 2},
	{needsYouKey, "needs you", 1},
}

// besideKeys are the keys that leadKeys leave room for, whether they show or not, each with the
// longest name that it has in the two views. leadKeys of the rank here and above do so. So
// openKey goes before helpKey, whose listing has the keys that there is no room for.
var besideKeys = []shortcut{
	{clearKey, "clear", 1},
	{stateKey, "filter", 4},
	{viewKey, "sessions", 4},
	{quitKey, "quit", lastRank},
	{helpKey, "keys", 0},
}

// projectsKeys is the projects' help line after leadKeys. The highest rank goes first where
// there is no room.
var projectsKeys = []shortcut{
	{categoryKey, "category", 4},
	{moveLeftKey + moveDownKey + moveUpKey + moveRightKey, "move", 5},
	{moveToKey, "move to", 5},
	{inactiveKey, "inactive", 6},
	{stateKey, "filter", 3},
	{viewKey, "sessions", 2},
	{usageKey, "limits", 7},
	{quitKey, "quit", lastRank},
	{helpKey, "keys", 0},
}

// listKeys is the help line of the list of sessions after leadKeys.
var listKeys = []shortcut{
	{stateKey, "group", 3},
	{viewKey, "projects", 2},
	{usageKey, "limits", 4},
	{quitKey, "quit", lastRank},
	{helpKey, "keys", 0},
}

// rightKeys are the keys of the view itself, which the help line sets apart from those of
// the selection: at the right edge of the board. They come last in the line of each view.
var rightKeys = []string{stateKey, viewKey, usageKey, quitKey, helpKey}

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

// freshKeys is the help line while the board asks whether to start a project fresh.
var freshKeys = []shortcut{
	{openKey, "start fresh", 0},
	{escKey, "leave it", 0},
}

// closeKeys is the help line while the board asks whether to close a tab or a pane, which the first
// one names. saveKey and newKey are in it only where the board offers that, and go first where
// there is no room. saveKey comes last: it is offered once the question is up, and moves no other key.
var closeKeys = []shortcut{
	{openKey, "close the tab", lastRank},
	{newKey, "new project first", 0},
	{escKey, "leave it", lastRank},
	{saveKey, "checkpoint first", 0},
}

// newKeys is the help line while the board asks for the title of a new project. stateKey is in it only
// where there is another category.
var newKeys = []shortcut{
	{openKey, "make it", 0},
	{escKey, "leave it", 0},
	{stateKey, "another category", 0},
	{emptyKey, "empty it", 0},
}

// helpKeys is the help line while the listing of the keys is up. scrollKeys is in it only where
// the listing is longer than its room.
var helpKeys = []shortcut{
	{escKey, "close", 0},
	{scrollKeys, "scroll", 0},
}

const scrollKeys = downKey + upKey

// explainer is a line of the listing of the keys: what some keys do. A key that does something
// else in each view has sessions and projects in place of does. One that has only one of the
// two does nothing in the other view.
type explainer struct {
	keys  []string // by their names
	shown string   // how the listing writes them, when that is not the names with spaces between
	does  string

	sessions, projects string

	floating bool // whether the listing has it only on a board that Options.Hide hides
}

// text returns what the listing says of the keys in a view, or "" when they do nothing there.
func (e explainer) text(v view) string {
	if v == sessionsView {
		return cmp.Or(e.sessions, e.does)
	}
	return cmp.Or(e.projects, e.does)
}

// press returns the keys as the listing writes them.
func (e explainer) press() string { return cmp.Or(e.shown, strings.Join(e.keys, " ")) }

// explained has every key that the board takes, and what it takes of the mouse, in the groups
// and the order of the listing.
var explained = []struct {
	title string
	lines []explainer
}{
	{"Select", []explainer{
		{keys: []string{downKey, upKey, downArrow, upArrow}, sessions: "the next session, or the one before", projects: "the card below, or the one above"},
		{keys: []string{leftKey, rightKey, leftArrow, rightArrow}, projects: "the column to the left or right"},
		{keys: []string{firstKey, lastKey, homeKey, endKey}, sessions: "the first session, or the last", projects: "the first card of the column, or the last"},
		{shown: "tap or click", sessions: "a session, to select it; again, to open it", projects: "a card, to select it; again, to open it"},
		{shown: "wheel", sessions: "scroll the list, or the last message", projects: "scroll a column"},
	}},
	{"Open", []explainer{
		{keys: []string{openKey}, sessions: "resume the session, or go to its tab", projects: "resume the project's session, or go to its tab"},
		{keys: []string{freshKey}, does: "a fresh session that reads the checkpoint first"},
		{keys: []string{newKey}, does: "a new project, from a session of no project"},
		{keys: []string{closeKey, saveKey}, shown: closeKey + " then enter " + saveKey + " " + newKey, does: "close the tab, " + saveKey + " checkpoint or " + newKey + " project first"},
	}},
	{"Needs you", []explainer{
		{keys: []string{needsYouKey}, sessions: "the next session that needs you", projects: "the first session that needs you, in the list"},
		{keys: []string{clearKey}, does: "clear a question or commit, or mark read/unread"},
	}},
	{"Copy/move", []explainer{
		{keys: []string{copyKey}, shown: "y or drag", sessions: "copy the last message, or some text", projects: "copy text of a card, with a drag alone"},
		{keys: []string{moveLeftKey, moveRightKey}, shown: "H L shift+arrows", projects: "the card to the column beside it"},
		{keys: []string{moveDownKey, moveUpKey}, shown: "J K shift+arrows", sessions: "the last message, down or up", projects: "down or up, in Unsorted and Backlog"},
		{keys: []string{moveToKey, inactiveKey}, projects: "another category, or inactive; asks"},
	}},
	{"Go to", []explainer{
		{keys: []string{stateKey, backStateKey}, sessions: "the next group, or the one before", projects: "the next filter, or the one before"},
		{keys: []string{categoryKey, backCategoryKey}, projects: "the next category, or the one before"},
		{shown: "marks", does: strings.Join(marksInWords(), ", ")},
	}},
	{"View", []explainer{
		{keys: []string{viewKey}, sessions: "the projects, at the card of this session", projects: "the sessions, at the session of this card"},
		{keys: []string{idleKey}, sessions: "idle workers in the detail, or not"},
		{keys: []string{usageKey}, does: "next provider's limits, if there are several"},
		{keys: []string{escKey}, floating: true, does: "hide the board as it is; its key brings it back"},
	}},
	{"Search", []explainer{
		{keys: []string{findKey}, sessions: "find sessions by tab, number or words", projects: "find cards by number or words"},
		{keys: []string{upArrow, downArrow, leftArrow, rightArrow}, shown: "arrows", does: "select another one that was found"},
		{keys: []string{eraseKey, emptyKey}, does: "take a letter off, or all of a project's title"},
		{keys: []string{escKey}, does: "leave the search, and keep what is selected"},
	}},
	{"Quit", []explainer{
		{keys: []string{quitKey, stopKey}, does: "quit the board; from a search with ctrl+c"},
		{keys: []string{helpKey}, does: "these keys; ?, q or esc closes them"},
		{shown: "tap or click", does: "a key of the bottom line, to press it"},
	}},
}

// moveKeys are the keys that move a card to a column beside its own. They are all that the
// help line names for a column whose cards the board keeps in order.
const moveKeys = moveLeftKey + moveRightKey

// taps has the key that a click on a hint presses. A hint that names several keys, such as
// the ones that select, is not in it: a click cannot tell which of them is meant.
var taps = map[string]tea.KeyPressMsg{
	openKey:     {Code: tea.KeyEnter},
	escKey:      {Code: tea.KeyEscape},
	stateKey:    {Code: tea.KeyTab},
	freshKey:    {Code: rune(freshKey[0]), Text: freshKey},
	findKey:     {Code: rune(findKey[0]), Text: findKey},
	needsYouKey: {Code: rune(needsYouKey[0]), Text: needsYouKey},
	quitKey:     {Code: rune(quitKey[0]), Text: quitKey},
	helpKey:     {Code: rune(helpKey[0]), Text: helpKey},
	clearKey:    {Code: rune(clearKey[0]), Text: clearKey},
	viewKey:     {Code: rune(viewKey[0]), Text: viewKey},
	newKey:      {Code: rune(newKey[0]), Text: newKey},
	emptyKey:    {Code: 'u', Mod: tea.ModCtrl},
	usageKey:    {Code: rune(usageKey[0]), Text: usageKey},
	categoryKey: {Code: rune(categoryKey[0]), Text: categoryKey},
	moveToKey:   {Code: rune(moveToKey[0]), Text: moveToKey},
	inactiveKey: {Code: rune(inactiveKey[0]), Text: inactiveKey},
	closeKey:    {Code: rune(closeKey[0]), Text: closeKey},
	copyKey:     {Code: rune(copyKey[0]), Text: copyKey},
	saveKey:     {Code: rune(saveKey[0]), Text: saveKey},
}

// press takes a key on the board, as the terminal reports it. The area that owns the view
// that is up has it first, by its name, and a key that means the same in both views is done
// here.
func (m model) press(key string) (model, tea.Cmd) {
	m.hush()
	key = keyName(key)
	if cmd, took := m.aimKey(key); took {
		return m, cmd
	}
	if m.areaKey(key) {
		return m, nil
	}
	switch key {
	case quitKey, stopKey:
		return m, tea.Quit
	case escKey:
		return m.hide()
	case helpKey:
		// A card that the pointer holds is let go, for the listing takes the release.
		m.helping, m.helpTop, m.held.key = true, 0, ""
	case findKey:
		m.finding, m.query, m.before = true, "", m.current()
	case needsYouKey:
		m.nextNeedsYou()
	case clearKey:
		cmd := m.clear()
		return m, cmd
	case viewKey:
		m.show(m.other())
	case newKey:
		m.ask()
	case usageKey:
		m.nextProvider()
	case copyKey:
		return m.copyMessage()
	case openKey:
		return m.open(false)
	case freshKey:
		return m.open(true)
	case closeKey:
		return m.askClose()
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
