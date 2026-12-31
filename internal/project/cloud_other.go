//go:build !darwin

package project

import "context"

// There is no iCloud on this system, so no file is missing.
func missing(string) bool { return false }

func ask(context.Context, string) error { return ErrNotInCloud }
