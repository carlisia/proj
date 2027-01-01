package board

import (
	"cmp"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

// These are in the text of a row, take no column and are not drawn. They say what of the row is text
// and what is layout, for copying it. No text that the board shows has them of its own.
const (
	spaceMark = "\u200b" // the row goes on with the text of the one above, after a space for each
	joinMark  = "\u2060" // the same, with nothing between the two
	codeMarks = "\u2062" // what follows is code
	labelMark = "\u2063" // what comes before is a label
	asideMark = "\u2064" // what follows is at the right end of the row, and not part of its text
	quoteMark = "\u2061" // what comes before is the line at the left of a quote
	ruleMark  = "\u200c" // the row is a line across the text
)

// tabSpaces is what the board draws for a tab in code.
const tabSpaces = "    "

// pullEvery is how often the message scrolls while the pointer is held past an end of it.
const pullEvery = 50 * time.Millisecond

// goesOn returns the mark of a row that goes on with the text of the one above, with so many spaces
// of that text left out between the two.
func goesOn(spaces int) string { return cmp.Or(strings.Repeat(spaceMark, spaces), joinMark) }

var unmark = strings.NewReplacer(spaceMark, "", joinMark, "", codeMarks, "", labelMark, "", asideMark, "", quoteMark, "", ruleMark, "")

// unmarked is the text of a row as it is drawn.
func unmarked(text string) string {
	if strings.IndexByte(text, spaceMark[0]) < 0 {
		return text
	}
	return unmark.Replace(text)
}

// spot is a place in the text of the detail or of a card: a row, and a column of it. The rows of the
// last message count from its start, whichever of them show, and all others from the top.
type spot struct {
	said   bool
	row, x int
}

func (a spot) before(b spot) bool {
	if a.said != b.said {
		return b.said
	}
	return cmp.Or(cmp.Compare(a.row, b.row), cmp.Compare(a.x, b.x)) < 0
}

// selection is what the user selects in the detail or on a card with the pointer. While it lasts, the
// detail shows its session as it was at the press, and the projects show their cards so, whatever a
// look finds: the text stays under the pointer.
type selection struct {
	card     *heldCard // nil in the detail and in the footer
	foot     [][]span  // the message in the footer as it was at the press, or nil elsewhere
	footAt   int       // the row of the board that foot starts in
	session  session   // of the detail
	at       time.Time
	key      string // of the button or the count that was pressed, see detailKey and cardKey
	from, to spot   // of the press and of the pointer, both in the selection
	x, y     int    // where the pointer is on the board
	moved    bool   // whether it left the cell of the press

	// reached is the first row of the message that showed. A selection from over the message goes on
	// from there, without the rows before it that were never on the screen.
	reached int

	pull int // by how many rows the message scrolls at a time, for a pointer past an end of it
}

// heldCard is a card that the user selects text on.
type heldCard struct {
	opens  bool   // whether a click opens it, since it was selected before
	before string // the key of the card that was selected before
	board  model  // the projects as they were at the press, but with this card selected

	x, y        int                // the first cell of its text on the board
	rows, width int                // how much of its text shows
	pressed     struct{ x, y int } // the cell of the press
}

// atPress returns the projects as they show while the user selects text on a card, or else as they are.
func (m model) atPress() model {
	if m.copying == nil || m.copying.card == nil {
		return m
	}
	b := m.copying.card.board
	b.copying = m.copying
	return b
}

// detailed returns the session that the detail shows: the selected one, or that of the text which the
// user is selecting.
func (m model) detailed() (s session, isUp bool) {
	if m.copying != nil {
		return m.copying.session, true
	}
	return m.chosenRow()
}

// sinceShown is how long ago a time was, for the detail.
func (m model) sinceShown(t time.Time) time.Duration {
	if m.copying != nil {
		return m.copying.at.Sub(t)
	}
	return m.now().Sub(t)
}

// grab begins a selection where the button is pressed, and reports whether that is in the detail.
// What the footer says stays until the release, since the rows of the detail move with it.
func (m *model) grab(x, y int) bool {
	s, isUp := m.chosenRow()
	row := y - m.headerHeight()
	if !isUp || m.detailWidth() == 0 || x < m.listWidth()+ruleWidth || row < 0 || row >= m.bodyHeight() {
		return false
	}
	m.held.key = ""
	m.copying = &selection{session: s, at: time.Now(), key: m.detailKey(x, y), x: x, y: y, reached: math.MaxInt}
	m.reach(x, y)
	m.copying.from, m.copying.pull = m.copying.to, 0
	return true
}

// grabCard begins a selection where the button is pressed, and reports whether that is on the card of
// an open session. The press selects the card, as any other does. The actions of a card are none of its
// text, and of them viewKey alone begins one.
func (m *model) grabCard(x, y int) bool {
	if m.view != projectsView {
		return false
	}
	l, i, top := m.cardAt(x, y)
	if i < 0 {
		return false
	}
	p := m.cards[l.column][i]
	s, isOpen := m.session(p)
	if !isOpen {
		return false
	}
	isPicked := key(p) == m.picked && l.column == m.column
	width := l.width - columnGap
	on, onActions := m.cardKey(x, y)
	if onActions && on != viewKey {
		return false
	}
	_, texts := m.drawCard(p, s, width, isPicked)
	c := &heldCard{opens: isPicked, before: m.picked, board: *m, x: l.x + cardEdge, y: top + 1, width: max(1, width-2*cardEdge)}
	c.rows = max(1, min(len(texts), m.headerHeight()+m.bodyHeight()-c.y))
	c.pressed.x, c.pressed.y = x, y
	c.board.column, c.board.picked = l.column, key(p)
	m.hush()
	m.held.key, m.aimed = "", aim{}
	m.column, m.picked = l.column, key(p)
	m.copying = &selection{card: c, at: time.Now(), key: on}
	m.reach(x, y)
	m.copying.from = m.copying.to
	return true
}

// grabMessage begins a selection where the button is pressed on a message in the footer. A question
// has none, since its keys answer it.
func (m *model) grabMessage(x, y int) {
	at := m.height - m.footerHeight() + 1
	if m.finding || m.aimed.key != "" || m.naming.key != "" {
		return
	}
	rows := m.messageRows()
	if y < at || y >= at+len(rows) {
		return
	}
	s, _ := m.chosenRow()
	m.copying = &selection{session: s, at: time.Now(), foot: rows, footAt: at, x: x, y: y}
	m.reach(x, y)
	m.copying.from = m.copying.to
}

// isNone reports whether nothing is selected: the pointer has not moved, or is back on the cell of a
// card where the button was pressed.
func (s *selection) isNone() bool {
	return !s.moved || s.card != nil && s.x == s.card.pressed.x && s.y == s.card.pressed.y
}

// reach takes the selection to the pointer, on a card to the nearest cell of its text. Past an end of
// the message it goes to the row there, and the message is to scroll while it can: up only for a
// selection that began in it.
func (m *model) reach(x, y int) {
	if c := m.copying.card; c != nil {
		next := *m.copying
		next.moved = next.moved || x != c.pressed.x || y != c.pressed.y
		next.x, next.y = x, y
		next.to = spot{row: min(max(0, y-c.y), c.rows-1), x: min(max(0, x-c.x), c.width-1)}
		m.copying = &next
		return
	}
	if foot := m.copying.foot; foot != nil {
		next := *m.copying
		next.moved = next.moved || x != next.x || y != next.y
		next.x, next.y = x, y
		next.to = spot{row: min(max(0, y-next.footAt), len(foot)-1), x: max(0, x)}
		m.copying = &next
		return
	}
	if m.detailWidth() == 0 { // every session was closed meanwhile
		return
	}
	next, d := *m.copying, m.drawDetail(m.detailWidth()-ruleWidth, m.bodyHeight())
	next.moved = next.moved || x != next.x || y != next.y
	next.x, next.y, next.pull = x, y, 0
	next.reached = min(next.reached, d.top)
	x = max(0, x-m.listWidth()-ruleWidth-detailEdge)
	row, room := y-m.headerHeight()-d.said, len(d.all)-d.end
	switch {
	case row < 0 && next.from.said && d.top > 0:
		next.to, next.pull = spot{true, d.top, x}, row
	case row < 0:
		next.to = spot{false, max(0, row+d.said), x}
	case row < room:
		next.to = spot{true, d.top + row, x}
	case d.top < d.end:
		next.to, next.pull = spot{true, d.top + room - 1, x}, row-room+1
	case room > 0:
		next.to = spot{true, len(d.all) - 1, math.MaxInt - 1}
	default:
		next.to = spot{false, max(0, d.said-1), math.MaxInt - 1}
	}
	m.copying = &next
}

// pulls returns what scrolls the message next, when the pointer is past an end of it.
func (m *model) pulls() tea.Cmd {
	if m.pulling || m.copying == nil || m.copying.pull == 0 {
		return nil
	}
	m.pulling = true
	return tea.Tick(pullEvery, func(time.Time) tea.Msg { return pullMsg{} })
}

func (m model) pull() (model, tea.Cmd) {
	m.pulling = false
	if m.copying == nil || m.copying.pull == 0 {
		return m, nil
	}
	m.scrollSaid(m.copying.pull)
	m.reach(m.copying.x, m.copying.y)
	return m, m.pulls()
}

// letGo ends the selection. What was selected is copied. A press that is let go on the same button
// does what the key of that does, and a click on a card that was selected before opens it.
func (m model) letGo(x, y int) (model, tea.Cmd) {
	if m.copying.foot != nil {
		m.reach(x, y)
		was := m.copying
		m.copying = nil
		text, _ := was.text(detailDrawing{over: was.foot, buttons: -1, room: math.MaxInt})
		if was.isNone() || text == "" {
			return m, nil
		}
		return m, m.copy(text, "copied "+linesOf(text))
	}
	c := m.copying.card
	if c == nil && m.detailWidth() == 0 {
		m.copying = nil
		return m, nil
	}
	m.reach(x, y)
	was, on := m.copying, ""
	var d detailDrawing
	if c == nil {
		on, d = m.detailKey(x, y), m.drawDetail(m.detailWidth()-ruleWidth, m.bodyHeight())
	} else if b := m.atPress(); b.selected() != nil {
		s, _ := b.session(*b.selected())
		_, d.over = b.drawCard(*b.selected(), s, c.width+2*cardEdge, true)
		on, _ = b.cardKey(x, y)
	}
	m.copying = nil
	m.hush()
	m.aimed = aim{}
	switch {
	case on != "" && on == was.key:
		if !m.stillOn(was) {
			what := "session"
			if was.card != nil {
				what = "card"
			}
			m.report("another "+what+" is selected now, so the click did nothing", nil)
			return m, nil
		}
		return m.press(on)
	case c != nil && c.opens && !was.moved && c.board.picked == m.current():
		return m.open(false)
	case !was.isNone():
		text, isCut := was.text(d)
		if text == "" {
			break
		}
		says := "copied " + linesOf(text)
		if isCut {
			says += ", without the middle of a very long one; " + copyKey + " copies the whole message"
		}
		return m, m.copy(text, says)
	}
	return m, nil
}

// stillOn reports whether what a press was on is still selected. A session that ends while the button is
// down leaves its place to another one, which the user did not point at.
func (m model) stillOn(was *selection) bool {
	if was.card != nil {
		return was.card.board.picked == m.current()
	}
	s, isUp := m.chosenRow()
	return isUp && s.pane == was.session.pane && s.claude == was.session.claude
}

// linesOf says how many lines a text has.
func linesOf(text string) string {
	if n := strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1; n > 1 {
		return fmt.Sprintf("%d lines", n)
	}
	return "1 line"
}

// copies is whether copyKey has a last message to copy.
func (m model) copies() bool {
	s, isUp := m.chosenRow()
	return isUp && m.opts.Message != nil && len(s.did.Said) > 0
}

// copyMessage copies the last message of the selected session as Claude wrote it, but for control
// characters, which nobody sees and a terminal obeys. The ends of lines and tabs stay.
func (m model) copyMessage() (model, tea.Cmd) {
	s, isUp := m.chosenRow()
	read := m.opts.Message
	if !isUp || read == nil {
		return m, nil
	}
	if len(s.did.Said) == 0 {
		m.report("this session has no last message", nil)
		return m, nil
	}
	return m, func() tea.Msg {
		text, err := read(s.claude)
		if err != nil {
			return copiedMsg{err: err}
		}
		text = strings.Map(func(r rune) rune {
			if r != '\n' && r != '\t' && unicode.IsControl(r) {
				return -1
			}
			return r
		}, text)
		return m.copy(text, "copied the whole last message, "+linesOf(text))()
	}
}

// copy puts a text on the clipboard, and then has the footer say so. Without Options.Copy it goes to
// the terminal, which does not say what became of it.
func (m model) copy(text, says string) tea.Cmd {
	if put := m.opts.Copy; put != nil {
		return func() tea.Msg {
			if err := put(text); err != nil {
				return copiedMsg{err: err}
			}
			return copiedMsg{text: says}
		}
	}
	says = "asked the terminal to copy" + strings.TrimPrefix(says, "copied")
	return tea.Batch(tea.SetClipboard(text), func() tea.Msg { return copiedMsg{text: says} })
}

// textRow is a row of the detail or of a card as it is read for copying.
type textRow struct {
	text  string // without the marks
	own   int    // the column that its own text starts in, after a label or an indent
	aside int    // the column that asideMark is in, or the end of the row

	labelled, code, quoted, rule bool

	goesOn bool   // whether it goes on with the text of the row above
	after  string // what comes between the two then

	// source is what the row shows a part of, from own, where dots stand for its rest from a column.
	// A row that shows all that there is has none, with dots at 0.
	source string
	dots   int
}

func readRow(spans []span) textRow {
	r := textRow{aside: math.MaxInt}
	var text strings.Builder
	for _, s := range spans {
		if s.text == unmarked(s.text) {
			text.WriteString(s.text)
			continue
		}
		for _, c := range s.text {
			at := func() int { return ansi.StringWidth(text.String()) }
			switch string(c) {
			case spaceMark:
				r.own, r.goesOn, r.after = at(), true, r.after+" "
			case joinMark:
				r.own, r.goesOn = at(), true
			case codeMarks:
				r.own, r.code = at(), true
			case labelMark:
				r.own, r.labelled = at(), true
			case asideMark:
				r.aside = at()
			case quoteMark:
				r.own, r.quoted = at(), true
			case ruleMark:
				r.rule = true
			default:
				text.WriteRune(c)
			}
		}
	}
	r.text = text.String()
	return r
}

// of gives a row the whole text that it shows a part of, see saidRow.
func (r textRow) of(line string) textRow {
	if line == "" {
		return r
	}
	whole := line
	if r.code {
		whole = strings.ReplaceAll(line, "\t", tabSpaces)
	}
	shown := ansi.StringWidth(strings.TrimRight(r.text, " "))
	r.source = line
	if r.own+ansi.StringWidth(strings.TrimRight(whole, " ")) > shown {
		r.dots = max(1, shown-len("..."))
	}
	return r
}

// bounds narrows the columns of a row that are selected to those with text. A label is among them
// only when the pointer was as far left as that, and the indent of code and of a row that goes on is
// not. That of any other line is, in the message alone. What the board draws for a quote or a rule is
// no text.
func (r textRow) bounds(from, to, left int, said bool) (int, int) {
	if r.rule {
		return from, from
	}
	if r.goesOn || r.code || r.quoted || r.labelled && left >= r.own {
		from = max(from, r.own)
	}
	if r.code {
		return from, to
	}
	if !said {
		rest, starts, _ := between(r.text, from, to)
		from = max(from, starts) + len(rest) - len(strings.TrimLeft(rest, " "))
	}
	return from, min(to, ansi.StringWidth(strings.TrimRight(r.text, " ")))
}

// part returns the text of a row between two columns, and what of it is aside.
func (r textRow) part(from, to int) (text, aside string) {
	ends := to
	if r.dots > 0 && to > r.dots {
		ends = math.MaxInt
	}
	switch {
	case from >= r.aside:
	case r.source != "":
		text, _, _ = between(r.source, from-r.own, ends-r.own)
	default:
		text, _, _ = between(r.text, from, min(ends, r.aside))
		text = strings.TrimRight(text, " ")
	}
	if to > r.aside {
		aside, _, _ = between(r.text, max(from, r.aside), to)
	}
	return text, strings.TrimSpace(aside)
}

// between returns the part of a text from one column up to but not including another, and the columns
// that it is in: it has a wide character whole that one of the two is in the middle of.
func between(text string, from, to int) (part string, starts, ends int) {
	var b strings.Builder
	x := 0
	starts = -1
	for text != "" && x < to {
		c, width := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		text = text[len(c):]
		if c == "\t" {
			width = len(tabSpaces)
		}
		if x+width > from {
			if starts < 0 {
				starts = x
			}
			b.WriteString(c)
		}
		x += width
	}
	if starts < 0 {
		starts = x
	}
	return b.String(), starts, x
}

// ends returns the two ends of the selection from the top, and the leftmost column of either.
func (s *selection) ends() (first, last spot, left int) {
	first, last = s.from, s.to
	if last.before(first) {
		first, last = last, first
	}
	return first, last, min(first.x, last.x)
}

// taken calls do for the rows of the selection in one part of the detail, which has so many, with
// the columns that are selected.
func (s *selection) taken(said bool, rows int, do func(row, from, to int)) {
	first, last, _ := s.ends()
	from, to := 0, rows-1
	if said && !first.said {
		from = s.reached
	}
	if first.said == said {
		from = first.row
	} else if first.said {
		return
	}
	if last.said == said {
		to = min(to, last.row)
	} else if said {
		return
	}
	for row := from; row <= to; row++ {
		starts, ends := 0, math.MaxInt
		if first == (spot{said, row, first.x}) {
			starts = first.x
		}
		if last == (spot{said, row, last.x}) {
			ends = last.x + 1
		}
		do(row, starts, ends)
	}
}

// leavesOut reports whether a row over the message is that of the buttons, or the empty one before it,
// and the selection only goes past them. One that begins on the buttons has their text.
func (s *selection) leavesOut(d detailDrawing, row int) bool {
	if s.card != nil || !s.from.said && s.from.row == d.buttons {
		return false
	}
	return row == d.buttons || row == d.buttons-1 && len(d.over[row]) == 0
}

// text returns what is selected in a drawing of the detail, and whether a line of it lacks its middle,
// see claude.IsCut. It is the text and not its layout: rows that a line was wrapped into are one line,
// code is as Claude wrote it, and between the parts of a row over the message is one space. A table
// has a tab between two cells.
func (s *selection) text(d detailDrawing) (text string, isCut bool) {
	var lines, asides []string
	_, _, left := s.ends()
	add := func(r textRow, from, to int, said bool) {
		if r.rule {
			return
		}
		part, aside := r.part(r.bounds(from, to, left, said))
		if !said && !r.code {
			part, aside = strings.Join(strings.Fields(part), " "), strings.Join(strings.Fields(aside), " ")
		}
		if n := len(lines); n > 0 && r.goesOn {
			lines[n-1] += r.after + part
			return
		}
		lines, asides = append(lines, part), append(asides, aside)
	}
	s.taken(false, len(d.over), func(row, from, to int) {
		if s.leavesOut(d, row) {
			return
		}
		r := readRow(d.over[row])
		if s.card == nil && ansi.StringWidth(r.text) > d.room {
			r.source, r.dots = r.text, max(1, d.room-len("..."))
		}
		if row == d.nameAt && d.name != "" {
			r.source, r.dots = d.name, r.aside-len("...")
		}
		add(r, from, to, false)
	})

	tables := s.pickedOf(d)
	var begun *table // whose cell the last line has some of
	s.taken(true, len(d.all), func(row, from, to int) {
		of := d.rows[row]
		isCut = isCut || claude.IsCut(d.message[of.line])
		switch p, isLeft := tables[of.in]; {
		case of.in == nil:
			add(readRow(d.all[row]).of(of.source), from, to, true)
		case isLeft && !p.inCell():
			lines = append(lines, p.text(of.in)...)
			asides = append(asides, make([]string, len(lines)-len(asides))...)
			delete(tables, of.in)
		case isLeft:
			for _, c := range of.cells {
				if c.col != p.from {
					continue
				}
				starts, ends := of.bounds(p, from, to)
				part, _, _ := between(c.text, starts-c.at, ends-c.at)
				if begun == of.in && c.goesOn {
					lines[len(lines)-1] += c.after + part
					continue
				}
				begun = of.in
				lines, asides = append(lines, part), append(asides, "")
			}
		}
	})
	for i, aside := range asides {
		if aside != "" {
			lines[i] = strings.TrimLeft(lines[i]+" "+aside, " ")
		}
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n"), isCut
}

// showSelected marks what the user selects in the lines of the detail, of a card or of a message, which
// have so many columns before their text.
func (m model) showSelected(d detailDrawing, edge int) {
	if m.copying == nil || m.copying.isNone() {
		return
	}
	_, _, left := m.copying.ends()
	mark := func(y, from, to int) {
		line := d.lines[y]
		text, starts, ends := between(ansi.Strip(line), from+edge, min(to, math.MaxInt-edge)+edge)
		if to > from && text != "" {
			d.lines[y] = ansi.Truncate(line, starts, "") + lipgloss.NewStyle().Reverse(true).Render(text) + ansi.TruncateLeft(line, ends, "")
		}
	}
	m.copying.taken(false, len(d.over), func(row, from, to int) {
		if m.copying.leavesOut(d, row) {
			return
		}
		from, to = readRow(d.over[row]).bounds(from, to, left, false)
		mark(row, from, to)
	})
	tables := m.copying.pickedOf(d)
	m.copying.taken(true, len(d.all), func(row, from, to int) {
		y := d.said + row - d.top
		if y < d.said || y >= len(d.lines) {
			return
		}
		if of := d.rows[row]; of.in != nil {
			from, to = of.bounds(tables[of.in], from, to)
		} else {
			from, to = readRow(d.all[row]).bounds(from, to, left, true)
		}
		mark(y, from, to)
	})
}
