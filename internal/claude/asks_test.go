package claude

import "testing"

func TestGistAsks(t *testing.T) {
	fence := "```"
	for name, tt := range map[string]struct {
		message string
		want    string // the line that asks, or "" when the message asks nothing
	}{
		"a closing question":               {"Built it.\n\nShall I open a PR?", "Shall I open a PR?"},
		"a question before a closing line": {"The page is up.\n\nDo you want the blue one?\n\nI left the old one in place.", "Do you want the blue one?"},
		"a question with a quip after it":  {"Do you want the blue one? _(Say yes.)_", "Do you want the blue one? _(Say yes.)_"},
		"a question in a quoted line":      {"> Which name do you want?", "Which name do you want?"},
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
