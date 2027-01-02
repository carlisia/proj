package board

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

// findPrompts say what a search takes, in each view, until the user types something.
var findPrompts = map[view]string{
	projectsView: "a number, or words from a title",
	sessionsView: "a tab, a number, or words from a session",
}

const findKeyGap = "  "

// find takes a key while the user names a project. A message that comes meanwhile is not on screen, so
// it stays, and shows once escKey ends the search.
func (m model) find(msg tea.KeyPressMsg) (model, tea.Cmd) {
	switch key := msg.String(); key {
	case stopKey:
		return m, tea.Quit
	case openKey:
		if m.selected() == nil {
			return m, nil
		}
		return m.open(false)
	case escKey:
		m.endFind()
	case leftArrow, rightArrow, upArrow, downArrow:
		m.areaKey(keyName(key))
	case eraseKey:
		_, size := utf8.DecodeLastRuneInString(m.query)
		m.search(m.query[:len(m.query)-size])
	default:
		m.search(m.query + msg.Text)
	}
	return m, nil
}

// paste adds pasted text to the query.
func (m *model) paste(text string) {
	m.search(pasted(m.query, text))
}

// pasted is what the user has typed with pasted text after it, on one line and without what a
// terminal would act on. The lines of a table that a terminal drew, from U+2500 to U+257F, only set
// words apart.
func pasted(typed, raw string) string {
	lines := strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune("\r\n\t", r) })
	text := text.Shown(strings.Join(lines, " "))
	isDrawn := func(r rune) bool { return r >= '\u2500' && r <= '\u257f' }
	if !strings.ContainsFunc(text, isDrawn) {
		return typed + text
	}
	var cells []string
	for _, cell := range strings.FieldsFunc(text, isDrawn) {
		if cell = strings.TrimSpace(cell); cell != "" {
			cells = append(cells, cell)
		}
	}
	if len(cells) == 0 {
		return typed
	}
	if typed != "" && !strings.HasSuffix(typed, " ") && !strings.HasPrefix(text, cells[0]) {
		typed += " "
	}
	return typed + strings.Join(cells, " ")
}

// search shows the cards that a query names, and selects the one whose number it is, or else
// the first.
func (m *model) search(query string) {
	if query == m.query {
		return
	}
	m.query = query
	if m.selected() == nil || strings.TrimSpace(query) == "" {
		m.unfind()
	}
	m.place(m.all)
	if strings.TrimSpace(query) == "" {
		return
	}
	_, err := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(query), "P-"))
	if m.view == sessionsView {
		numbered := func(s session) bool { return err == nil && s.target.Matches([]string{query}) }
		m.choose(max(0, slices.IndexFunc(m.rows, numbered)))
		return
	}
	if err == nil {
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

// noMatch is what a search says that found nothing.
const noMatch = "no match"

// unmatched says that a search found nothing. Among the projects it looks through the category that
// is up, so it says how many the other categories have that the query names.
func (m model) unmatched() string {
	elsewhere := 0
	if m.view == projectsView {
		for _, p := range m.all {
			if s, _ := m.session(p); !m.here(p) && m.found(p, s) {
				elsewhere++
			}
		}
	}
	if elsewhere == 0 {
		return noMatch
	}
	in := m.in(m.category)
	if m.category == "" {
		in = " here"
	}
	return fmt.Sprintf("%s%s, %d in other categories", noMatch, in, elsewhere)
}

// unfind selects what was selected before the search, for one that found nothing.
func (m *model) unfind() {
	if m.view == sessionsView {
		m.chosen = m.before
		return
	}
	m.picked = m.before
}

// endFind goes back to the board, with the found card still selected.
func (m *model) endFind() {
	m.finding, m.query = false, ""
	if m.selected() == nil {
		m.unfind()
	}
	if p := m.selected(); p != nil && m.view == projectsView && !m.passes(*p, m.filter) {
		m.filter = everything
	}
	m.place(m.all)
}

// shows reports whether a card is among the projects: by the query of a search there, or by the
// filter.
func (m model) shows(p project.Project) bool {
	if m.view != projectsView || len(strings.Fields(m.query)) == 0 {
		return m.passes(p, m.filter)
	}
	s, _ := m.session(p)
	return m.found(p, s)
}

// found reports whether the query names a card: each of its words is in the card's name or
// number, or in what the card says of its open session. Without a query, every card is found.
func (m model) found(p project.Project, s session) bool {
	words := strings.Fields(strings.ToLower(m.query))
	said := strings.ToLower(s.says())
	return !slices.ContainsFunc(words, func(word string) bool {
		return !strings.Contains(strings.ToLower(p.Name), word) && !p.Matches([]string{word}) && !strings.Contains(said, word)
	})
}

// says is what a card says about its open session besides the project's name: the label of its
// tab, its folder and branch, what it asks for or said last, what it runs in the background,
// and the goal and the next step that its recap has. It has no word for a session that is
// not open. A word of a query that is in it names the card, as one in the project's name or
// number does.
func (s session) says() string {
	said := []string{s.label, s.location(""), s.message, s.did.Text, goal(s.did.Goal), s.did.Next, s.did.StaleNext}
	if s.showsWorkers() {
		for _, worker := range s.workers {
			said = append(said, worker.Name, worker.Note)
		}
	}
	return strings.Join(said, "\n")
}
