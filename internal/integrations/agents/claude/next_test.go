package claude

import "testing"

func TestSplitNext(t *testing.T) {
	for next, want := range map[string][2]string{
		"":              {"", ""},
		"Merge the PR.": {"Merge the PR.", ""},
		"Merge the PR. Awaiting your answers, asked in chat: the claim, and the date.": {"Merge the PR.", "Your answers, asked in chat: the claim, and the date."},
		"Quit the editor, then source /tmp/plan/run.txt. Waiting on the build.":        {"Quit the editor, then source /tmp/plan/run.txt.", "The build."},
		"Merge it. Still waiting for your review of the PR. It is #12.":                {"Merge it.", "Your review of the PR. It is #12."},
		"Waiting on you to pick a colour.":                                             {"", "You to pick a colour."},
		"Check the logs, e.g. the last run. Now awaiting the deploy.":                  {"Check the logs, e.g. the last run.", "The deploy."},
		// A sentence that speaks of waiting in other words, or not at its start, is a step.
		"Tell the reviewers that it is waiting for them.": {"Tell the reviewers that it is waiting for them.", ""},
		"Merge it, after waiting on the build.":           {"Merge it, after waiting on the build.", ""},
		"Ask the waiting list. A waiter is fine.":         {"Ask the waiting list. A waiter is fine.", ""},
	} {
		if step, wait := SplitNext(next); step != want[0] || wait != want[1] {
			t.Errorf("%q: got %q and %q, want %q and %q", next, step, wait, want[0], want[1])
		}
	}
}
