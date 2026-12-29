package claude

import (
	"slices"
	"testing"
)

func TestInline(t *testing.T) {
	text := func(s string) Run { return Run{Text: s} }
	em := func(s string) Run { return Run{Text: s, Emph: true} }
	strong := func(s string) Run { return Run{Text: s, Strong: true} }
	code := func(s string) Run { return Run{Text: s, Code: true} }
	for line, want := range map[string][]Run{
		"":            nil,
		"plain words": {text("plain words")},

		// What one mark sets off, with either mark.
		"*(text)*":                      {em("(text)")},
		"_text_":                        {em("text")},
		"Done. _(More on that later.)_": {text("Done. "), em("(More on that later.)")},
		"a *slanted* word, and _one_.":  {text("a "), em("slanted"), text(" word, and "), em("one"), text(".")},
		"(*see below*)":                 {text("("), em("see below"), text(")")},
		`"*quoted*"`:                    {text(`"`), em("quoted"), text(`"`)},
		"*Really?* Yes.":                {em("Really?"), text(" Yes.")},

		// Two marks make strong, three do both, and one kind holds the other.
		"**Next:** go":             {strong("Next:"), text(" go")},
		"**Note**: fine":           {strong("Note"), text(": fine")},
		"***both***":               {{Text: "both", Strong: true, Emph: true}},
		"*a **b** c*":              {em("a "), {Text: "b", Strong: true, Emph: true}, em(" c")},
		"**a _b_ c**":              {strong("a "), {Text: "b", Strong: true, Emph: true}, strong(" c")},
		"_*both*_":                 {{Text: "both", Emph: true}},
		"**bold** and *slanted*":   {strong("bold"), text(" and "), em("slanted")},
		"*a **b* c**":              {em("a **b"), text(" c**")},
		"**bold*":                  {text("**bold*")},
		"an *open one, and _other": {text("an *open one, and _other")},

		// The mark of a list, and marks that stand alone.
		"* one item":        {text("* one item")},
		"- one item":        {text("- one item")},
		"* *one* item":      {text("* "), em("one"), text(" item")},
		"5 * 3 * 2 is 30":   {text("5 * 3 * 2 is 30")},
		"2*3*4 and x**2":    {text("2*3*4 and x**2")},
		"*args and **kw":    {text("*args and **kw")},
		"a line of ****":    {text("a line of ****")},
		"rated *** by many": {text("rated *** by many")},

		// Names, and globs.
		"snake_case_name":              {text("snake_case_name")},
		"read_file and write_file":     {text("read_file and write_file")},
		"__init__ and __main__":        {text("__init__ and __main__")},
		"_private and other_":          {em("private and other")},
		"_private, and file_name":      {text("_private, and file_name")},
		"apply 0*.patch":               {text("apply 0*.patch")},
		"*.go and *.md":                {text("*.go and *.md")},
		"see *foo and 0*.patch":        {text("see *foo and 0*.patch")},
		"in *docs*/ and the *board*'s": {text("in *docs*/ and the *board*'s")},

		// Code is taken as it is, and its marks set nothing off.
		"run `go test ./...` now":    {text("run "), code("go test ./..."), text(" now")},
		"`a*b` and `c_d_e`":          {code("a*b"), text(" and "), code("c_d_e")},
		"*see `x*y`*":                {em("see "), {Text: "x*y", Emph: true, Code: true}},
		"**`code`**":                 {{Text: "code", Strong: true, Code: true}},
		"`` a`b `` is one":           {code("a`b"), text(" is one")},
		"an open ` and *more*":       {text("an open ` and "), em("more")},
		"`one``two`":                 {code("one``two")},
		"` ` is a space":             {code(" "), text(" is a space")},
		"*a `b* c` d*":               {em("a "), {Text: "b* c", Emph: true, Code: true}, em(" d")},
		"`*not slanted*` but *this*": {code("*not slanted*"), text(" but "), em("this")},

		// A backslash makes a mark plain.
		`0\*.patch and \_x\_`: {text("0*.patch and _x_")},
		`a \*plain\* star`:    {text("a *plain* star")},
		"a \\`tick\\` too":    {text("a `tick` too")},
		`C:\dir\file`:         {text(`C:\dir\file`)},
	} {
		if got := Inline(line); !slices.Equal(got, want) {
			t.Errorf("%q:\n got %+v\nwant %+v", line, got, want)
		}
	}
}

// A line of one-line text has no marks left.
func TestPlainHasNoMarks(t *testing.T) {
	for line, want := range map[string]string{
		"## **Done.** See [the log](x)":         "Done. See the log",
		"- *(an aside)* and `code`":             "(an aside) and code",
		"1. _first_, then snake_case":           "first, then snake_case",
		"apply 0*.patch from `data/`":           "apply 0*.patch from data/",
		"**Next:** *wait* for the **build**.":   "Next: wait for the build.",
		"> - [x] **Done**":                      "Done",
		"2) **~/notes** and **/proj**":          "~/notes and /proj",
		"see ![the chart](c.png), ~~not b~~":    "see the chart, not b",
		"look in **/node_modules/** and src/**": "look in **/node_modules/** and src/**",
		"list **/*.go and **/*.md":              "list **/*.go and **/*.md",
	} {
		if got := Plain(line); got != want {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}
}
