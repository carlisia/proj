package claude

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The time to read a text of a session grows with its length, and not with the square of it: any of
// these is a line that Claude or a tool can write.
func TestLongLinesTakeNoLonger(t *testing.T) {
	for name, text := range map[string]string{
		"marks that nothing opens":    strings.Repeat("}*", 120_000),
		"marks that nothing closes":   strings.Repeat("_** ", 60_000),
		"backticks without a partner": strings.Repeat("\\``", 60_000),
	} {
		start := time.Now()
		Inline(text, nil)
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s: it took %v", name, took)
		}
	}
}

// Asides within one another say nothing to the user, as deep as anybody writes them. Deeper ones are
// text: each layer takes one more reading of the line.
func TestGistAsidesInAsides(t *testing.T) {
	deep := strings.Repeat("(so ", maxAsides-1) + "is it?" + strings.Repeat(")", maxAsides-1)
	if line, asks := gist("It is done. " + deep); asks {
		t.Errorf("it asks %q", line)
	}
	if left := heard(strings.Repeat("(", 2*maxAsides) + strings.Repeat(")", 2*maxAsides)); len(left) != 2*maxAsides {
		t.Errorf("%d brackets are left", len(left))
	}
}

// A path that is too long for a Mac is of no directory, and what is relative to it of none either.
func TestDirsInTooLong(t *testing.T) {
	long := "/" + strings.Repeat("a", maxPath-2)
	if got := dirsIn("cd "+long, "/work"); !slices.Equal(got, []string{long}) {
		t.Errorf("the longest path is not one of %d", len(got))
	}
	if got := dirsIn("cd "+long+"a; cd b; cd /c", "/work"); !slices.Equal(got, []string{"/c"}) {
		t.Errorf("got %q", got)
	}
}
