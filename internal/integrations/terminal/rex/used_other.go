//go:build !darwin

package rex

import "time"

// LastUse returns the zero time: when the user last used Rex cannot be known here.
func LastUse() time.Time { return time.Time{} }
