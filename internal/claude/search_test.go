package claude

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// lastIndex finds what bytes.LastIndex does, wherever the edges of its parts fall.
func TestLastIndex(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for _, mark := range [][]byte{markStart, sentMark, []byte(recordMark), []byte("aab")} {
		for size := range 3 * len(mark) {
			text := bytes.Repeat(mark, 3)[:size]
			if got, want := lastIndex(text, mark), bytes.LastIndex(text, mark); got != want {
				t.Errorf("%q in %q: %d, want %d", mark, text, got, want)
			}
		}
		for range 300 {
			// Pieces of the mark, so that much of the text starts as it does.
			text := make([]byte, 0, 3*lastPart)
			for whole := random.IntN(400); len(text) < cap(text)-len(mark); {
				end := 1 + random.IntN(len(mark)-1)
				if random.IntN(400) == whole {
					end = len(mark)
				}
				text = append(text, mark[:end]...)
			}
			if got, want := lastIndex(text, mark), bytes.LastIndex(text, mark); got != want {
				t.Fatalf("%q: %d, want %d", mark, got, want)
			}
		}
		// One mark, across each edge of a part and beside it.
		for at := range 2*lastPart + 2*len(mark) {
			text := bytes.Repeat([]byte("."), 2*lastPart+3*len(mark))
			copy(text[at:], mark)
			if got := lastIndex(text, mark); got != at {
				t.Fatalf("%q at %d: %d", mark, at, got)
			}
		}
	}
}
