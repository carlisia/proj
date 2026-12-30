package board

import tea "charm.land/bubbletea/v2"

// input is a part of the board that takes the keys, the clicks on the help line, what is pasted and
// the wheel before the view that is up does. One has them at a time.
type input int

const (
	viewInput   input = iota // none: the view that is up takes them
	helpInput                // the listing of the keys
	namingInput              // the question for the title of a new project
	findInput                // the search
	aimInput                 // a question about a project, which openKey answers
)

// input tells which part takes the input.
func (m model) input() input {
	switch {
	case m.helping:
		return helpInput
	case m.naming.key != "":
		return namingInput
	case m.finding:
		return findInput
	case m.aimed.key != "":
		return aimInput
	}
	return viewInput
}

// take hands a key to the part that takes the input. press answers for a view, and for the question
// about a project, since any key that does not answer that does what it always does.
func (m model) take(key tea.KeyPressMsg) (model, tea.Cmd) {
	switch m.input() {
	case helpInput:
		return m.helpPress(key.String())
	case namingInput:
		return m.nameKey(key)
	case findInput:
		return m.find(key)
	}
	return m.press(key.String())
}
