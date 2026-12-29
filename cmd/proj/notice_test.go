package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/carlisia/rex-proj/internal/board"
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
