package board

// drawn is the board as it was last drawn. While a session works, the spinner turns several
// times a second and nothing else changes but the pulse, so a turn puts the next character
// of each where it is and leaves the rest of the text as it is.
type drawn struct {
	text  string // empty when the board has changed since it was drawn
	frame int    // of the spinner in text
	spots []int  // where the spinner's character is in text
	beats []int  // where the character of the pulse is in text
	known bool   // whether spots and beats have been found, by comparing two frames
	tried bool   // whether they were looked for in text
}

// changed makes the next draw a whole one.
func (d *drawn) changed() { *d = drawn{} }

// draw returns the board for the model's frame of the spinner. The board is rendered whole
// after a change and at the first turn after it, which is where the marks are found.
func (m model) draw() string {
	d := m.drawn
	if d == nil {
		return m.render()
	}
	if d.text != "" && d.frame == m.frame {
		return d.text
	}
	if d.text != "" && !d.tried {
		// The marks are where the board differs from itself at a turn when the spinner and the
		// pulse are both other characters than in the text.
		then, later := m, m
		then.frame, later.frame = d.frame, d.frame+pulsePace
		d.spots, d.beats, d.known = turned(d.text, later.render(), then.marks(), later.marks())
		d.tried = true
	}
	if d.text != "" && d.known {
		text, is := []byte(d.text), m.marks()
		for _, at := range d.spots {
			text[at] = is[0]
		}
		for _, at := range d.beats {
			text[at] = is[1]
		}
		d.text, d.frame = string(text), m.frame
		return d.text
	}
	*d = drawn{text: m.render(), frame: m.frame}
	return d.text
}

// marks returns the characters of the spinner and of the pulse at the model's frame.
func (m model) marks() [2]byte {
	return [2]byte{spinner[m.frame%len(spinner)][0], m.beat()[0]}
}

// turned returns where two drawings of the board differ, when they differ only by the
// character of each mark: was in the first, is in the second.
func turned(first, second string, was, is [2]byte) (spots, beats []int, only bool) {
	if len(first) != len(second) {
		return nil, nil, false
	}
	for i := range len(first) {
		switch {
		case first[i] == second[i]:
		case first[i] == was[0] && second[i] == is[0]:
			spots = append(spots, i)
		case first[i] == was[1] && second[i] == is[1]:
			beats = append(beats, i)
		default:
			return nil, nil, false
		}
	}
	return spots, beats, true
}
