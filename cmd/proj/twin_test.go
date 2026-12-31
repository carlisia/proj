package main

import (
	"testing"

	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/worker"
)

// A worker that was started from a second tab on a session is filed under the session, and
// not under that tab: it is on the card of the session once the tab has closed.
func TestAWorkerOfASecondTabIsFiledUnderTheSession(t *testing.T) {
	store := workersOf(t, "")
	if err := store.Put(worker.Worker{ID: "fm/api", State: worker.Working, Parent: worker.Parent{Session: "s1", Pane: "b2", PID: nobody}}); err != nil {
		t.Fatal(err)
	}
	first, second := sessions.OpenSession{Pane: "block:b1", Claude: "s1", PID: another}, sessions.OpenSession{Pane: "block:b2", Claude: "s1", PID: nobody}
	if on := workersOn(store, map[string]sessions.OpenSession{"s1": first, "block:b2": second}); on != "block:b2: fm/api working" {
		t.Errorf("with both tabs open: %q", on)
	}
	if workers, err := store.List(); err != nil || len(workers) != 1 || workers[0].Parent.Session != "s1" {
		t.Errorf("the worker is filed as %+v, %v; want it under s1", workers, err)
	}
	if on := workersOn(store, map[string]sessions.OpenSession{"s1": first}); on != "s1: fm/api working" {
		t.Errorf("after the second tab closed: %q", on)
	}
}
