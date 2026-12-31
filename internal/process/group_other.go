//go:build !unix

package process

import "syscall"

// ownGroup returns nil: a browser, which the demo of the board is built for, has no processes.
func ownGroup() *syscall.SysProcAttr { return nil }
