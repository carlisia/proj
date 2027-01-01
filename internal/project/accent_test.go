package project

import (
	"slices"
	"testing"
)

// A category whose name starts with an accented letter is beside the ones of the plain letter, as
// in a dictionary, and not after all of them.
func TestCategoriesAreInTheOrderOfADictionary(t *testing.T) {
	want := []string{"alpha", "Ärzte", "Ática", "Beta", "Café", "éclair", "Étude", "personal", "work", "zoo", "Zürich"}
	root := filed(t, "zoo", "Zürich", "work", "Étude", "éclair", "Café", "Beta", "Ática", "Ärzte", "personal", "alpha")
	if got, err := Categories(root); err != nil || !slices.Equal(got, want) {
		t.Errorf("Categories = %q, %v\nwant         %q", got, err, want)
	}
}

// A disk can list an accented letter as the letter and then its accent, where a keyboard types one
// character. A word finds the name in either spelling, and so does a category.
func TestAWordFindsANameHoweverItsAccentIsSpelled(t *testing.T) {
	const apart, one = "c\u0327", "\u00e7"
	for name, tt := range map[string]struct {
		category, project string
		terms             []string
		named             string
	}{
		"the disk has the accent apart": {"Orc\u0327a", "P-028 Or" + apart + "amento", []string{"or" + one + "amento"}, "P-028 Or" + one + "amento"},
		"the word has the accent apart": {"Or\u00e7a", "P-028 Or" + one + "amento", []string{"OR" + apart + "AMENTO"}, "p-028 or" + apart + "amento"},
		"with its category":             {"Orc\u0327a", "P-028 Or" + apart + "amento", []string{"or\u00e7a/" + one + "a"}, "Or\u00e7a/P-028 Or" + one + "amento"},
	} {
		p := Project{Category: tt.category, Name: tt.project}
		if !p.Matches(tt.terms) {
			t.Errorf("%s: %q does not match %q", name, tt.terms, p.FullName())
		}
		if !p.Named(tt.named) {
			t.Errorf("%s: %q is not the whole name of %q", name, tt.named, p.FullName())
		}
		if p.Matches([]string{"orcamento"}) || p.Matches([]string{"orca/"}) {
			t.Errorf("%s: a word without the accent matches %q", name, p.FullName())
		}
	}
}
