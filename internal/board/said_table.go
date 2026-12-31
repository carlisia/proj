package board

import (
	"cmp"
	"image/color"
	"math"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

const (
	tableGap = 2 // the columns between two columns of a table

	// minColumn is the least width that a column gives way to: most words fit in it whole. A table
	// that needs a narrower one has the cells of a row one under another.
	minColumn = 12

	// cellHang is how far in a cell goes on there, under its heading.
	cellHang = 2
)

// table is a table of a message, as it is copied.
type table struct {
	cells  [][]string // the text of each cell, the heading first
	starts []int      // the column that each one starts in, or none where they are one under another
}

// tableRow is what a row of the detail shows of a table. A row of none has no table.
type tableRow struct {
	in    *table
	row   int       // of the table, with the heading at 0
	col   int       // of the cell that the row is of, where they are one under another
	cells []cellRow // none in a row that parts others
}

// cellRow is what a row of the detail shows of a cell.
type cellRow struct {
	textRow
	col, at int // which cell it is, and the column that the text starts in
}

// layTable lays a table out in a width, from a column on. The columns are as wide as their widest
// cells. Where that is too wide the widest give way, and an empty line parts the rows.
func layTable(t claude.Table, edge, width int, band color.Color, refs claude.Refs) (lines [][]span, rows []tableRow) {
	drawn := &table{}
	cells := make([][][]span, len(t.Rows))
	natural := make([]int, len(t.Aligns))
	for r, row := range t.Rows {
		style := normal
		if r == 0 {
			style = bold
		}
		texts := make([]string, len(row))
		for c, cell := range row {
			spans := dressed(cell, style, band, refs)
			texts[c] = textOf(oneLine(spans))
			cells[r] = append(cells[r], spans)
			for _, part := range segments(spans) {
				natural[c] = max(natural[c], spanWidth(part))
			}
		}
		drawn.cells = append(drawn.cells, texts)
	}
	widths := columnWidths(natural, width-edge)
	if widths == nil {
		return layCells(drawn, cells, edge, width)
	}
	end := edge
	for _, w := range widths {
		drawn.starts = append(drawn.starts, end)
		end += w + tableGap
	}
	add := func(r int, line []span, cells []cellRow) {
		lines, rows = append(lines, line), append(rows, tableRow{in: drawn, row: r, cells: cells})
	}
	parted := !slices.Equal(widths, natural)
	for r, row := range cells {
		if parted && r > 1 {
			add(r-1, nil, nil)
		}
		wrapped, high := make([][][]span, len(row)), 1
		for c, spans := range row {
			if len(spans) > 0 {
				wrapped[c] = wrapSpans(spans, widths[c])
				high = max(high, len(wrapped[c]))
			}
		}
		for y := range high {
			var line []span
			var shown []cellRow
			x := 0
			for c, w := range widths {
				if y >= len(wrapped[c]) {
					continue
				}
				part, at := wrapped[c][y], drawn.starts[c]
				switch free := w - spanWidth(part); t.Aligns[c] {
				case claude.Right:
					at += free
				case claude.Center:
					at += free / 2
				}
				// Some emoji are wider in two styles than in one, and then the cell before ends past at.
				line = append(append(line, span{strings.Repeat(" ", max(0, at-x)), normal}), part...)
				x = at + spanWidth(part)
				shown = append(shown, cellRow{readRow(part), c, at})
			}
			add(r, line, shown)
		}
		if r == 0 {
			add(r, []span{{strings.Repeat(" ", edge), normal}, {strings.Repeat("\u2500", end-tableGap-edge), dim}}, nil)
		}
	}
	return lines, rows
}

// columnWidths returns the widths of the columns of a table with a room for all of them, or none
// where one would have to be narrower than minColumn.
func columnWidths(natural []int, room int) []int {
	order := make([]int, len(natural))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(natural[a], natural[b]) })
	room -= tableGap * (len(natural) - 1)
	widths := make([]int, len(natural))
	for i, c := range order {
		share := room / (len(order) - i)
		if natural[c] > share && share < minColumn {
			return nil
		}
		widths[c] = min(natural[c], share)
		room -= widths[c]
	}
	return widths
}

// layCells lays the rows of a table out as their cells one under another, each after its heading. An
// empty line parts the rows. A table that is a heading alone has the cells of that.
func layCells(drawn *table, cells [][][]span, edge, width int) (lines [][]span, rows []tableRow) {
	add := func(r, c int, line []span, cells ...cellRow) {
		lines, rows = append(lines, line), append(rows, tableRow{drawn, r, c, cells})
	}
	for r, row := range cells {
		if r == 0 && len(cells) > 1 {
			continue
		}
		if len(lines) > 0 {
			add(r-1, len(row)-1, nil)
		}
		for c, spans := range row {
			label := 0
			if heading := drawn.cells[0][c]; r > 0 && heading != "" {
				parts := ": "
				if strings.HasSuffix(heading, ":") {
					parts = " "
				}
				spans = slices.Concat(oneLine(cells[0][c]), []span{{parts, bold}}, spans)
				label = lipgloss.Width(heading) + len(parts)
			}
			if len(spans) == 0 {
				continue
			}
			at := edge
			for _, part := range wrapSpans(spans, max(1, width-edge-cellHang)) {
				shown := cellRow{readRow(part), c, at}
				label = max(0, label-len(shown.after))
				shown.own = min(label, spanWidth(part))
				shown.labelled = label > 0
				label -= shown.own
				add(r, c, append([]span{{strings.Repeat(" ", at), normal}}, part...), shown)
				at = edge + cellHang
			}
		}
	}
	return lines, rows
}

// colAt returns the cell that a column of the detail is in, or is after.
func (r tableRow) colAt(x int) int {
	if len(r.in.starts) == 0 {
		return r.col
	}
	col := 0
	for i, start := range r.in.starts {
		if x >= start {
			col = i
		}
	}
	return col
}

// picked is what a selection takes of a table: the text that it went over in one cell, some cells of
// one row whole, or some rows whole.
type picked struct {
	first, last int // of the rows
	from, to    int // of the cells
}

func (p picked) inCell() bool { return p.first == p.last && p.from == p.to }

// pickedOf returns what the selection takes of each table of the message.
func (s *selection) pickedOf(d detailDrawing) map[*table]picked {
	all := map[*table]picked{}
	s.taken(true, len(d.all), func(row, from, to int) {
		r := d.rows[row]
		if r.in == nil {
			return
		}
		p, has := all[r.in]
		if !has {
			p.first, p.from = r.row, r.colAt(from)
		}
		p.last, p.to = r.row, r.colAt(to-1)
		all[r.in] = p
	})
	for t, p := range all {
		p.from, p.to = min(p.from, p.to), max(p.from, p.to)
		if p.first < p.last {
			p.from, p.to = 0, len(t.cells[0])-1
		}
		all[t] = p
	}
	return all
}

// text returns the cells that are taken whole, with a tab between two of them. Rows whose cells are
// one under another have their headings first.
func (p picked) text(t *table) []string {
	var lines []string
	if len(t.starts) == 0 && 0 < p.first && p.first < p.last {
		lines = append(lines, strings.Join(t.cells[0], "\t"))
	}
	for _, row := range t.cells[p.first : p.last+1] {
		lines = append(lines, strings.Join(row[p.from:p.to+1], "\t"))
	}
	return lines
}

// bounds returns the columns that a selection takes of a row, given those that the pointer went over.
// The heading before a cell is among them for whole rows, and where the pointer was over it.
func (r tableRow) bounds(p picked, from, to int) (starts, ends int) {
	starts = math.MaxInt
	for _, c := range r.cells {
		if c.col < p.from || c.col > p.to {
			continue
		}
		a, b := c.at, c.at+ansi.StringWidth(strings.TrimRight(c.text, " "))
		switch {
		case p.inCell():
			a, b = max(a, from), min(b, to)
		case p.first == p.last:
			a += c.own
		}
		starts, ends = min(starts, a), b
	}
	return starts, ends
}
