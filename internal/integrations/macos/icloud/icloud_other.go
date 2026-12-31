//go:build !darwin

package icloud

import "context"

// Missing is false: there is no iCloud on this system, so no file is missing.
func Missing(string) bool { return false }

// Download returns ErrNotInCloud: there is no iCloud on this system.
func Download(context.Context, string) error { return ErrNotInCloud }
