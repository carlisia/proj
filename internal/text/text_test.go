package text

import "testing"

// Text from outside is shown as one line, with nothing in it for a terminal to obey.
func TestOneLine(t *testing.T) {
	for text, want := range map[string]string{
		"two  words\n and\tmore":                   "two words and more",
		"red \x1b[31mink\x1b[0m":                   "red ink",
		"a title \x1b]0;evil\a ends":               "a title ends",
		"bell\aname":                               "bell name",
		"shift\x0eout":                             "shift out",
		"back\b\bspace":                            "back space",
		"del\x7fete":                               "del ete",
		"c1 csi \u009b31mred":                      "c1 csi 31mred",
		"next\u0085line":                           "next line",
		"rm \u202egnp.x\u202c \u2067a\u2069\u200f": "rm gnp.x a",
		"a joined \U0001f469\u200d\U0001f4bb":      "a joined \U0001f469\u200d\U0001f4bb",
	} {
		if got := OneLine(text); got != want {
			t.Errorf("%q becomes %q; want %q", text, got, want)
		}
	}
}
