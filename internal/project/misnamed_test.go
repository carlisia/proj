package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAMisnamedWorkspaceSaysHowToWriteIt(t *testing.T) {
	workspace := t.TempDir()
	projects := filepath.Join(workspace, projectsDir)
	if err := os.Mkdir(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	for named, want := range map[string]string{
		"~/work":       `write it as "$HOME/work"`,
		projects:       "the folder that holds it: " + workspace,
		projects + "/": "the folder that holds it: " + workspace,
	} {
		t.Setenv("REXPROJ", named)
		for name, root := range map[string]func() (string, error){"Root": Root, "NewRoot": NewRoot} {
			if got, err := root(); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s with REXPROJ=%q: %q, %v; want an error with %q", name, named, got, err, want)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(projects, projectsDir)); err == nil {
		t.Error("there is a workspace inside the folder of the projects")
	}
}
