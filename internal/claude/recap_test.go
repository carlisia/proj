package claude

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSplitNext(t *testing.T) {
	for next, want := range map[string][2]string{
		"":              {"", ""},
		"Merge the PR.": {"Merge the PR.", ""},
		"Merge the PR. Awaiting your answers, asked in chat: the claim, and the date.": {"Merge the PR.", "Your answers, asked in chat: the claim, and the date."},
		"Quit the editor, then source /tmp/plan/run.txt. Waiting on the build.":        {"Quit the editor, then source /tmp/plan/run.txt.", "The build."},
		"Merge it. Still waiting for your review of the PR. It is #12.":                {"Merge it.", "Your review of the PR. It is #12."},
		"Waiting on you to pick a colour.":                                             {"", "You to pick a colour."},
		"Check the logs, e.g. the last run. Now awaiting the deploy.":                  {"Check the logs, e.g. the last run.", "The deploy."},
		// A sentence that tells of waiting in other words, or not at its start, is a step.
		"Tell the reviewers that it is waiting for them.": {"Tell the reviewers that it is waiting for them.", ""},
		"Merge it, after waiting on the build.":           {"Merge it, after waiting on the build.", ""},
		"Ask the waiting list. A waiter is fine.":         {"Ask the waiting list. A waiter is fine.", ""},
	} {
		if step, wait := SplitNext(next); step != want[0] || wait != want[1] {
			t.Errorf("%q: got %q and %q, want %q and %q", next, step, wait, want[0], want[1])
		}
	}
}

func TestSplitRecap(t *testing.T) {
	for recap, want := range map[string][2]string{
		"Adding search. Next: merge the PR.":                              {"Adding search.", "Merge the PR."},
		"Adding search. Next: merge the PR. (turn off recaps in /config)": {"Adding search.", "Merge the PR."},
		"Adding search. Next: merge the PR. (disable recaps in /config)":  {"Adding search.", "Merge the PR."},
		"Adding search. Next: run both commands (board, then notes).":     {"Adding search.", "Run both commands (board, then notes)."},
		"The boat is painted; next, buy a sail.":                          {"The boat is painted", "Buy a sail."},
		"The boat is painted. Next, buy a sail.":                          {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Next I check the mast.":                     {"The boat is painted.", "I check the mast."},
		"The boat is painted. Next is the sail.":                          {"The boat is painted.", "The sail."},
		"The boat is painted. Next step is to buy a sail.":                {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Next step: buy a sail.":                     {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Your next step is to buy a sail.":           {"The boat is painted.", "Buy a sail."},
		"The boat is painted. The next step is yours: buy a sail.":        {"The boat is painted.", "Buy a sail."},
		"The boat is painted, and the next step is a sail.":               {"The boat is painted, and", "A sail."},
		"The **boat** is `painted`. Next: buy a sail.":                    {"The boat is painted.", "Buy a sail."},
		"The boat is painted. Nothing is left.":                           {"The boat is painted. Nothing is left.", ""},
		"The annexe is painted. Nextcloud is up.":                         {"The annexe is painted. Nextcloud is up.", ""},
		"": {"", ""},
	} {
		if about, next := splitRecap(recap); about != want[0] || next != want[1] {
			t.Errorf("%q: got %q and %q, want %q and %q", recap, about, next, want[0], want[1])
		}
	}
}

func TestActivityRecap(t *testing.T) {
	recap := func(text string, more ...string) string {
		entry := map[string]any{"type": "system", "subtype": "away_summary", "content": text}
		for _, key := range more {
			entry[key] = true
		}
		line, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	said := recap("Painting the boat, e.g. the hull. The mast is next week. Next: buy a sail. (turn off recaps in /config)")
	older := recap("Building the shed. Next: order the wood.")
	// A tool's result that quotes a recap is no recap.
	quoted := `{"type":"user","message":{"content":[{"type":"tool_result","content":"{\"type\":\"system\",\"subtype\":\"away_summary\",\"content\":\"Quoted. Next: nothing.\"}"}]}}`
	many := strings.Split(strings.Repeat(bash+"\n", maxSteps+2), "\n")
	for name, tt := range map[string]struct {
		lines       []string
		about, next string
	}{
		"after the last message":   {[]string{hello, said}, "Painting the boat, e.g. the hull.", "Buy a sail."},
		"the newest of two":        {[]string{older, hello, said}, "Painting the boat, e.g. the hull.", "Buy a sail."},
		"before the last message":  {[]string{said, hello}, "Painting the boat, e.g. the hull.", ""},
		"before the last step":     {[]string{hello, said, bash}, "Painting the boat, e.g. the hull.", ""},
		"long before the steps":    {append([]string{said, hello}, many...), "Painting the boat, e.g. the hull.", ""},
		"without a next step":      {[]string{hello, recap("Painting the boat.")}, "Painting the boat.", ""},
		"only a next step":         {[]string{older, hello, recap("Next: buy a sail.")}, "", "Buy a sail."},
		"of a subagent":            {[]string{hello, recap("Sanding. Next: stop.", "isSidechain")}, "", ""},
		"quoted by a tool":         {[]string{hello, quoted}, "", ""},
		"quoted after a real one":  {[]string{said, quoted}, "Painting the boat, e.g. the hull.", "Buy a sail."},
		"quoted, long before":      {append([]string{said, quoted, hello}, many...), "Painting the boat, e.g. the hull.", ""},
		"none":                     {[]string{hello, bash, result}, "", ""},
		"a recap and nothing else": {[]string{said}, "Painting the boat, e.g. the hull.", "Buy a sail."},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			got := new(Reader).Activity("s1")
			if got.About != tt.about || got.Next != tt.next {
				t.Errorf("about %q, next %q; want %q and %q", got.About, got.Next, tt.about, tt.next)
			}
		})
	}
	// A recap is not a message: it asks nothing and offers no commit.
	writeTranscript(t, strings.Join([]string{hello, recap("Painting. Next: tell me which colour you want?")}, "\n"))
	if got := new(Reader).Activity("s1"); got.Asks || got.Text != "Done. See the log" || len(got.Steps) != 1 {
		t.Errorf("a recap changed the message: %+v", got)
	}
}
