package project

import "golang.org/x/sys/unix"

// swapFiles has two files change places in one step.
//
// A FAT disk answers that it did, and has only renamed a over b, so it is not asked.
func swapFiles(a, b string) error {
	var disk unix.Statfs_t
	if unix.Statfs(a, &disk) == nil && unix.ByteSliceToString(disk.Fstypename[:]) == "msdos" {
		return unix.ENOTSUP
	}
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}
