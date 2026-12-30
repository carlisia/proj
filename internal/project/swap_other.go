//go:build !darwin && !linux

package project

import "errors"

// swapFiles has two files change places in one step, which this system does not offer.
func swapFiles(a, b string) error { return errors.ErrUnsupported }
