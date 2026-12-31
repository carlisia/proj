package icloud

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// No file on the disk is missing, and neither is one that is not there at all.
func TestAFileOnTheDiskIsNotMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "x")
	if Missing(path) || Missing(filepath.Dir(path)) || Missing(path+" that is not there") {
		t.Error("something here counts as missing")
	}
}

// The answers have the form that brctl gives them, with iCloud Drive and on a Mac that is signed out. A
// stand-in gives them here, so the test is the same on every Mac.
func TestDownloadSaysWhyNothingIsDownloaded(t *testing.T) {
	const domain = "brctl: Unable to start downloads: Error Domain=BRCloudDocsErrorDomain "
	real := brctl
	t.Cleanup(func() { brctl = real })
	for name, tt := range map[string]struct {
		said, exit string
		want       error
	}{
		"it downloads": {"", "0", nil},
		"outside of iCloud Drive": {
			domain + `Code=6 "Path is outside of any CloudDocs app library, will never sync" UserInfo={NSDescription=Path is outside of any CloudDocs app library, will never sync}`,
			"1", ErrNotInCloud,
		},
		"another error": {
			domain + `Code=1 "It failed" UserInfo={NSDescription=It failed}`,
			"1", errors.New(domain + `Code=1 "It failed"`),
		},
		"signed out": {
			domain + `Code=2 "Logged out - iCloud Drive is not configured" UserInfo={NSDescription=Logged out - iCloud Drive is not configured}`,
			"1", ErrNotInCloud,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			brctl = filepath.Join(dir, "brctl")
			write(t, brctl, "#!/bin/sh\ncat <<'END'\n"+tt.said+"\nEND\nexit "+tt.exit+"\n")
			if err := os.Chmod(brctl, 0o755); err != nil {
				t.Fatal(err)
			}
			err := Download(t.Context(), filepath.Join(dir, "README.md"))
			if !errors.Is(err, tt.want) && (err == nil || tt.want == nil || err.Error() != tt.want.Error()) {
				t.Errorf("Download: %v, want %v", err, tt.want)
			}
		})
	}
}
