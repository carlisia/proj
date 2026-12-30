package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/lock"
)

// A session can ask for more than a system lets a command have in its environment.
func TestRunNotifyWithALongText(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("OUT", out)
	text := "a" + strings.Repeat("\u00e9", 100_000)
	if err := runNotify(`printf %s "$PROJ_NOTIFY_TEXT" > "$OUT"`, board.Notice{Text: text}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil || len(got) < 1000 || !strings.HasPrefix(text, string(got)) || !utf8.Valid(got) {
		t.Errorf("the command got %d bytes, %v", len(got), err)
	}
}

// A board that closes leaves what it has not given to the next one, which gives nothing twice.
func TestTheNextBoardGivesWhatIsLeft(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	first, err := lock.Try("notify")
	if err != nil {
		t.Fatal(err)
	}
	var gave []string
	var fails error
	next := oneNotifier(func(n board.Notice) error { gave = append(gave, n.ID); return fails })
	notices{"given": {At: time.Now(), Over: true}, "begun": {At: time.Now()}}.keep()
	for id, want := range map[string]error{"given": nil, "begun": board.ErrNotGiven, "left": board.ErrNotGiven} {
		if err := next(board.Notice{ID: id}); err != want || len(gave) != 0 {
			t.Errorf("while the first board is up, %s: %v, with %q given", id, err, gave)
		}
	}
	first.Close()
	fails = errors.New("no network")
	if err := next(board.Notice{ID: "left"}); err != fails {
		t.Errorf("a command that fails: %v", err)
	}
	fails = nil
	for range 2 {
		for _, id := range []string{"given", "begun", "left"} {
			if err := next(board.Notice{ID: id}); err != nil {
				t.Errorf("%s: %v", id, err)
			}
		}
	}
	if !slices.Equal(gave, []string{"left", "left"}) {
		t.Errorf("the next board ran the command for %q, want for what was left, until that went well", gave)
	}
}

// The record forgets what no board can still ask for, and one that is damaged starts over.
func TestTheRecordOfNotices(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	file, err := noticesFile()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	notices{"old": {At: time.Now().Add(-2 * keepGiven)}, "recent": {At: time.Now()}}.keep()
	if all := givenNotices(); len(all) != 1 || all["recent"].At.IsZero() {
		t.Errorf("it has %v", all)
	}
	for _, text := range []string{"{", "null", `{"x": 1}`} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if all := givenNotices(); all == nil || len(all) != 0 {
			t.Errorf("%s reads as %v", text, all)
		}
	}
}
