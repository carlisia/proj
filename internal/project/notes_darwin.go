package project

import (
	"io/fs"
	"os"
	"syscall"
)

// stamp is what the disk says of a file that is no longer the same once the file is replaced,
// written, or given to other readers. A chmod leaves the size and the time of the last write, and
// moves the time of the status.
type stamp struct {
	file            uint64
	size            int64
	mode            fs.FileMode
	written, status syscall.Timespec
}

// stampOf returns the stamp of the file that a path leads to. known is false when there is none.
func stampOf(path string) (_ stamp, known bool) {
	info, err := os.Stat(path)
	if err != nil {
		return stamp{}, false
	}
	sys, known := info.Sys().(*syscall.Stat_t)
	if !known {
		return stamp{}, false
	}
	return stamp{sys.Ino, sys.Size, info.Mode(), sys.Mtimespec, sys.Ctimespec}, true
}
