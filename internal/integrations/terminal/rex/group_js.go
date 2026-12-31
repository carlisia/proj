package rex

import "errors"

// groupOf has no answer in a browser, which has no processes.
func groupOf(int) (int, error) { return 0, errors.ErrUnsupported }
