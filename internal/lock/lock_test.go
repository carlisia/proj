package lock

import (
	"errors"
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
