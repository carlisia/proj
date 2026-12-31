package project

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// macOS says of a file outside of iCloud Drive that it does not have it, and no file on the disk is
// missing.
func TestAFileOutsideOfICloud(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "x")
	if missing(path) || missing(filepath.Dir(path)) || missing(path+" that is not there") {
		t.Error("something here counts as missing")
	}
	err := ask(context.Background(), path)
	if err != nil && strings.Contains(err.Error(), "sandboxed process") {
		t.Skip("brctl runs in no sandbox")
	}
	if !errors.Is(err, ErrNotInCloud) {
		t.Errorf("ask: %v", err)
	}
}
