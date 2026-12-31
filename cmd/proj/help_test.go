package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What the help says beside what the code does, for the facts that no other test holds.
func TestHelpSaysWhatTheCodeDoes(t *testing.T) {
	w := newWorld(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	short := func(path string) string { return "\n  " + strings.Replace(path, home, "~", 1) + "/ " }
	skill, err := findSkill()
	if err != nil {
		t.Fatal(err)
	}
	kept, err := findKept()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(filepath.Dir(w.p.Dir), "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.p.CanMoveTo("work"); err == nil || !strings.Contains(err.Error(), "drag its folder") {
		t.Errorf("a project in no category: %v", err)
	}

	for _, test := range []struct {
		command string
		says    []string
	}{
		{"", []string{"REXPROJ            Directory that holds your projects (required for the\n", "CLAUDE_CONFIG_DIR", short(skill.dir), short(kept.dir), "\n  list ", "\n  update ", "\n  uninstall "}},
		{"open", []string{"the session\nbefore it is resumed", "A numbered project that has neither starts fresh"}},
		{"list", []string{"--inactive ", "--paths ", "needs its category too"}},
		{"move", []string{"One in no category is not moved"}},
		{"skill", []string{`"proj update"` + "\nupdates an installed skill too"}},
	} {
		out, err := projCmd(t, append(strings.Fields(test.command), "--help")...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		for _, says := range test.says {
			if !strings.Contains(string(out), says) {
				t.Errorf("proj %s --help does not say %q:\n%s", test.command, says, out)
			}
		}
	}
	// The commands that do without REXPROJ.
	t.Setenv("REXPROJ", "")
	for _, command := range []string{"skill status", "worker list", "uninstall --dry-run"} {
		if out, err := projCmd(t, strings.Fields(command)...).CombinedOutput(); err != nil {
			t.Errorf("proj %s without REXPROJ: %v\n%s", command, err, out)
		}
	}
}
