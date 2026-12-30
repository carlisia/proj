package project

import "golang.org/x/sys/unix"

// swapFiles has two files change places in one step.
func swapFiles(a, b string) error {
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}
