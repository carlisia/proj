package main

import (
	"os"
	"path/filepath"
	"slices"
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
	if err := w.p.CanMoveTo("work"); err == nil || !strings.Contains(err.Error(), "move its folder") {
		t.Errorf("a project in no category: %v", err)
	}

	for _, test := range []struct {
		command string
		says    []string
	}{
		{"", []string{"REXPROJ            Directory that holds your projects (required for the\n", "CLAUDE_CONFIG_DIR", short(skill.dir), short(kept.dir), "\n  list ", "\n  update ", "\n  uninstall "}},
		{"open", []string{"is gone,\nthe session before it is resumed", "A numbered project that has neither starts\nfresh"}},
		{"list", []string{"--no-archived ", "--archived ", "--status ", "--paths ", "-0, --null ", "--category work,research"}},
		{"move", []string{"One in no category is not moved", "--all "}},
		{"record", []string{"$CLAUDE_CODE_SESSION_ID)"}},
		{"board", []string{"$PROJ_NOTIFY)"}},
		{"skill", []string{`"proj update" updates an installed skill too`}},
		{"skill setup", []string{"Use --force to replace it: its text is kept\nbeside the new one."}},
		{"skill uninstall", []string{"It goes with any changes that you made to it."}},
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

// A line that is wider than the terminal breaks in the middle of a word, and the columns with it.
func TestHelpFitsATerminal(t *testing.T) {
	newWorld(t)
	seen := 0
	var walk func(command ...string)
	walk = func(command ...string) {
		seen++
		out, err := projCmd(t, append(command, "--help")...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		for line := range strings.Lines(string(out)) {
			if line = strings.TrimRight(line, "\n"); len(line) > helpWidth {
				t.Errorf("proj %s --help has a line of %d columns: %s", strings.Join(command, " "), len(line), line)
			}
			// The words of an example are on a line above it, so that its line is the command alone.
			if before, _, said := strings.Cut(line, "  # "); said && strings.TrimSpace(before) != "" {
				t.Errorf("proj %s --help has words after a command: %s", strings.Join(command, " "), line)
			}
		}
		// The groups of proj itself have a heading each.
		for _, heading := range []string{"Available Commands:", "Projects:", "The board:", "For agents and scripts:", "rex-proj itself:"} {
			_, under, _ := strings.Cut(string(out), "\n"+heading+"\n")
			under, _, _ = strings.Cut(under, "\n\n")
			for line := range strings.Lines(under) {
				walk(append(slices.Clone(command), strings.Fields(line)[0])...)
			}
		}
	}
	walk()
	if seen < 27 {
		t.Errorf("only %d commands were found", seen)
	}
	// The same flags are in the error for one that a command does not have.
	out, _ := projCmd(t, "worker", "start", "x", "--nope").CombinedOutput()
	for line := range strings.Lines(string(out)) {
		if len(strings.TrimRight(line, "\n")) > helpWidth {
			t.Errorf("the error for an unknown flag has the line %s", line)
		}
	}
}

// The help can end up in a log or a chat, so it names the variables and prints nothing that is in them.
func TestHelpPrintsNoValueOfTheEnvironment(t *testing.T) {
	newWorld(t)
	t.Setenv("PROJ_NOTIFY", "curl secret-token")
	t.Setenv("CLAUDE_CODE_SESSION_ID", old)
	for command, name := range map[string]string{"board": "$PROJ_NOTIFY", "record": "$CLAUDE_CODE_SESSION_ID"} {
		out, err := projCmd(t, command, "--help").CombinedOutput()
		if err != nil || strings.Contains(string(out), "secret-token") || strings.Contains(string(out), old) || !strings.Contains(string(out), name) {
			t.Errorf("proj %s --help: %v\n%s", command, err, out)
		}
	}
}
