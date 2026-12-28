package main

import (
	"os"
	"strings"
	"testing"
)

// skill runs "proj skill" with these arguments and returns what it printed.
func skill(args ...string) (string, error) {
	var out strings.Builder
	cmd := skillCmd()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestSkillShowPrintsTheFileOfTheRepository(t *testing.T) {
	want, err := os.ReadFile("../../skills/proj/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := skill("show"); err != nil || got != string(want) {
		t.Errorf("show differs from skills/proj/SKILL.md: %v\n%s", err, got)
	}
}
