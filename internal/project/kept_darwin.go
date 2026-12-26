package project

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// keepSigns gives the file that is about to replace a note what a program can tell the note
// by, apart from its text: its date of creation and its extended attributes, among them the
// tags and the comment that Finder shows. What cannot be given is left out, since the text
// matters more.
func keepSigns(note, replacement string) {
	var was syscall.Stat_t
	if syscall.Lstat(note, &was) != nil {
		return
	}
	names := make([]byte, 64<<10)
	if n, err := unix.Listxattr(note, names); err == nil {
		for len(names[:n]) > 0 {
			end := 0
			for end < n && names[end] != 0 {
				end++
			}
			name := string(names[:end])
			names, n = names[min(end+1, n):], n-min(end+1, n)
			value := make([]byte, 1<<20)
			if size, err := unix.Getxattr(note, name, value); err == nil {
				_ = unix.Setxattr(replacement, name, value[:size], 0)
			}
		}
	}
	// A file is as old as its oldest change, so the date of the note's creation is given as
	// that of a change, and the real one after it.
	born, now := time.Unix(was.Birthtimespec.Unix()), time.Now()
	if os.Chtimes(replacement, born, born) == nil {
		_ = os.Chtimes(replacement, now, now)
	}
}
