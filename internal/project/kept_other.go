//go:build !darwin

package project

// keepSigns gives the file that is about to replace a note what a program can tell the note
// by, apart from its text. Only macOS has such signs that a rename takes away.
func keepSigns(note, replacement string) {}
