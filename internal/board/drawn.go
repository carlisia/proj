package board

import "time"

// drawn is the board as it was last drawn. While a session works, the spinner turns several
// times a second and nothing else changes, so a turn puts its next character where it is and
// leaves the rest of the text as it is.
type drawn struct {
	text  string // empty when the board has changed since it was drawn
	frame int    // of the spinner in text
	spots []int  // where the spinner's character is in text
	known bool   // whether spots have been found, by comparing two frames
	tried bool   // whether they were looked for in text
	laid  laid   // which the board keeps when it changes

	// at is when text was drawn: the ages in it are of that time.
	at time.Time

	// margin is the scroll bar in the margin at the right of the board, over the lines of text.
	margin bar
}

// changed makes the next draw a whole one.
func (d *drawn) changed() { *d = drawn{laid: d.laid} }

// draw returns the board for the model's frame of the spinner. The board is rendered whole
// after a change and at the first turn after it, which is where the spinner is found.
func (m model) draw() string {
	d := m.drawn
	if d == nil {
		return m.render()
	}
	if d.text != "" && d.frame == m.frame {
		return d.text
	}
	if d.text != "" && !d.tried {
		// The spinner is where the board differs from itself at the next turn. Both are of one
		// time, or an age that went on to its next second would differ as well.
		then, later := m, m
		then.frame, later.frame = d.frame, d.frame+1
		later.clock = d.at
		d.spots, d.known = turned(d.text, later.render(), then.mark(), later.mark())
		d.tried = true
	}
	if d.text != "" && d.known {
		text := []byte(d.text)
		for _, at := range d.spots {
			text[at] = m.mark()
		}
		d.text, d.frame = string(text), m.frame
		return d.text
	}
	m.clock = time.Now()
	text := m.render() // which can lay a message out
	*d = drawn{text: text, at: m.clock, frame: m.frame, laid: d.laid, margin: d.margin}
	return d.text
}

// mark returns the character of the spinner at the model's frame.
func (m model) mark() byte { return spinner[m.frame%len(spinner)][0] }

// turned returns where two drawings of the board differ, when they differ only by the
// character of the spinner: was in the first, is in the second.
func turned(first, second string, was, is byte) (spots []int, only bool) {
	if len(first) != len(second) {
		return nil, false
	}
	for i := range len(first) {
		if first[i] == second[i] {
			continue
		}
		if first[i] != was || second[i] != is {
			return nil, false
		}
		spots = append(spots, i)
	}
	return spots, true
}
