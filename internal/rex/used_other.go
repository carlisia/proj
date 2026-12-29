//go:build !darwin

package rex

import "time"

// LastUse returns the zero time: when the user last used Rex cannot be told here.
func LastUse() time.Time { return time.Time{} }
