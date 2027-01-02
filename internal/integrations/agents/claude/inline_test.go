package claude

import (
	"slices"
	"testing"
)

func TestInline(t *testing.T) {
	text := func(s string) Run { return Run{Text: s} }
	em := func(s string) Run { return Run{Text: s, Emph: true} }
	strong := func(s string) Run { return Run{Text: s, Strong: true} }
	link := func(s string) Run { return Run{Text: s, Link: true} }
	struck := func(s string) Run { return Run{Text: s, Struck: true} }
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

		// Links show their text, or else their address.
		"see [the log](x.md) now":              {text("see "), link("the log"), text(" now")},
		`a [b](<x y> "A title") c`:             {text("a "), link("b"), text(" c")},
		"[](https://a.io/b)":                   {link("https://a.io/b")},
		"![the chart](c.png)":                  {link("the chart")},
		"![](c.png)":                           {link("c.png")},
		"<https://a.io/b_c_d>, <mailto:a@b.c>": {link("https://a.io/b_c_d"), text(", "), link("mailto:a@b.c")},
		"at https://a.io/w_(x)_y?q=1&amp;r.":   {text("at "), link("https://a.io/w_(x)_y?q=1&amp;r"), text(".")},
		"(HTTP://a.io/x) and https:// too":     {text("("), link("HTTP://a.io/x"), text(") and https:// too")},
		"**[bold](x)** and [*em* `c`](y)": {
			{Text: "bold", Strong: true, Link: true}, text(" and "), {Text: "em", Emph: true, Link: true}, link(" "),
			{Text: "c", Code: true, Link: true},
		},
		"[a [b] c](x)":                     {link("a [b] c")},
		"[one][1], [One][], [two][2]":      {link("one"), text(", "), link("One"), text(", [two][2]")},
		"array[0](x) and rows[i][j]":       {text("array[0](x) and rows[i][j]")},
		"f()[0](x), and [x] or [ ] (here)": {text("f()[0](x), and [x] or [ ] (here)")},
		"[a](b c) and [a](":                {text("[a](b c) and [a](")},
		`\[a](b) and \<https://a.io>`:      {text("[a](b) and <"), link("https://a.io"), text(">")},

		// Struck text has two tildes on either side.
		"~~old~~ new":                    {struck("old"), text(" new")},
		"~~~/old/path~~, ~/a and ~5 ~ 6": {text("~~~/old/path~~, ~/a and ~5 ~ 6")},
		"~~/old/path~~ to ~/code":        {struck("/old/path"), text(" to ~/code")},
		"a ~~ b ~~ c, and ~x~":           {text("a ~~ b ~~ c, and ~x~")},
		"**~~both~~**":                   {{Text: "both", Strong: true, Struck: true}},

		// Entities, breaks, and tags that are none.
		"a &amp;&lt;b&gt; &quot;c&quot; &#39;d&#39;&nbsp;e": {text("a &<b> \"c\" 'd'\u00a0e")},
		"&amp;amp; &copy; R&D; a & b":                       {text("&amp; &copy; R&D; a & b")},
		"*&lt;name&gt;*":                                    {em("<name>")},
		"one <br> two<BR/>three":                            {text("one"), {Text: "\n", Break: true}, text("two"), {Text: "\n", Break: true}, text("three")},
		"cp <from> <to>, a < b > c":                         {text("cp <from> <to>, a < b > c")},
		"`&amp; <br> [a](b) ~~c~~`":                         {code("&amp; <br> [a](b) ~~c~~")},
		`\&amp; \~~a~~ \# \!`:                               {text("&amp; ~~a~~ # !")},
	} {
		if got := Inline(line, Refs{"1": true, "one": true}); !slices.Equal(got, want) {
			t.Errorf("%q:\n got %+v\nwant %+v", line, got, want)
		}
	}
}

// A line of one-line text has no marks left.
func TestPlainHasNoMarks(t *testing.T) {
	for line, want := range map[string]string{
		"## **Done.** See [the log](x)":               "Done. See the log",
		"- *(an aside)* and `code`":                   "(an aside) and code",
		"1. _first_, then snake_case":                 "first, then snake_case",
		"apply 0*.patch from `data/`":                 "apply 0*.patch from data/",
		"**Next:** *wait* for the **build**.":         "Next: wait for the build.",
		"> - [x] **Done**":                            "Done",
		"2) **~/notes** and **/rex-proj-checkpoint**": "~/notes and /rex-proj-checkpoint",
		"see ![the chart](c.png), ~~not b~~":          "see the chart, not b",
		"look in **/node_modules/** and src/**":       "look in **/node_modules/** and src/**",
		"a &lt;b&gt;<br>c, ~~/d~~":                    "a <b> c, /d",
		"list **/*.go and **/*.md":                    "list **/*.go and **/*.md",
	} {
		if got := Plain(line); got != want {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}
}
