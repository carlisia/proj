package main

import (
	"strings"
	"testing"
)

// A script that mistypes a command must not go on as if it had worked.
func TestAMistypedCommandFails(t *testing.T) {
	workersOf(t, "s1")
	for command, want := range map[string]string{
		"worker finish api": `unknown command "finish" for "proj worker"; it has done, list, parent, run, set, start`,
		"skill install":     `unknown command "install" for "proj skill"; it has setup, show, status, uninstall`,
		"completion tcsh":   `unknown command "tcsh" for "proj completion"; it has bash, fish, powershell, zsh`,
	} {
		out, err := projCmd(t, strings.Fields(command)...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), want) || strings.Contains(string(out), "Usage:") {
			t.Errorf("proj %s: %v\n%s", command, err, out)
		}
	}
	for _, command := range []string{"worker", "skill", "completion"} {
		if out, err := projCmd(t, command).CombinedOutput(); err != nil || !strings.Contains(string(out), "Available Commands:") {
			t.Errorf("proj %s: %v\n%s", command, err, out)
		}
	}
}

// A word too many is no command. The error shows what there is to type.
func TestAWordTooManyIsNoCommand(t *testing.T) {
	workersOf(t, "s1")
	for _, command := range []string{"categories", "board", "worker list", "worker parent", "update", "uninstall", "skill setup", "skill status", "skill uninstall", "skill show"} {
		out, err := projCmd(t, append(strings.Fields(command), "x")...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "wrong number of arguments: 1; the command is: proj "+command) {
			t.Errorf("proj %s x: %v\n%s", command, err, out)
		}
	}
	if out, err := projCmd(t, "upgrade").CombinedOutput(); err == nil || !strings.Contains(string(out), "Did you mean this?\n\tupdate\n") {
		t.Errorf("proj upgrade: %v\n%s", err, out)
	}
}
