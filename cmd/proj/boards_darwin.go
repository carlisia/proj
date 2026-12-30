package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"
)

// openBoards returns the processes of this user that are a board of some proj: also of one in
// another place, since all of them have the same files in the cache folder.
func openBoards() ([]int, error) {
	all, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return nil, err
	}
	var boards []int
	for _, p := range all {
		pid := int(p.Proc.P_pid)
		// One that ended since the list was made has no arguments, and is no board.
		if raw, err := unix.SysctlRaw("kern.procargs2", pid); err == nil && isBoard(raw) {
			boards = append(boards, pid)
		}
	}
	return boards, nil
}

// isBoard reads what macOS has of how a process was started: the number of its arguments, the
// path of its program, zeros, and then the arguments, each with a zero at its end. The first of
// them is the name of the program.
func isBoard(raw []byte) bool {
	if len(raw) < 4 {
		return false
	}
	count := int(binary.NativeEndian.Uint32(raw))
	program, rest, _ := bytes.Cut(raw[4:], []byte{0})
	file := string(program)
	if real, err := filepath.EvalSymlinks(file); err == nil && filepath.Base(file) != "proj" {
		file = real
	}
	if filepath.Base(file) != "proj" {
		return false
	}
	args := bytes.Split(bytes.TrimLeft(rest, "\x00"), []byte{0})
	args = args[:min(count, len(args))]
	// The help and the completion of the board end by themselves.
	return len(args) > 1 && string(args[1]) == "board" &&
		!slices.ContainsFunc(args[2:], func(arg []byte) bool { return string(arg) == "--help" || string(arg) == "-h" })
}
