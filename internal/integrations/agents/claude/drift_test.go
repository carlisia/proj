package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// A folder of Claude Code can be a link to a disk that is not connected. The transcript is not gone
// then, and what the session asked stays.
func TestATranscriptOnADiskThatIsAway(t *testing.T) {
	for what, up := range map[string]int{"the folder of the transcript": 1, "the one of all projects": 2, "the one of the settings": 3} {
		link, disk := writeTranscript(t, asking+"\n"), filepath.Join(t.TempDir(), "disk")
		for range up {
			link = filepath.Dir(link)
		}
		if err := errors.Join(os.Rename(link, disk), os.Symlink(disk, link)); err != nil {
			t.Fatal(err)
		}
		reader := new(Reader)
		before := reader.Activity("s1")
		if dir, err := SessionDir("s1"); err != nil || !before.Asks {
			t.Errorf("%s is a link: SessionDir = %q, %v, and asks %v", what, dir, err, before.Asks)
		}
		if err := os.Rename(disk, disk+" away"); err != nil {
			t.Fatal(err)
		}
		if _, err := SessionDir("s1"); err == nil || errors.Is(err, ErrNoTranscript) || !strings.Contains(err.Error(), filepath.Dir(disk)) && up < 3 {
			t.Errorf("%s is away: err = %v", what, err)
		}
		if got := reader.Activity("s1"); !reflect.DeepEqual(got, before) {
			t.Errorf("%s is away: %+v, want %+v", what, got, before)
		}
	}
}

// A message asks and offers for as long as it is the last thing in the session.
func TestActivityAsksUntilSomethingFollows(t *testing.T) {
	part := func(part string) string { return `{"type":"assistant","message":{"content":[` + part + `]}}` }
	const (
		offer  = `{"type":"assistant","cwd":"/w","message":{"content":[{"type":"text","text":"` + "```sh\\ngit commit -m 'Add kiln'\\n```\\nShall I go on?" + `"}]}}`
		sent   = `"timestamp":"2026-12-24T10:01:00Z"`
		answer = `{"type":"user",` + sent + `,"message":{"content":"Yes."},"origin":{"kind":"human"}}`
		queued = `{"type":"attachment",` + sent + `,"attachment":{"type":"queued_command","prompt":"Yes.","origin":{"kind":"human"}}}`
		notice = `{"type":"user",` + sent + `,"message":{"content":"It is over."},"origin":{"kind":"task-notification"}}`
	)
	thinking := part(`{"type":"thinking","thinking":"Well."}`)
	for what, tt := range map[string]struct {
		after string
		want  bool
	}{
		"nothing":                   {"", true},
		"a line of the system":      {turn, true},
		"thinking":                  {thinking, true},
		"thinking that is not told": {part(`{"type":"redacted_thinking","data":"x"}`), true},
		"a text without words":      {part(`{"type":"text","text":"\n"}`), true},
		"the notice of a task":      {notice, true},
		"an answer":                 {answer, false},
		"an answer and thinking":    {answer + "\n" + thinking, false},
		"an answer during a turn":   {queued, false},
		"a tool of the server":      {part(`{"type":"server_tool_use","name":"advisor","input":{}}`), false},
		"a tool without a name":     {part(`{"type":"tool_use"}`), false},
		"a part of another type":    {part(`{"type":"hologram"}`), false},
		"a message of another form": {`{"type":"assistant","message":{"content":"All built."}}`, false},
	} {
		writeTranscript(t, offer+"\n"+tt.after+"\n")
		got := new(Reader).Activity("s1")
		if got.Asks != tt.want || (got.Commit.Title == "Add kiln") != tt.want || got.Text != "Shall I go on?" {
			t.Errorf("%s: asks %v with %q, and offers %q", what, got.Asks, got.Text, got.Commit.Title)
		}
	}
}

// Whatever part of its last line a transcript has so far, the session is as it was before that line,
// or as it is after it.
func TestActivityAtEachByteOfALine(t *testing.T) {
	text, err := json.Marshal("| a | b |\n|---|---|\n| 1 | `x` |\n\n" + strings.Repeat("- one 🧑‍💻\n", 1100) + "```sh\ngit commit -m 'Add kiln'\n```\nShall I?")
	if err != nil {
		t.Fatal(err)
	}
	last := `{"type":"assistant","message":{"content":[{"type":"text","text":` + string(text) + `}]}}`
	path := writeTranscript(t, asking+"\n")
	before := new(Reader).Activity("s1")
	reader := new(Reader)
	for _, size := range slices.Concat(steps(1, 200), steps(200, len(last)-200, 997), steps(len(last)-200, len(last))) {
		if err := os.WriteFile(path, []byte(asking+"\n"+last[:size]), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := reader.Activity("s1"); !reflect.DeepEqual(got, before) {
			t.Fatalf("with %d of %d bytes: %+v", size, len(last), got)
		}
	}
	if err := os.WriteFile(path, []byte(asking+"\n"+last), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := reader.Activity("s1"); !got.Asks || got.Commit.Title != "Add kiln" || len(got.Said) != maxSaid || got.Earlier != 1108-maxSaid {
		t.Errorf("with all of it: asks %v, offers %q, %d lines after %d", got.Asks, got.Commit.Title, len(got.Said), got.Earlier)
	}
}

// steps are the numbers from one up to another, by one or by more.
func steps(from, to int, by ...int) (all []int) {
	for ; from < to; from += append(by, 1)[0] {
		all = append(all, from)
	}
	return all
}

// The name of a project's folder can have the words that stand before it.
func TestLastRecordOfAFolderWithBrackets(t *testing.T) {
	for _, dir := range []string{"/w/P-001 Kiln", "/w/P-001 Kiln (old) in red"} {
		text, err := json.Marshal("recorded session s1 (/home/x (y) in /z) in " + dir + "/README.md\n")
		if err != nil {
			t.Fatal(err)
		}
		writeTranscript(t, `{"type":"user","timestamp":"2026-12-24T10:01:00Z","message":{"content":[{"type":"tool_result","content":`+string(text)+`}]}}`+"\n")
		if at, readme, err := LastRecord("s1"); err != nil || at.IsZero() || readme != dir+"/README.md" {
			t.Errorf("recorded in %q at %v, %v; want %s", readme, at, err, dir)
		}
	}
}

// Claude Code can keep new limits and then not end, or end badly. The limits are new all the same.
func TestNewLimitsCountHoweverClaudeEnds(t *testing.T) {
	kept := func() bool {
		limits, _ := keptLimits()
		return used(limits) == "All models 44"
	}
	for what, end := range map[string]string{"hangs": "exec sleep 90\n", "fails": "echo 'Not logged in'; exit 1\n"} {
		keep, _, _ := limitsWorld(t, lookWell+end)
		keep(time.Now().Add(-time.Hour), week22)
		refresh := RefreshLimits
		if what == "hangs" {
			refresh = refreshHung(t, kept)
		}
		if err := refresh(t.Context()); err != nil {
			t.Errorf("one that %s: %v", what, err)
		}
		if got := ReadLimits(10 * time.Minute); used(got) != "All models 44" || got.Unknown != "" {
			t.Errorf("one that %s: %+v", what, got)
		}
	}
}

// Limits of the account that was signed in before are not those of the user, and neither are the
// ones that a status line saved then. New ones are asked for at once.
func TestLimitsOfAnotherAccount(t *testing.T) {
	state := func(of, now string) string {
		return fmt.Sprintf(`{"oauthAccount":{"accountUuid":%s},"cachedUsageUtilization":{"accountUuid":%s,"fetchedAtMs":%d,"utilization":%s}}`,
			now, of, time.Now().Add(-time.Minute).UnixMilli(), week22)
	}
	for what, tt := range map[string]struct{ state, want string }{
		"the same":                 {state(`"a"`, `"a"`), "All models 22"},
		"another":                  {state(`"a"`, `"b"`), ""},
		"one that is not named":    {state(`null`, `"b"`), "All models 22"},
		"nobody is signed in":      {state(`"a"`, `null`), "All models 22"},
		"names of another type":    {state(`7`, `"b"`), "All models 22"},
		"no word of the signed in": {strings.Replace(state(`"a"`, `"b"`), "oauthAccount", "other", 1), "All models 22"},
	} {
		_, save, called := limitsWorld(t, lookWell)
		save(time.Now().Add(-2 * time.Minute))
		if tt.want == "" {
			save(time.Now().Add(-10 * time.Second))
		}
		config, err := ConfigDir()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(config, ".claude.json"), []byte(tt.state), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := ReadLimits(10 * time.Minute); used(got) != tt.want || got.Looked.IsZero() != (tt.want == "") {
			t.Errorf("%s: %+v, want %q", what, got, tt.want)
		}
		if tt.want != "" {
			continue
		}
		if err := RefreshLimits(t.Context()); err != nil || called() != 1 {
			t.Errorf("%s: Claude Code was asked %d times, want once: %v", what, called(), err)
		}
		if got := ReadLimits(10 * time.Minute); used(got) != "All models 44" || got.Unknown != "" {
			t.Errorf("%s, and asked again: %+v", what, got)
		}
	}
}
