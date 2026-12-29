package project

import (
	"time"

	"golang.org/x/sys/unix"
)

// born returns when a file or folder was made, or the zero time when the disk does not say.
func born(path string) time.Time {
	var info unix.Statx_t
	if unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_BTIME, &info) != nil || info.Mask&unix.STATX_BTIME == 0 {
		return time.Time{}
	}
	return time.Unix(info.Btime.Sec, int64(info.Btime.Nsec))
}
