//go:build !darwin && !linux

package project

// keepSigns gives the file that is about to replace a note what a program can tell the note
// by, apart from its text. What that is on this system is not known.
func keepSigns(note, replacement string) {}
