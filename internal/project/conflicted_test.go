package project

import "testing"

// What a hand leaves of a conflict in the frontmatter still is one, and text that only looks like
// one where no frontmatter stands is none.
func TestWhatCountsAsAConflict(t *testing.T) {
	for text, want := range map[string]bool{
		"":                           false,
		"# A note\n":                 false,
		"---\nstatus: active\n---\n": false,
		"---\nstatus: active\n=======\nstatus: done\n>>>>>>> theirs\n---\n":     true, // half resolved
		"---\nstatus: active\n>>>>>>> theirs\n---\n":                            true,
		"---\nstatus: active\n>>>>>>>\n---\n":                                   true,
		"---\nstatus: active\n>>>>>>>theirs\n---\n":                             false, // no line of git's
		"---\nstatus: active\n<<<<<< HEAD\n---\n":                               false, // six, which git never writes
		"---\ntitle: a\n---\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> t\n":  false,
		"---\nA rule, and no frontmatter\n=======\n":                            false,
		"<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> t\n---\nstatus: x\n---\n": false, // a rule after it
		"<<<<<<< HEAD\nours\n---\n=======\ntheirs\n>>>>>>> t\n":                 false, // a rule in a side
		"<<<<<<< HEAD\nours\n=======\n---\nstatus: x\n---\n>>>>>>> t\n":         true,
		"<<<<<<< HEAD\r\n---\r\nstatus: x\r\n---\r\n=======\r\n>>>>>>> t\r\n":   true,
		" <<<<<<< HEAD\n---\nstatus: x\n---\n=======\n>>>>>>> t\n":              false, // not git's line
	} {
		if got := conflicted(text); got != want {
			t.Errorf("conflicted(%q) = %v, want %v", text, got, want)
		}
	}
}
