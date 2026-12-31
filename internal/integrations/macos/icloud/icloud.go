// Package icloud says which files are off the disk of a Mac, and has iCloud Drive download one.
package icloud

import "errors"

// ErrNotInCloud is what Download returns for a file that iCloud does not have.
var ErrNotInCloud = errors.New("not in iCloud")
