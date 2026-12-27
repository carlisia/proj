package board

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/proj/internal/project"
)

// findKeys is the help line while the user names a project.
var findKeys = []shortcut{{"enter", "open", 0}, {"arrows", "select", 0}, {"esc", "back to the board", 0}}

const findKeyGap = "  "

// find takes a key while the user names a project.
func (m model) find(msg tea.KeyPressMsg) (model, tea.Cmd) {
	m.report("", nil)
	switch key := msg.String(); key {
	case "ctrl+c":
		return m, tea.Quit
	case "enter":
		if len(slices.Concat(m.cards...)) == 0 {
			return m, nil
		}
		return m.open(false)
	case "esc":
		m.endFind()
	case "left":
		m.selectColumn(-1)
	case "right":
		m.selectColumn(1)
	case "up":
		m.selectCard(m.index() - 1)
	case "down":
		m.selectCard(m.index() + 1)
	case "backspace":
		_, size := utf8.DecodeLastRuneInString(m.query)
		m.search(m.query[:len(m.query)-size])
	default:
		m.search(m.query + msg.Text)
	}
	return m, nil
}

// search shows the cards that a query names, and selects the one whose number it is, or else
// the first.
func (m *model) search(query string) {
	if query == m.query {
		return
	}
	m.query = query
	m.place(m.all)
	if strings.TrimSpace(query) == "" {
		return
	}
	if _, err := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(query), "P-")); err == nil {
		for c, cards := range m.cards {
			if i := slices.IndexFunc(cards, func(p project.Project) bool { return p.Matches([]string{query}) }); i >= 0 {
				m.column = c
				m.selectCard(i)
				return
			}
		}
	}
	m.column = m.firstFull()
	m.selectCard(0)
}

// endFind goes back to the board, with the found card still selected.
func (m *model) endFind() {
	m.finding, m.query = false, ""
	if p := m.selected(); p != nil && !m.passes(*p, m.filter) {
		m.filter = everything
	}
	m.place(m.all)
}

// shows reports whether a card is on the board: by the query, if there is one, or else by the
// filter.
func (m model) shows(p project.Project) bool {
	words := strings.Fields(strings.ToLower(m.query))
	if len(words) == 0 {
		return m.passes(p, m.filter)
	}
	said := strings.ToLower(m.says(p))
	return !slices.ContainsFunc(words, func(word string) bool {
		return !strings.Contains(strings.ToLower(p.Name), word) && !p.Matches([]string{word}) && !strings.Contains(said, word)
	})
}

// says is what a card tells of its open session besides the project's name: the label of its
// tab, its folder and branch, what it asks for or said last, what it runs in the background,
// and what its recap says it is about and has next. It is empty for a card without an open
// session. A word of a query that is in it names the card, as one in the project's name or
// number does.
func (m model) says(p project.Project) string {
	pane, isOpen := m.pane(p)
	if !isOpen {
		return ""
	}
	did := m.did[p.Session]
	said := []string{pane.Label, m.location(p, ""), pane.Message, did.Text, did.About, did.Next}
	for _, task := range pane.Tasks {
		said = append(said, task.Name)
	}
	return strings.Join(said, "\n")
}
