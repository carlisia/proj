package lock

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClaim(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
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

func TestTry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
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
	if second, err := On(dir); err == nil || !strings.Contains(err.Error(), "stays locked") {
		t.Errorf("a second lock while the first is held: %v, %v", second, err)
	}
	held.Close()
	if third, err := On(dir); err != nil {
		t.Errorf("after the first was released: %v", err)
	} else {
		third.Close()
	}
}
