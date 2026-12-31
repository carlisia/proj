package icloud

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// brctl is the command of macOS for iCloud Drive, by its path: what Rex starts can have a PATH that
// lacks it.
var brctl = "/usr/bin/brctl"

// dataless is the flag SF_DATALESS of macOS, on a file that has its name and size here and its text
// elsewhere.
const dataless = 0x40000000

// Missing reports whether a file is there by its name alone. It downloads nothing.
func Missing(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return errors.Is(err, syscall.EDEADLK) // a folder on the way there is in iCloud
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Flags&dataless != 0
}

// Download has macOS download one file. It can return before the file is there.
func Download(ctx context.Context, path string) error {
	if file, err := filepath.EvalSymlinks(path); err == nil {
		path = file // a link is not in iCloud, and what it leads to can be
	}
	cmd := exec.CommandContext(ctx, brctl, "download", path)
	cmd.WaitDelay = time.Second
	said, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	// "Path is outside of any CloudDocs app library", as on the drive of another service, and "Logged out",
	// which it says of every file on a Mac without iCloud Drive.
	for _, code := range []string{"6", "2"} {
		if strings.Contains(string(said), "BRCloudDocsErrorDomain Code="+code+" ") {
			return ErrNotInCloud
		}
	}
	// The error comes with a long list of details in braces.
	why, _, _ := strings.Cut(strings.TrimSpace(string(said)), " UserInfo={")
	if why == "" {
		return err
	}
	return errors.New(why)
}
