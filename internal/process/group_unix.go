//go:build unix

package process

import "syscall"

// ownGroup has a command lead a process group.
func ownGroup() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
