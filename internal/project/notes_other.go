//go:build !darwin

package project

// stamp is what the disk says of a file that is no longer the same once the file is replaced,
// written, or given to other readers. What that is on this system is not known.
type stamp struct{}

// stampOf returns the stamp of the file that a path leads to. known is false when there is none.
func stampOf(string) (_ stamp, known bool) { return stamp{}, false }
