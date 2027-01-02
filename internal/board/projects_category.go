package board

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

// noCategory is what the board calls the place of the projects that are in no category.
const noCategory = "no category"

// allLabel stands in the header for all categories at once.
const allLabel = "All"

// showsAll reports whether the projects view shows every category at once.
func (m model) showsAll() bool { return m.category == project.All }

// here reports whether a project is in the category that the projects view shows. The whole
// workspace is, where there are no categories, and where all of them are shown.
func (m model) here(p project.Project) bool {
	return len(m.categories) == 0 || m.showsAll() || p.Category == m.category
}

// stops returns what categoryKey goes through: all categories at once, and then each of them. With
// one category there is nothing to go through, and it is the only one.
func (m model) stops() []string {
	if len(m.categories) < 2 {
		return m.categories
	}
	return slices.Insert(slices.Clone(m.categories), 0, project.All)
}

// name is what the footer, a message and the detail call a project. It has the category while
// all of them are shown, as in "career/P-004 Kiln", since two projects can then have one number.
func (m model) name(p project.Project) string {
	if m.showsAll() {
		return text.Shown(p.FullName())
	}
	return text.Shown(p.Name)
}

// in says which category a project of this one is in, for after another word. It is empty in a
// workspace without categories.
func (m model) in(category string) string {
	switch {
	case len(m.categories) == 0:
		return ""
	case category == "":
		return " in " + noCategory
	case category == project.All:
		return " in all categories"
	}
	return " in " + text.Shown(category)
}

// categoryLabel is a category as the header and the headings of the columns have it. One with
// the name that stands for all of them ends as the folder that it is.
func categoryLabel(category string) string {
	switch {
	case category == "":
		return "in " + noCategory
	case category == project.All:
		return allLabel
	case strings.EqualFold(category, allLabel):
		return text.Shown(category) + folderMark
	}
	return text.Shown(category)
}

// categoryEntry is a part of the line of the categories: one of them, or the count of those that
// have no room. A tap on it goes to a category.
type categoryEntry struct {
	to    string
	spans []span
}

// categoryLine lays out the line of the categories in the header, and says where on the screen
// it starts. A short header has it at the right end of the line of the views. There is none
// in a header that has no such line, and in a short one without room for it.
func (m model) categoryLine() (entries []categoryEntry, x, y int) {
	m = m.spaced()
	switch {
	case !m.listsCategories() || m.headerHeight() == 0:
		return nil, 0, 0
	case m.short():
		entries = m.categoryEntries(m.width - m.headRow().end - pillGap)
		return entries, m.width - spanWidth(entrySpans(entries)), 0
	}
	if entries = m.categoryEntries(m.width - m.lead()); entries == nil {
		entries = []categoryEntry{{m.category, m.categoryName(m.category)}}
	}
	return entries, m.lead(), categoryRow
}

// categoryAt returns the category that a tap at a point goes to, if there is one.
func (m model) categoryAt(x, y int) (category string, found bool) {
	entries, at, line := m.categoryLine()
	if entries == nil || !m.onNames(y, line) {
		return "", false
	}
	for _, entry := range entries {
		width := spanWidth(entry.spans)
		if x >= at && x < at+width {
			return entry.to, true
		}
		at += width
	}
	return "", false
}

// entrySpans puts the entries of the line of the categories one after another.
func entrySpans(entries []categoryEntry) []span {
	var spans []span
	for _, entry := range entries {
		spans = append(spans, entry.spans...)
	}
	return spans
}

// categoryEntries lists the stops in the order that categoryKey goes through them, each with
// how many projects it has on the board. In a room that is too narrow for all of them it leaves
// out the last ones, but for the one that is up, and counts them at the end. That count leads to
// the first one that it stands for, and goes before the first stop and the one that is up do.
// The result is nil when there is no room for those two.
func (m model) categoryEntries(room int) []categoryEntry {
	stops := m.stops()
	most, up := len(stops), slices.Index(stops, m.category)
	names := make([]categoryEntry, most)
	for i, category := range stops {
		names[i] = categoryEntry{category, m.categoryName(category)}
	}
	for to := most; to > 0; to-- {
		shown, next := slices.Clone(names[:to]), to // the first that is left out
		if up >= to {
			shown = append(shown, names[up])
			if up == to {
				next++
			}
		}
		last := len(shown)
		if last < most {
			count := m.pad(fmt.Sprintf("%d more%s", most-last, moreRight))
			shown = append(shown, categoryEntry{names[next].to, []span{{count, m.muted()}}})
		}
		if spanWidth(entrySpans(shown)) <= room {
			return shown
		}
		if to == 1 && spanWidth(entrySpans(shown[:last])) <= room {
			return shown[:last]
		}
	}
	return nil
}

// categoryName is a category in the header, with how many projects it has on the board. The one
// that is up is lit.
func (m model) categoryName(category string) []span {
	count := 0
	for _, p := range m.all {
		if category == project.All || p.Category == category {
			count++
		}
	}
	return m.tab(category == m.category, span{categoryLabel(category) + " " + strconv.Itoa(count), normal})
}

// chipInk is for the headings of the categories in All. 16 colors show blue as they show the cyan
// of a session at work, so they have the terminal's cyan there, which is for no state.
func (m model) chipInk() color.Color {
	ink := m.ink(blue)
	if !fewColors() {
		return ink
	}
	if ink == blue.light {
		return lipgloss.Cyan
	}
	return lipgloss.BrightCyan
}

// showCategory has the projects view show a category, with the card that was selected there
// last, and notes it for the next board and for the commands. The caller places the cards.
func (m *model) showCategory(category string) {
	m.picks = maps.Clone(m.picks)
	if m.picks == nil {
		m.picks = map[string]string{}
	}
	m.picks[m.category] = m.picked
	m.category, m.picked = category, m.picks[category]
	m.home, m.landed = "", ""
	keepChoice(m.opts.CategoryFile, category)
}

// keepCategory settles which category is up, and reports whether that is another one. The
// board comes up on the one that was seen last. One that is gone gives way to the one that has
// the selected project, or else to the first.
func (m *model) keepCategory() bool {
	if len(m.categories) == 0 {
		m.category = ""
		return false
	}
	to, found := m.category, m.loaded
	if !m.loaded && m.last.projects {
		to, found = m.last.category, true
	} else if !m.loaded && m.opts.CategoryFile != "" {
		last, err := os.ReadFile(m.opts.CategoryFile)
		to, found = string(last), err == nil
	}
	if !found || !slices.Contains(m.stops(), to) {
		to = m.categories[0]
		if i := slices.IndexFunc(m.all, func(p project.Project) bool { return key(p) == m.picked }); i >= 0 && slices.Contains(m.categories, m.all[i].Category) {
			to = m.all[i].Category
		}
	}
	if to == m.category {
		return false
	}
	picked := m.picked
	m.showCategory(to)
	if i := slices.IndexFunc(m.all, func(p project.Project) bool { return key(p) == picked }); i >= 0 && m.here(m.all[i]) {
		m.picked = picked
	}
	return true
}

// nextCategory goes to the category after the one that is up (1) or before it (-1), and round
// the ends. It does nothing where there is no other.
func (m *model) nextCategory(by int) {
	stops := m.stops()
	count := len(stops)
	if count < 2 {
		return
	}
	at := slices.Index(stops, m.category) + by
	m.goToCategory(stops[(at+count)%count])
}

// goToCategory puts a category up, with a card selected where it has any. The one that was selected
// there last is so again unless the filter hides it.
func (m *model) goToCategory(category string) {
	m.showCategory(category)
	if !slices.ContainsFunc(m.all, func(p project.Project) bool { return key(p) == m.picked && m.passes(p, m.filter) }) {
		m.picked = ""
	}
	m.place(m.all)
	m.leaveEmpty()
}

// leaveEmpty goes from a column without cards to the first one that has any.
func (m *model) leaveEmpty() {
	if m.card() == nil {
		m.column = m.firstFull()
		m.selectCard(0)
	}
}

// aim asks the user whether to move the selected project to the category after another one,
// among those that it can go to. Where the store would refuse them all, it says why instead.
func (m *model) aim(after string) {
	p := m.card()
	if p == nil {
		return
	}
	if p.Category == "" {
		m.report(m.name(*p)+" is in no category yet; move its folder into one yourself, which keeps its number", nil)
		return
	}
	to := m.aims(*p)
	if len(to) == 0 {
		m.report("there is no category but "+text.Shown(p.Category)+"; a folder beside it makes one", nil)
		return
	}
	refused := p.CanMoveTo(to[0])
	to = slices.DeleteFunc(to, func(c string) bool { return p.CanMoveTo(c) != nil })
	if len(to) == 0 {
		m.report("", refused)
		return
	}
	m.aimed = aim{key: key(*p), name: text.Shown(p.FullName()), to: to[(slices.Index(to, after)+1)%len(to)]}
}

// aimArchive asks the user whether to archive the selected project, or says why the
// store would refuse that.
func (m *model) aimArchive() {
	p := m.card()
	if p == nil {
		return
	}
	if err := p.CanArchive(); err != nil {
		m.report("", unmoved(*p, err))
		return
	}
	m.aimed = aim{key: key(*p), name: text.Shown(p.FullName())}
}

// asking returns the lines that ask the user about aimed. It is nil while nothing is asked,
// and when another card than the one that was asked about is selected: openKey moves no other.
// A session that is open in the folder keeps the old path, and what it writes there makes the
// folder again, so the question mentions one. That goes before what the move does, which is
// what a narrow terminal cuts off.
func (m model) asking() []string {
	p := m.card()
	switch {
	case m.aimed.fresh:
		p = m.starts()
	case m.aimed.tab != nil:
		p = m.selected()
	}
	if p == nil || key(*p) != m.aimed.key {
		return nil
	}
	if m.aimed.tab != nil {
		return m.aimed.tab.lines(m)
	}
	width := max(1, m.width)
	asks, does := m.aimed.question(ansi.Truncate(m.name(*p), width, cutMark))
	spans := []span{{asks, bold}}
	if _, isOpen := m.session(*p); isOpen && !m.aimed.fresh {
		spans = append(spans, span{" Its session is open: close it first.", normal})
	}
	return m.fitted(wrapSpans(append(spans, span{does, dim}), width))
}

// fitted are the lines of a question as the footer has them, as many as there is room for.
func (m model) fitted(wrapped [][]span) []string {
	most := m.mostLines()
	if len(wrapped) > most {
		wrapped = wrapped[:most]
		wrapped[most-1] = append(wrapped[most-1], span{cutMark, dim})
	}
	lines := make([]string, len(wrapped))
	for i, line := range wrapped {
		lines[i] = strings.ReplaceAll(row(max(1, m.width), nil, line, nil), hyphen, "-")
	}
	return lines
}

// question is what the board asks the user, with what a move does.
func (a aim) question(name string) (asks, does string) {
	if a.fresh {
		return "No checkpoint: the fresh session will know nothing of this one. Start fresh anyway?", ""
	}
	if a.to == "" {
		return "archive " + name + "?", " Its folder goes to x_Archived, and it leaves the board."
	}
	return "move " + name + " to " + text.Shown(a.to) + "?", " It gets the next number there."
}

// aims returns the categories that a project can move to.
func (m model) aims(p project.Project) []string {
	return slices.DeleteFunc(slices.Clone(m.categories), func(c string) bool { return c == "" || c == p.Category })
}

// aimKey does what a key means while the board asks something of a project, and tells whether
// it took the key. Any other key leaves the project where it is, and does what it always does.
func (m *model) aimKey(key string) (cmd tea.Cmd, took bool) {
	aimed := m.aimed
	m.aimed = aim{}
	switch {
	case aimed.key == "":
		return nil, false
	case aimed.saves && key == openKey:
		m.aimed = aimed // the tab closes after the checkpoint, and not before it
	case aimed.tab != nil && (key == openKey || key == saveKey && aimed.tab.offers):
		*m, cmd = m.closeAsked(aimed, key == saveKey)
	case aimed.tab != nil && key == newKey && aimed.tab.makes:
		if m.ask(); m.naming.key != aimed.key {
			break // another session is selected by now
		}
		m.naming.back = aimed.tab
		if tried := aimed.tab.tried; tried.Title != "" {
			m.naming.title, m.naming.to = tried.Title, tried.Category
		}
	case aimed.tab != nil && key == saveKey:
		m.aimed = aimed // there is no offer, or none yet, so the question still stands
		m.aimed.saves = m.opts.Unsaved != nil && !isNoProject(aimed.tab.was.project) && aimed.tab.checkpoint == ""
	case key == openKey && aimed.fresh:
		*m, cmd = m.startAsked(aimed)
	case key == openKey:
		m.moveTo(aimed)
	case key == moveToKey && !aimed.fresh && aimed.tab == nil:
		m.aim(aimed.to)
	case key != escKey:
		return nil, false
	}
	return cmd, true
}

// aim is what the user is asked about a project: a move to another category, a fresh start, or
// whether to close the tab of its session, which can be one of no project.
// It is zero for no question.
type aim struct {
	key   string // of the project
	name  string // what the project goes by with its category, for a move or a fresh start
	to    string // the category, empty to archive the project
	fresh bool   // whether it is a fresh start, and no move

	tab *closing // what is asked about the tab of its session, or nil for one of the others

	// saves is whether the user pressed saveKey before the board knew whether to offer it. It is
	// carried out, or dropped, once the board does.
	saves bool
}

// missed says why nothing comes of a question: what it is about has gone from the board, or is not
// what is selected any more.
func (m model) missed(a aim) string {
	what, did := "card", "moved"
	switch {
	case a.tab != nil:
		there := func(s session) bool { return s.pane == a.tab.was.pane && s.claude == a.tab.was.claude }
		if !slices.ContainsFunc(m.sessions, there) {
			return a.tab.name + " is not in that tab any more, so nothing was closed"
		}
		what, did = "session", "closed"
	case a.fresh:
		what, did = "project", "started"
	}
	if a.tab == nil && !slices.ContainsFunc(m.all, func(p project.Project) bool { return key(p) == a.key }) {
		return a.name + " is not there any more, so nothing was " + did
	}
	return "another " + what + " is selected now, so nothing was " + did
}

// startAsked starts a project fresh once the user has said yes, as long as it is still the one
// that is selected.
func (m model) startAsked(aimed aim) (model, tea.Cmd) {
	p := m.starts()
	if p == nil || key(*p) != aimed.key {
		m.report(m.missed(aimed), nil)
		return m, nil
	}
	return m.start(*p, true)
}

// unmoved returns why a project was not moved: the error, or that its folder is not where the last
// look found it, as when another board or program has moved it since.
func unmoved(p project.Project, err error) error {
	if _, gone := os.Lstat(p.Dir); !errors.Is(gone, fs.ErrNotExist) {
		return err
	}
	return errors.New(p.FullName() + " is not there any more, so nothing was moved")
}

// moveTo moves the selected project to another category, or archives it. The view stays,
// with the card beside it selected where it leaves, or else the first card there is.
func (m *model) moveTo(aimed aim) {
	p := m.card()
	if p == nil || key(*p) != aimed.key {
		m.report(m.missed(aimed), nil)
		return
	}
	was := *p
	move := func() (project.Project, error) { return was.MoveTo(aimed.to) }
	if aimed.to == "" {
		move = was.Archive
	}
	now, err := move()
	if err != nil {
		m.report("", unmoved(was, err))
		return
	}
	if now.Away != nil {
		// Its README.md is off the disk, so the card stays in the column that the board knows.
		now.Status, now.Session, now.Finished, now.Changed = was.Status, was.Session, was.Finished, was.Changed
	}
	name := text.Shown(was.FullName())
	said := name + " is now " + text.Shown(now.FullName())
	if now.Archived() {
		said = name + " is archived now; the CLI command \"proj unarchive NAME\" brings it back"
	}
	if _, isOpen := m.session(was); isOpen {
		said += "; its open session still has the old folder"
	}
	m.picked = m.neighbor()
	if now.Archived() {
		m.edits++
		m.place(slices.DeleteFunc(slices.Clone(m.all), func(p project.Project) bool { return p.Dir == was.Dir }))
	} else {
		if m.here(now) {
			m.picked = key(now)
		}
		m.replace(&was, now)
	}
	m.leaveEmpty()
	m.report(said, nil)
}
