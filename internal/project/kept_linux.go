package project

import (
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// keepSigns gives the file that is about to replace a note what a program can tell the note
// by, apart from its text: its group and its extended attributes, among them its access list
// and the tags and the comment that a file manager shows. What cannot be given is left out,
// since the text matters more.
func keepSigns(note, replacement string) {
	var was syscall.Stat_t
	if syscall.Lstat(note, &was) != nil {
		return
	}
	// The group comes first, since the access list says what the group may do.
	_ = os.Chown(replacement, -1, int(was.Gid))
	names, value := make([]byte, 64<<10), make([]byte, 64<<10) // as large as Linux lets each be
	n, err := unix.Listxattr(note, names)
	if err != nil {
		return
	}
	for name := range strings.SplitSeq(string(names[:n]), "\x00") {
		if size, err := unix.Getxattr(note, name, value); name != "" && err == nil {
			_ = unix.Setxattr(replacement, name, value[:size], 0)
		}
	}
}
