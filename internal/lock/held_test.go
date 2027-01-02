package lock

import (
	"syscall"
	"testing"
)

// A program that is being started has every open file of this process until it runs.
func TestALockIsFreeOnceClosed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	held, err := Try("made up")
	if err != nil || held == nil {
		t.Fatal(held, err)
	}
	other, err := syscall.Dup(int(held.Fd())) // as the program has it
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(other) }()
	held.Close()
	again, err := Try("made up")
	if err != nil || again == nil {
		t.Fatalf("the lock is still held: %v", err)
	}
	again.Close()
	(*Held)(nil).Close() // as where a lock could not be had
}
