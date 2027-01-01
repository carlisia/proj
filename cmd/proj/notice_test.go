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

// A board whose command fails leaves the turn to the next one, whose command may work.
func TestABoardWhoseCommandFailsLeavesTheTurn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	var ran []string
	fails := errors.New("no such command")
	first := oneNotifier(func(n board.Notice) error { ran = append(ran, "first "+n.ID); return fails })
	second := oneNotifier(func(n board.Notice) error { ran = append(ran, "second "+n.ID); return nil })
	if err := first(board.Notice{ID: "x"}); err != fails {
		t.Fatalf("the first board, whose command fails: %v", err)
	}
	for _, ask := range []struct {
		board string
		give  func(board.Notice) error
		id    string
		want  error
	}{
		{"second", second, "x", nil},
		{"first", first, "x", nil}, // the record says that it was given
		{"first", first, "y", board.ErrNotGiven},
		{"second", second, "y", nil},
		{"first", first, "y", nil},
	} {
		if err := ask.give(board.Notice{ID: ask.id}); err != ask.want {
			t.Errorf("the %s board, for %s: %v, want %v", ask.board, ask.id, err, ask.want)
		}
	}
	if want := []string{"first x", "second x", "second y"}; !slices.Equal(ran, want) {
		t.Errorf("the commands ran for %q, want %q", ran, want)
	}
}

// A board keeps the turn while a command of its own still runs, and writes how that one ended,
// though another of its commands has failed by then.
func TestABoardLeavesTheTurnOnceItsCommandsHaveEnded(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	fails := errors.New("no such command")
	began, end, ended := make(chan struct{}), make(chan struct{}), make(chan error)
	first := oneNotifier(func(n board.Notice) error {
		if n.ID == "fails" {
			return fails
		}
		close(began)
		<-end
		return nil
	})
	second := oneNotifier(func(board.Notice) error { return nil })
	go func() { ended <- first(board.Notice{ID: "runs"}) }()
	<-began
	if err := first(board.Notice{ID: "fails"}); err != fails {
		t.Fatalf("the command that fails: %v", err)
	}
	if err := second(board.Notice{ID: "other"}); err != board.ErrNotGiven {
		t.Errorf("the second board, while a command of the first still runs: %v, want %v", err, board.ErrNotGiven)
	}
	close(end)
	if err := <-ended; err != nil {
		t.Errorf("the command that ran on: %v", err)
	}
	for _, id := range []string{"other", "runs", "fails"} {
		if err := second(board.Notice{ID: id}); err != nil {
			t.Errorf("the second board, once no command of the first runs, for %s: %v", id, err)
		}
	}
	if err := first(board.Notice{ID: "later"}); err != board.ErrNotGiven {
		t.Errorf("the first board, once the second has the turn: %v, want %v", err, board.ErrNotGiven)
	}
	for id, one := range givenNotices() {
		if !one.Over {
			t.Errorf("the record has %s as begun, want all three as given", id)
		}
	}
	if all := givenNotices(); len(all) != 3 {
		t.Errorf("the record has %d entries, want the three that were given: %v", len(all), all)
	}
}

// A board that takes the turn again after its command failed keeps it.
func TestATurnTakenAgainIsKept(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	fails := errors.New("no such command")
	first := oneNotifier(func(n board.Notice) error {
		if n.ID == "fails" {
			return fails
		}
		return nil
	})
	if err := first(board.Notice{ID: "fails"}); err != fails {
		t.Fatalf("the command that fails: %v", err)
	}
	for _, id := range []string{"x", "y"} {
		if err := first(board.Notice{ID: id}); err != nil {
			t.Fatalf("%s, with the turn taken again: %v", id, err)
		}
		if held, err := lock.Try("notify"); held != nil || err != nil {
			t.Fatalf("after %s the turn is free, want it kept by the board that took it again: %v", id, err)
		}
	}
}

// A board that closes leaves what it has not given, or not to its end, to the next one.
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
		for id, want := range map[string]error{"given": nil, "begun": board.ErrNotGiven, "left": nil} {
			if err := next(board.Notice{ID: id}); err != want {
				t.Errorf("%s: %v, want %v", id, err, want)
			}
		}
	}
	if !slices.Equal(gave, []string{"left", "left"}) {
		t.Errorf("the next board ran the command for %q, want for what was left, until that went well", gave)
	}
	// The command of the one that was begun has ended by now, and no board noted how.
	all := givenNotices()
	all["begun"] = given{At: time.Now().Add(-time.Hour)}
	all.keep()
	for range 2 {
		if err := next(board.Notice{ID: "begun"}); err != nil {
			t.Errorf("begun, once its command cannot run any more: %v", err)
		}
	}
	if !slices.Equal(gave, []string{"left", "left", "begun"}) {
		t.Errorf("the next board ran the command for %q, want once more, for what was begun and never ended", gave)
	}
}

// A board whose record cannot be written after a notice was begun still gives it again when its
// command failed.
func TestAFailedNoticeWhoseRecordCouldNotBeWritten(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	file, err := cacheFile("notices.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(file), 0o755) })
	ran, fails := 0, errors.New("no network")
	notify := oneNotifier(func(board.Notice) error {
		ran++
		if err := os.Chmod(filepath.Dir(file), 0o555); err != nil {
			t.Fatal(err)
		}
		return fails
	})
	if err := notify(board.Notice{ID: "asks"}); err != fails {
		t.Fatalf("a command that fails: %v", err)
	}
	if all := givenNotices(); all["asks"].At.IsZero() || all["asks"].Over {
		t.Fatalf("the record could be written: %v", all)
	}
	if err := notify(board.Notice{ID: "asks"}); err != board.ErrNotGiven || ran != 1 {
		t.Errorf("while the record has it as begun: %v after %d runs, want it asked for again", err, ran)
	}
	if err := os.Chmod(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	all := givenNotices()
	all["asks"] = given{At: time.Now().Add(-time.Hour)}
	all.keep()
	fails = nil
	if err := notify(board.Notice{ID: "asks"}); err != nil || ran != 2 {
		t.Errorf("once its command cannot run any more: %v after %d runs, want it given again", err, ran)
	}
}

// The record forgets what no board can still ask for, and one that is damaged starts over.
func TestTheRecordOfNotices(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	file, err := cacheFile("notices.json")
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
