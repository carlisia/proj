package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToClipboardSaysThatNothingWasCopied(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pbcopy"), []byte("#!/bin/sh\n/bin/cat >&2; exit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if err := toClipboard("a secret"); err == nil || err.Error() != "not copied: pbcopy: exit status 3" {
		t.Errorf("a pbcopy that fails: %v", err)
	}
}
