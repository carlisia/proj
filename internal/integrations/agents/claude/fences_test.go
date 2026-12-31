package claude

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

// fenced writes where each line of a message stands: "." outside a block, "(" and ")" at the
// ends of one, and "c" inside it.
func fenced(message string) string {
	var at strings.Builder
	for _, where := range Fences(strings.Split(message, "\n")) {
		at.WriteByte(".(c)"[where])
	}
	return at.String()
}

func TestFences(t *testing.T) {
	for name, tt := range map[string]struct{ message, want string }{
		"none":                              {"a\n\nb", "..."},
		"two blocks":                        {"a\n```sh\nls\n```\nb\n```\nls\n\n```", ".(c).(cc)"},
		"a longer end":                      {"```\nls\n`````\nb", "(c)."},
		"no end":                            {"a\n```\nls", ".(c"},
		"in a list":                         {"- a\n\n  ```sh\n  ls\n  ```\n- b", "..(c)."},
		"deep in a list":                    {"    - a\n      ```sh\n      ls\n      ```\n    b", ".(c)."},
		"on the line of an item":            {"1. ```sh\n   ls\n   ```\nb", "(c)."},
		"on that of an item in an item":     {"- 2) ```sh\n     ls\n     ```\nb", "(c)."},
		"tildes":                            {"~~~md\n```\n~~\n~~~\nb", "(cc)."},
		"a code span":                       {"```ls``` lists\nb", ".."},
		"four around an odd number":         {"````md\n```sh\nls\n````\nb", "(cc)."},
		"four around a pair":                {"````md\n```sh\nls\n```\n````\nb", "(ccc)."},
		"three around a pair":               {"```md\na\n```sh\nls\n```\nb\n```\nc", "(ccccc)."},
		"three around two pairs":            {"```md\n```sh\n```\n```sh\n```\n```\nc", "(cccc)."},
		"three around an odd number":        {"```md\n```sh\nls\n```\nb", "(cc)."},
		"that, and a block after it":        {"```md\n```sh\nls\n```\nb\n```sh\nls\n```\nc", "(cc).(c)."},
		"three around a longer one":         {"```md\n````sh\nls\n````\n```\nb", "(ccc)."},
		"an end that is further in":         {"```md\n1. a\n\n    ```\n    ls\n    ```\n```\nb", "(ccccc)."},
		"an end with the mark of an item":   {"```yaml\n- ```\n```\nb", "(c)."},
		"an end with what a terminal reads": {"```\r\nls\r\n```\r\nb", "(c)."},
	} {
		if got := fenced(tt.message); got != tt.want {
			t.Errorf("%s: got %s, want %s", name, got, tt.want)
		}
	}
	// The time grows with the message: each of these blocks could go on to the end.
	start := time.Now()
	fenced(strings.Repeat("```a\n```a\n```\n", 5_000))
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("it took %v", took)
	}
}

// What Claude shows in a block is not what it says: a message goes on after the end of the
// block, whatever fences that shows, and a question in it asks nothing of the user.
func TestActivityBlockThatShowsFences(t *testing.T) {
	const question = "\n\nWhich of the two do you want?"
	for name, tt := range map[string]struct {
		message string
		asks    bool
		commit  string
	}{
		"four around an odd number":      {"A start:\n\n````md\n# Kiln\n\n```sh\nfire\n````" + question, true, ""},
		"four around a pair":             {"A form:\n\n````md\n```text\nWhich glaze do you want?\n```\n````", false, ""},
		"three around a pair":            {"A form:\n\n```md\n# Kiln\n```sh\nfire\n```\nWhich glaze do you want?\n```\n\nThat is all of it.", false, ""},
		"on the line of an item":         {"1. ```sh\n   fire\n   ```" + question, true, ""},
		"a code span first":              {"```fire``` heats it." + question, true, ""},
		"tildes":                         {"A form:\n\n~~~\nWhich glaze do you want?\n~~~", false, ""},
		"a commit in a document":         {"For the README:\n\n````md\nThen:\n\n```sh\ngit commit -m 'one'\n```\n````", false, ""},
		"a commit beside a block":        {"Run:\n\n````sh\ngit commit -m 'one' -m 'It shows:\n```\nfire\n```'\n````", false, "one"},
		"a commit after such a document": {"For the README:\n\n````md\n```sh\nfire\n````\n\n```sh\ngit commit -m 'two'\n```", false, "two"},
	} {
		text, err := json.Marshal(tt.message)
		if err != nil {
			t.Fatal(err)
		}
		writeTranscript(t, `{"type":"assistant","message":{"content":[{"type":"text","text":`+string(text)+`}]}}`)
		got := new(Reader).Activity("s1")
		if got.Asks != tt.asks || got.Commit.Title != tt.commit {
			t.Errorf("%s: asks %v with %q, and offers %q", name, got.Asks, got.Text, got.Commit.Title)
		}
		// What it asks is the end of it as the detail has it, too.
		if _, lines := Closing(got.Said, got.Text); tt.asks != (lines == 1) {
			t.Errorf("%s: its last %d lines say %q", name, lines, got.Text)
		}
	}
}

// The end of a long message is read as it is in the whole: the block that the cut falls in goes
// on, whatever its fence is.
func TestActivitySaidOpensTheBlockAgain(t *testing.T) {
	for _, tt := range []struct{ opens, inside, closes, want string }{
		{"````md", "```sh", "````", "````"},
		{"~~~", "```", "~~~", "~~~"},
		{"      ```sh", "      fire", "      ```", "      ```"},
	} {
		message := tt.opens + "\n" + strings.Repeat(tt.inside+"\n", maxSaid) + tt.closes + "\nlate"
		lines, earlier := said(message)
		at := Fences(lines)
		if earlier != 3 || lines[0] != tt.want || at[len(at)-3] != Inside || !slices.Equal(at[len(at)-2:], []Fenced{Closes, Outside}) {
			t.Errorf("%q: after %d lines it starts with %q and ends as %v", tt.opens, earlier, lines[0], at[len(at)-3:])
		}
	}
}
