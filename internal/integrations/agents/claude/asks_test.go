package claude

import (
	"strings"
	"testing"
)

func TestGistAsks(t *testing.T) {
	fence := "```"
	for name, tt := range map[string]struct {
		message string
		want    string // the line that asks, or "" when the message asks nothing
	}{
		"a closing question":               {"Built it.\n\nShall I open a PR?", "Shall I open a PR?"},
		"a question before a closing line": {"The page is up.\n\nDo you want the blue one?\n\nI left the old one in place.", "Do you want the blue one?"},
		"a question with a quip after it":  {"Do you want the blue one? _(Say yes.)_", "Do you want the blue one? (Say yes.)"},
		"a question in a quoted line":      {"> Which name do you want?", "Which name do you want?"},
		"a question after an aside":        {"The bed is dug. *(Mud. Everywhere.)* Shall I plant the roses?", "The bed is dug. (Mud. Everywhere.) Shall I plant the roses?"},
		"a request after an aside":         {"The bed is dug. _(Mud. Everywhere.)_ Tell me which roses you want.", "The bed is dug. (Mud. Everywhere.) Tell me which roses you want."},
		"bold text after an aside":         {"*(Mud. Everywhere.)* **If you agree**, I'll plant the roses.", "(Mud. Everywhere.) If you agree, I'll plant the roses."},
		"a question that ends in a quote":  {"Shall I call it \"final\"?", "Shall I call it \"final\"?"},
		"tell me which":                    {"Both builds pass.\n\nTell me which colour you want.", "Tell me which colour you want."},
		"tell me when":                     {"Run the installer and tell me when it's done.", "Run the installer and tell me when it's done."},
		"tell me, and I'll":                {"Once you've signed in, tell me and I'll go on.", "Once you've signed in, tell me and I'll go on."},
		"let me know what":                 {"Let me know what the page should say.", "Let me know what the page should say."},
		"say the word":                     {"My pick is the second; say the word and I'll build it.", "My pick is the second; say the word and I'll build it."},
		"if you agree":                     {"If you agree, I'll draw the map.", "If you agree, I'll draw the map."},
		"if you're happy with it":          {"If you’re happy with the wording, I'll send it.", "If you’re happy with the wording, I'll send it."},
		"still waiting on you":             {"**Still waiting on you:** the photo of the cat.", "Still waiting on you: the photo of the cat."},
		"waiting for your approval":        {"The recipe page is waiting for your approval.", "The recipe page is waiting for your approval."},
		"a question that is still open":    {"One question from Monday is still open: tea or coffee.", "One question from Monday is still open: tea or coffee."},
		"a heading and its first item":     {"Done.\n\n**Waiting for you:**\n- The name of the boat.", "Waiting for you: The name of the boat."},
		"a question wins over a request":   {"Do you want the blue one?\n\nTell me when you're back.", "Do you want the blue one?"},
		"a numbered item with a bracket":   {"Next:\n\n1) If you agree, I'll draw the map.", "If you agree, I'll draw the map."},
		"a task to tick off":               {"Next:\n\n- [ ] If you agree, I'll draw the map.", "If you agree, I'll draw the map."},
		"the later of two questions":       {"Is the name right?\n\nAnd is the port right?", "And is the port right?"},
		"e.g. ends no sentence":            {"Shall I add more, e.g. the prices?", "Shall I add more, e.g. the prices?"},

		"a report":                       {"All 12 tests pass.", ""},
		"an offer":                       {"It is green now.\n\nTell me if you'd rather have it in blue.", ""},
		"an offer after another reading": {"If you meant the other cat, tell me and I'll swap the photo.", ""},
		"what I could do":                {"I can add the prices if you tell me which shop.", ""},
		"what a check will tell":         {"Tonight's run will tell me whether the timer works.", ""},
		"waiting for something else":     {"I'm waiting for the tests.", ""},
		"a word about waiting":           {"A row moves when it goes from running to waiting for you.", ""},
		"a question long before the end": {"Why two files?\n\nOne holds the rules.\n\nThe other holds the tests.\n\nBoth are short.\n\nThat is all.", ""},
		"a question in code":             {"Run `git status` and you'll see `?? new.txt` in the list.", ""},
		"a question in a fenced block":   {"The output:\n\n" + fence + "\nReady?\ncontinue? y\n" + fence + "\n\nIt stopped there.", ""},
		"a question in brackets":         {"Fixed. (Who writes a loop like that?) It runs now.", ""},
		"a question in slanted text":     {"Fixed. _Who writes a loop like that?_ It runs now.", ""},
		"a question in a slanted aside":  {"Fixed. _(Turns out \"are you sure?\" was the bug.)_", ""},
		"a quoted question":              {"It still waits on \"What does the playbook look like?\" and one more.", ""},
		"one word":                       {"Save, then run it again. Stuck? Read the notes.", ""},
		"a command of the user's to run": {"Next is the copy:\n\n" + fence + "\n! sh copy-photos.sh\n" + fence + "\n\nIt takes a minute.", ""},
		"a name with underscores":        {"I renamed read_file and write_file. Nothing else changed.", ""},
		"nothing but a fenced block":     {fence + "\nls?\n" + fence, ""},
	} {
		t.Run(name, func(t *testing.T) {
			line, asks := gist(tt.message)
			if asks != (tt.want != "") {
				t.Fatalf("asks is %v, with the line %q", asks, line)
			}
			if asks && line != tt.want {
				t.Errorf("got %q, want %q", line, tt.want)
			}
		})
	}
}

// A message that asks nothing is known by its first line.
func TestGistFirstLine(t *testing.T) {
	if line, asks := gist("## Done\n\nThe second line.\n"); line != "Done" || asks {
		t.Errorf("got %q, asks %v", line, asks)
	}
	if line, asks := gist(""); line != "" || asks {
		t.Errorf("an empty message: %q, asks %v", line, asks)
	}
}

// What a message asks is its end when nothing comes after it. It is then given with the
// Markdown of its words, without the mark of its line, and with how many lines it takes.
func TestClosing(t *testing.T) {
	fence := "```"
	for name, tt := range map[string]struct {
		message string
		want    string // the end as one line, or "" when the message ends with something else
		lines   int
	}{
		"a closing question":             {"Built it.\n\nShall I open a PR?", "Shall I open a PR?", 1},
		"with the Markdown of its words": {"Built it.\n\nShall I run `go test` on _all_ of **it**?", "Shall I run `go test` on _all_ of **it**?", 1},
		"with a link, by its text":       {"Shall I open [the PR](https://example.com/pr/1)?", "Shall I open [the PR](https://example.com/pr/1)?", 1},
		"an item of a list":              {"Two things are left.\n\n- Shall I open a PR?", "Shall I open a PR?", 1},
		"a numbered item, indented":      {"Two things are left.\n\n  2. Shall I open a PR?", "Shall I open a PR?", 1},
		"a heading":                      {"Built it.\n\n## Shall I open a PR?", "Shall I open a PR?", 1},
		"a quoted line":                  {"> Which name do you want?", "Which name do you want?", 1},
		"the message alone":              {"Shall I open a PR?", "Shall I open a PR?", 1},
		"a line that leads up to it":     {"Both pass.\n\nWaiting for you:\n\n- the `color` of the door", "Waiting for you: the `color` of the door", 3},
		"a line after the question":      {"Do you want the blue one?\n\nI left the old one in place.", "", 0},
		"a fenced block after it":        {"Shall I run this?\n\n" + fence + "\ngo test ./...\n" + fence, "", 0},
		"a question in its first line":   {"Shall I open a PR? It would hold both.\n\nThe rest is done.\n\nAnd so is this.", "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			text, asks := gist(tt.message)
			lines, _ := said(tt.message)
			if got, n := Closing(lines, text); !asks || got != tt.want || n != tt.lines {
				t.Errorf("asks %v, and ends with %q in %d lines of %q, want %q in %d", asks, got, n, lines, tt.want, tt.lines)
			}
		})
	}
	// A text that the message does not end with, one that takes three of its lines, and no
	// text at all.
	lines := []string{"All of it.", "Built it.", "", "Shall I open a PR?"}
	for _, text := range []string{"", "Built it.", "open a PR?", "All of it. Built it. Shall I open a PR?"} {
		if got, n := Closing(lines, text); got != "" || n != 0 {
			t.Errorf("for %q: %q in %d lines", text, got, n)
		}
	}
	if got, n := Closing(nil, "Shall I open a PR?"); got != "" || n != 0 {
		t.Errorf("of no lines: %q in %d lines", got, n)
	}
}

// An aside in brackets leaves nothing behind when it goes, whatever marks set it off: an
// offer after one still starts with its "If".
func TestGistOfferAfterAnAside(t *testing.T) {
	fence := "```"
	for name, aside := range map[string]string{
		"asterisks":                     "*(Mud. Everywhere.)*",
		"underscores":                   "_(Mud. Everywhere.)_",
		"bold":                          "**(Mud. Everywhere.)**",
		"bold and slanted":              "***(Mud. Everywhere.)***",
		"slanted in bold":               "**_(Mud. Everywhere.)_**",
		"bold in slanted":               "_**(Mud. Everywhere.)**_",
		"bold with underscores":         "__(Mud. Everywhere.)__",
		"struck through":                "~~(Mud. Everywhere.)~~",
		"brackets within its brackets":  "*(Mud (wet). Everywhere.)*",
		"slanted text in brackets":      "(*Mud. Everywhere.*)",
		"slanted code":                  "_`mud`_",
		"two of them":                   "*(Mud.)* _(Everywhere.)_",
		"an aside within slanted words": "_Mud _(wet)_ everywhere._",
	} {
		t.Run(name, func(t *testing.T) {
			message := "The bed is dug.\n\nI left the roses out: they are yours to pick. " + aside +
				" If you want some in there, tell me the ones you like and I'll plant them.\n\n" +
				"The commit command is copied:\n\n" + fence + "\ngit add bed.md && git commit -m 'feat: Dig the bed'\n" + fence + "\n\nSkipped: the fence."
			if line, asks := gist(message); asks {
				t.Errorf("an offer asks, with the line %q", line)
			}
		})
	}
}

func TestActivityAsks(t *testing.T) {
	opening := `{"type":"assistant","message":{"content":[{"type":"text","text":"Why?\n\nBecause."}]}}`
	run := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`
	for name, tt := range map[string]struct {
		lines []string
		want  bool
	}{
		"closing question":       {[]string{hello, asking}, true},
		"opening question":       {[]string{opening}, false},
		"no question":            {[]string{asking, hello}, false},
		"at work after question": {[]string{asking, run}, false},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			if got := new(Reader).Activity("s1").Asks; got != tt.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

// What a message asks is the item of a list without the mark of it, whatever that is.
func TestClosingLeavesOutTheMarkOfAnItem(t *testing.T) {
	for _, mark := range []string{"- ", "2. ", "2) ", "- [ ] ", "> - [x] "} {
		if got, lines := Closing([]string{"Done.", mark + "Is **it** green?"}, "Is it green?"); got != "Is **it** green?" || lines != 1 {
			t.Errorf("after %q it is %q, %d lines", mark, got, lines)
		}
	}
}
