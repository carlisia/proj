package board

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

// New is a project to make from a session of no project.
type New struct {
	Title    string
	Category string // that it goes into, or "" in a workspace without categories
	Session  string // the Claude Code session to link to it, by its ID
	Dir      string // where that runs, for a session whose transcript does not say
}

// naming is the question that newKey asks: the title of a new project, and its category. It is zero
// while nothing is asked. While it is up, every key goes into it.
type naming struct {
	key     string // of the session of no project that it is about, empty for no question
	pane    string // that the session is in
	claude  string // the Claude Code session, by its ID
	from    string // what that session goes by
	title   string
	to      string // the category, or "" in a workspace without any
	refused string // why the last try made nothing
	making  bool   // whether a try is under way

	// back is the question about a tab that newKey answered, which comes back after this one. Else it
	// is nil.
	back *closing
}

// ask asks for the title of a project to make from the selected session, or says why there is
// nothing to ask.
func (m *model) ask() {
	s, listed := m.chosenRow()
	switch {
	case m.view == projectsView:
		m.report(newKey+" makes a project from a session of no project, in the list of sessions", nil)
	case !listed:
		m.report("no session is selected to make a project from", nil)
	case !isNoProject(s.project):
		m.report("this session belongs to "+text.Shown(s.project.FullName())+" already", nil)
	case !s.isNamed():
		m.report("this session has no ID yet to link a project to; send it a message, and try again", nil)
	case m.opts.Create == nil:
		m.report("this board cannot make a project", nil)
	default:
		m.held.key = ""
		// A folder's name has no slash.
		title := strings.TrimSpace(text.Shown(strings.ReplaceAll(s.name, "/", "-")))
		m.naming = naming{key: key(s.target), pane: s.pane, claude: s.claude, from: s.name, title: title}
		if to := m.newIn(); len(to) > 0 {
			m.naming.to = to[0]
			if m.category != "" && !m.showsAll() {
				m.naming.to = m.category
			}
		}
	}
}

// newIn returns the categories that a new project can go into.
func (m model) newIn() []string { return m.aims(project.Project{}) }

// canName reports whether newKey asks for the title of a project to make from a session.
func (m model) canName(s session) bool {
	return !m.finding && m.opts.Create != nil && isNoProject(s.project) && s.isNamed()
}

// nameKey takes a key while the question is up.
func (m model) nameKey(msg tea.KeyPressMsg) (model, tea.Cmd) {
	key := msg.String()
	if key == stopKey {
		return m, tea.Quit
	}
	if m.naming.making {
		return m, nil
	}
	m.naming.refused = ""
	switch key {
	case openKey:
		return m.create()
	case escKey:
		return m.named("", nil)
	case stateKey, backStateKey:
		by := 1
		if key == backStateKey {
			by = -1
		}
		if to := m.newIn(); len(to) > 0 {
			m.naming.to = to[(max(0, slices.Index(to, m.naming.to))+by+len(to))%len(to)]
		}
	case eraseKey:
		_, size := utf8.DecodeLastRuneInString(m.naming.title)
		m.naming.title = m.naming.title[:len(m.naming.title)-size]
	case emptyKey:
		m.naming.title = ""
	default:
		m.naming.title += msg.Text
	}
	return m, nil
}

// create makes the project that the user named, as long as its session is still open and still of no
// project. A second tab of a session goes by another key once the first one closes or is cleared, so
// the pane finds the session too. What is there must be the Claude Code session that was asked about.
func (m model) create() (model, tea.Cmd) {
	asked := m.naming
	at := slices.IndexFunc(m.sessions, func(s session) bool {
		return s.claude == asked.claude && (s.pane == asked.pane || key(s.target) == asked.key)
	})
	var s session
	if at >= 0 {
		s = m.sessions[at]
	}
	switch {
	case at < 0:
		return m.named(asked.from+" is not in that tab any more, so nothing was made", nil)
	case !isNoProject(s.project):
		return m.named("this session belongs to "+text.Shown(s.project.FullName())+" now, so nothing was made", nil)
	case strings.TrimSpace(asked.title) == "":
		m.naming.refused = "a project needs a title"
		return m, nil
	}
	m.naming.making = true
	create, all, wanted := m.opts.Create, m.calls, New{Title: strings.TrimSpace(asked.title), Category: asked.to, Session: s.claude, Dir: s.dir}
	return m, func() tea.Msg {
		var made createdMsg
		one := all.do(func() (string, error) {
			p, said, err := create(wanted)
			made = createdMsg{key: asked.key, project: p, said: said, err: err}
			if p.Dir != "" {
				return said, nil // which has the error
			}
			return said, err
		})
		if one == nil {
			return nil
		}
		made.of = one
		return made
	}
}

// named ends the question, and goes back to the one about a tab that it came from, if any. said and
// err are what became of the project, or zero when the user left the question.
func (m model) named(said string, err error) (model, tea.Cmd) {
	back := m.naming.back
	m.naming = naming{}
	if back != nil {
		return m.askAgain(back, said, err)
	}
	if said != "" || err != nil {
		m.report(said, err)
	}
	return m, nil
}

// created ends the question once there is a project. A try that made nothing leaves it up, with the
// reason and what the user typed, or goes back with both to the question about a tab.
func (m model) created(msg createdMsg) (model, tea.Cmd) {
	if msg.project.Dir == "" {
		asked, reason := m.naming, ""
		if m.naming.making = false; msg.err != nil {
			reason = text.Shown(strings.Join(strings.Fields(msg.err.Error()), " "))
		}
		if asked.back == nil || reason == "" {
			m.naming.refused = reason
			return m, nil
		}
		m, cmd := m.named("", fmt.Errorf("no project was made: %w", msg.err))
		if tab := m.aimed.tab; tab != nil && tab.makes {
			tab.tried = New{Title: asked.title, Category: asked.to}
			tab.checkpoint = "No project was made: " + strings.TrimSuffix(reason, ".") + ". " + newKey + " tries again."
		}
		return m, cmd
	}
	back := m.naming.back
	m.naming = naming{}
	// The row of the session is that of the project from here on.
	if m.chosen == msg.key && msg.key == msg.project.Session {
		m.chosen = key(msg.project)
	}
	m.edits++
	// A load can have found the folder already.
	others := slices.DeleteFunc(slices.Clone(m.all), func(p project.Project) bool { return p.Dir == msg.project.Dir })
	m.place(append(others, msg.project))
	if back != nil && msg.err == nil {
		return m.askAgain(back, msg.said, nil)
	}
	// Without the link, the footer has the command that makes it, which a question would hide.
	m.report(msg.said, nil)
	m.failed = msg.err != nil
	return m, nil
}

// lines are the question as the footer has it: the category and the end of the title, which is where
// typing goes on, and then why the last try made nothing. With room for one line, the reason goes
// first, until the next key.
func (n naming) lines(m model) []string {
	const enough = 16 // columns for the title, or the words before it get fewer
	width := max(1, m.width)
	asks, in := "new project", ""
	if n.making {
		asks = "making the project"
	}
	if n.to != "" {
		in = "in " + ansi.Truncate(categoryLabel(n.to), max(1, width/3), cutMark)
		asks += " " + in
	}
	if width-len(": _")-ansi.StringWidth(asks) < enough {
		asks = cmp.Or(in, "title")
	}
	asks = ansi.Truncate(asks+": ", max(1, width-2), "")
	room := max(1, width-ansi.StringWidth(asks)-1)
	title := n.title
	if over := ansi.StringWidth(title) - room; over > 0 {
		cut := cutMark
		if room <= len(cut) {
			cut = ""
		}
		// A wide character that is half over the edge is not cut, and goes with the next column.
		title = ansi.TruncateLeft(n.title, over+len(cut), cut)
		if ansi.StringWidth(title) > room {
			title = ansi.TruncateLeft(n.title, over+len(cut)+1, cut)
		}
	}
	lines := []string{bold.Render(asks+title) + "_"}
	if n.refused == "" {
		return lines
	}
	why := normal.Foreground(m.ink(red))
	for _, line := range wrapWhole(n.refused, width, max(1, m.mostLines()-1)) {
		lines = append(lines, why.Render(line))
	}
	if most := m.mostLines(); len(lines) > most {
		lines = lines[len(lines)-most:]
	}
	return lines
}
