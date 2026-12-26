package board

// drawn is the board as it was last drawn. While a session works, the spinner turns several
// times a second and nothing else on the board changes, so a turn puts the next character
// where the spinner is and leaves the rest of the text as it is.
type drawn struct {
	text  string // empty when the board has changed since it was drawn
	frame int    // of the spinner in text
	spots []int  // where the spinner's character is in text
	known bool   // whether spots has been found, by comparing two frames
}

// changed makes the next draw a whole one.
func (d *drawn) changed() { *d = drawn{} }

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
	was, is := spinner[d.frame%len(spinner)][0], spinner[m.frame%len(spinner)][0]
	if d.text != "" && d.known {
		text := []byte(d.text)
		for _, at := range d.spots {
			text[at] = is
		}
		d.text, d.frame = string(text), m.frame
		return d.text
	}
	text := m.render()
	if d.text != "" && was != is {
		d.spots, d.known = turned(d.text, text, was, is)
	}
	d.text, d.frame = text, m.frame
	return text
}

// turned returns where two drawings of the board differ, when they differ only by the
// spinner's character: was in the first, is in the second.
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
