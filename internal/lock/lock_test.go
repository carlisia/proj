package lock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestClaim(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	const hold = time.Minute
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	free := func() bool {
		err := Claim("x", hold)
		if err != nil && !errors.As(err, new(Taken)) {
			t.Fatal(err)
		}
		return err == nil
	}
	if !free() || free() {
		t.Fatal("want the first claim alone to succeed")
	}
	must(Note("x", "tab"))
	if note, err := Claimed("x", hold); note != "tab" || err != nil {
		t.Errorf("note = %q, %v", note, err)
	}
	if note, err := Claimed("x", 0); note != "" || err != nil {
		t.Errorf("note after the time is up = %q, %v", note, err)
	}
	must(Release("x", "another tab"))
	if free() {
		t.Error("the claim of another process was released")
	}
	must(Release("x", "tab"))
	if !free() {
		t.Error("still claimed after the release")
	}
	must(Release("x", ""))
	if !free() {
		t.Error("a claim without a note cannot be released")
	}
}

// A note that does not fit on the disk leaves the claim as it stands.
func TestNoteOnAFullDisk(t *testing.T) {
	// The limit is for a whole process, and go test writes a log of its own from this one.
	if os.Getenv("PROJ_TEST_FULL_DISK") == "" {
		alone := exec.Command(os.Args[0], "-test.run=^TestNoteOnAFullDisk$")
		alone.Env = append(os.Environ(), "PROJ_TEST_FULL_DISK=1")
		if out, err := alone.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	if err := Claim("x", time.Minute); err != nil {
		t.Fatal(err)
	}
	var was syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	full := was
	full.Cur = 0
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &full); err != nil {
		t.Fatal(err)
	}
	noted := Note("x", "tab")
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	if noted == nil {
		t.Fatal("the note was written past the limit")
	}
	if err := Claim("x", time.Minute); !errors.As(err, new(Taken)) {
		t.Errorf("after a note that failed, the name is free: %v", err)
	}
}

func TestTry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	first, err := Try("x")
	if err != nil || first == nil {
		t.Fatalf("the first try: %v, %v", first, err)
	}
	if second, err := Try("x"); err != nil || second != nil {
		t.Errorf("a try while it is held: %v, %v", second, err)
	}
	if other, err := Try("y"); err != nil || other == nil {
		t.Errorf("another name: %v, %v", other, err)
	}
	first.Close()
	if third, err := Try("x"); err != nil || third == nil {
		t.Errorf("a try after it was released: %v, %v", third, err)
	}
}

// A file that holds something else than a claim, as after damage to the disk, claims nothing.
func TestDamagedFileIsNoClaim(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	f, err := named("x")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := os.WriteFile(f.Name(), []byte("\x00\x00 not a claim"), 0o644); err != nil {
		t.Fatal(err)
	}
	if note, err := Claimed("x", time.Minute); note != "" || err != nil {
		t.Errorf("note = %q, %v", note, err)
	}
	if err := Claim("x", time.Minute); err != nil {
		t.Errorf("the name is taken: %v", err)
	}
}

// A lock that its holder keeps is not waited for without end.
func TestWaitEnds(t *testing.T) {
	waitLimit = 100 * time.Millisecond
	t.Cleanup(func() { waitLimit = 10 * time.Second })
	dir := t.TempDir()
	held, err := On(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := On(dir); err == nil || !strings.HasPrefix(err.Error(), filepath.Base(dir)+" is locked by another proj process; try again") {
		t.Errorf("a second lock while the first is held: %v, %v", second, err)
	}
	held.Close()
	if third, err := On(dir); err != nil {
		t.Errorf("after the first was released: %v", err)
	} else {
		third.Close()
	}
}

// A caller that a person waits for gives up on a held lock within the second.
func TestBrieflyGivesUpSoon(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	dir := t.TempDir()
	first, err := On(dir)
	if err != nil {
		t.Fatal(err)
	}
	named, err := Named("x")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if second, err := OnBriefly(dir); err == nil {
		second.Close()
		t.Error("took a lock that is held")
	}
	if second, err := NamedBriefly("x"); err == nil {
		second.Close()
		t.Error("took a named lock that is held")
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("gave up after %s", took)
	}
	first.Close()
	named.Close()
	for _, take := range []func() (*os.File, error){func() (*os.File, error) { return OnBriefly(dir) }, func() (*os.File, error) { return NamedBriefly("x") }} {
		free, err := take()
		if err != nil {
			t.Fatalf("a lock that is free: %v", err)
		}
		free.Close()
	}
}
