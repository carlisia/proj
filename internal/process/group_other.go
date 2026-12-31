//go:build !unix

package process

import "syscall"

// ownGroup and ownSession return nil: a browser, which the demo of the board is built for, has no
// processes.
func ownGroup() *syscall.SysProcAttr   { return nil }
func ownSession() *syscall.SysProcAttr { return nil }
