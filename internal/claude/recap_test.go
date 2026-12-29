package claude

import (
	"encoding/json"
	"strings"
	"testing"
)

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
		if goal, next := splitRecap(recap); goal != want[0] || next != want[1] {
			t.Errorf("%q: got %q and %q, want %q and %q", recap, goal, next, want[0], want[1])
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
	const boat, sail = "Painting the boat, e.g. the hull.", "Buy a sail."
	// The recap that the user asks for with /recap, and what other commands print.
	typed := localCommand(t, "recap", printed("Rigging the mast. It is up. Next: hoist the sail."))
	model := localCommand(t, "model", printed("Set the model. Next: nothing."))
	unnamed := localCommand(t, "", printed("Sanding the deck. Next: varnish it."))
	failed := localCommand(t, "recap", "<local-command-stderr>No recap. Next: try again.</local-command-stderr>")
	const mast, hoist = "Rigging the mast.", "Hoist the sail."
	for name, tt := range map[string]struct {
		lines             []string
		goal, next, stale string
	}{
		"after the last message":    {[]string{hello, said}, boat, sail, ""},
		"the newest of two":         {[]string{older, hello, said}, boat, sail, ""},
		"before the last message":   {[]string{said, hello}, boat, "", sail},
		"before the last step":      {[]string{hello, said, bash}, boat, "", sail},
		"long before the steps":     {append([]string{said, hello}, many...), boat, "", sail},
		"without a next step":       {[]string{hello, recap("Painting the boat.")}, "Painting the boat.", "", ""},
		"without one, and a step":   {[]string{recap("Painting the boat."), hello}, "Painting the boat.", "", ""},
		"only a next step":          {[]string{older, hello, recap("Next: buy a sail.")}, "", sail, ""},
		"only a next step, and one": {[]string{older, recap("Next: buy a sail."), hello}, "", "", sail},
		"of a subagent":             {[]string{hello, recap("Sanding. Next: stop.", "isSidechain")}, "", "", ""},
		"quoted by a tool":          {[]string{hello, quoted}, "", "", ""},
		"quoted after a real one":   {[]string{said, quoted}, boat, sail, ""},
		"quoted, long before":       {append([]string{said, quoted, hello}, many...), boat, "", sail},
		"none":                      {[]string{hello, bash, result}, "", "", ""},
		"a recap and nothing else":  {[]string{said}, boat, sail, ""},

		"typed by the user":             {[]string{hello, typed}, mast, hoist, ""},
		"typed, and nothing else":       {[]string{typed}, mast, hoist, ""},
		"typed after one of its own":    {[]string{said, hello, typed}, mast, hoist, ""},
		"one of its own after typed":    {[]string{typed, hello, said}, boat, sail, ""},
		"typed, before the last step":   {[]string{hello, typed, bash}, mast, "", hoist},
		"typed, long before the steps":  {append([]string{typed, hello}, many...), mast, "", hoist},
		"what another command printed":  {[]string{hello, model}, "", "", ""},
		"what an unnamed one printed":   {[]string{hello, unnamed}, "", "", ""},
		"typed, and it printed no text": {[]string{hello, failed}, "", "", ""},
		"typed, with more after it":     {[]string{hello, localCommand(t, "recap", printed("Sanding. Next: stop.")+"<local-command-stderr>It broke.</local-command-stderr>")}, "", "", ""},
		"typed, with more before it":    {[]string{hello, localCommand(t, "recap", "<local-command-stderr>It broke.</local-command-stderr>"+printed("Sanding. Next: stop."))}, "", "", ""},
		"another command after typed":   {[]string{typed, model, unnamed, failed}, mast, hoist, ""},
		"another, after one of its own": {[]string{said, model}, boat, sail, ""},
		"another, long before":          {append([]string{typed, model, hello}, many...), mast, "", hoist},
		"behind lines of the system":    {append([]string{said, turn, turn, hello}, many...), boat, "", sail},
		"typed, behind such lines":      {append([]string{typed, turn, turn, hello}, many...), mast, "", hoist},
	} {
		t.Run(name, func(t *testing.T) {
			writeTranscript(t, strings.Join(tt.lines, "\n"))
			got := new(Reader).Activity("s1")
			if got.Goal != tt.goal || got.Next != tt.next || got.StaleNext != tt.stale {
				t.Errorf("goal %q, next %q, stale %q; want %q, %q and %q", got.Goal, got.Next, got.StaleNext, tt.goal, tt.next, tt.stale)
			}
			// It is stale where a step came after it, also when it names no next step.
			if want := tt.stale != "" || name == "without one, and a step"; got.Stale != want {
				t.Errorf("stale: %v, want %v", got.Stale, want)
			}
		})
	}
	// A recap is not a message: it asks nothing and offers no commit.
	writeTranscript(t, strings.Join([]string{hello, recap("Painting. Next: tell me which colour you want?")}, "\n"))
	if got := new(Reader).Activity("s1"); got.Asks || got.Text != "Done. See the log" || len(got.Steps) != 1 {
		t.Errorf("a recap changed the message: %+v", got)
	}
}
