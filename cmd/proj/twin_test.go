package main

import (
	"testing"

	"github.com/carlisia/rex-proj/internal/rex"
	"github.com/carlisia/rex-proj/internal/task"
)

// A worker that was started from a second tab on a session is filed under the session, and
// not under that tab: it is on the card of the session once the tab has closed.
func TestAWorkerOfASecondTabIsFiledUnderTheSession(t *testing.T) {
	store := tasksOf(t, "")
	if err := store.Put(task.Task{ID: "fm/api", State: task.Working, Parent: task.Parent{Session: "s1", Block: "b2", PID: nobody}}); err != nil {
		t.Fatal(err)
	}
	first, second := rex.Pane{ID: "block:b1", Claude: "s1", PID: another}, rex.Pane{ID: "block:b2", Claude: "s1", PID: nobody}
	if on := tasksOn(store, map[string]rex.Pane{"s1": first, "block:b2": second}); on != "block:b2: fm/api working" {
		t.Errorf("with both tabs open: %q", on)
	}
	if tasks, err := store.List(); err != nil || len(tasks) != 1 || tasks[0].Parent.Session != "s1" {
		t.Errorf("the worker is filed as %+v, %v; want it under s1", tasks, err)
	}
	if on := tasksOn(store, map[string]rex.Pane{"s1": first}); on != "s1: fm/api working" {
		t.Errorf("after the second tab closed: %q", on)
	}
}
