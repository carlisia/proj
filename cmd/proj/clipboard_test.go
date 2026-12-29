package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeClipboard puts a pbcopy that runs a script alone on PATH, so that no test reaches the
// clipboard of the person who runs it.
func fakeClipboard(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pbcopy"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestToClipboard(t *testing.T) {
	out := filepath.Join(t.TempDir(), "clipboard")
	t.Setenv("OUT", out)
	t.Setenv("LC_ALL", "C")
	text := "one\n\ttwo  \u7a91\u5143\n" + strings.Repeat("x", 1<<20)
	fakeClipboard(t, `/bin/cat >"$OUT"; echo "$LC_ALL" >"$OUT.locale"`)
	if err := toClipboard(text); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(out); string(got) != text || err != nil {
		t.Errorf("pbcopy got %d bytes of %d, %v", len(got), len(text), err)
	}
	if got, _ := os.ReadFile(out + ".locale"); string(got) != "en_US.UTF-8\n" {
		t.Errorf("pbcopy reads in the locale %q", got)
	}

	// What goes wrong is said without the text.
	fakeClipboard(t, `/bin/cat >&2; exit 3`)
	if err := toClipboard("a secret"); err == nil || err.Error() != "not copied: pbcopy: exit status 3" {
		t.Errorf("a pbcopy that fails: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := toClipboard("a secret"); err == nil || strings.Contains(err.Error(), "secret") || !strings.HasPrefix(err.Error(), "not copied: pbcopy: ") {
		t.Errorf("without a pbcopy: %v", err)
	}
}
