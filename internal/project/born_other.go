//go:build !linux

package project

import "time"

// born returns the zero time: when a file or folder was made is not asked here, since the disk
// of a Mac gives no file the number of one that is gone.
func born(string) time.Time { return time.Time{} }
