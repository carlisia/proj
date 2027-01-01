package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestActivateCommand(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "work/P-001 api", "work/x_inActive/P-002 old api", "home/x_inActive/P-003 shed", "x_inActive/P-009 loose")
	const text = "---\nstatus: waiting\n---\n# Old\n"
	w.write(filepath.Join(root, "work", "x_inActive", "P-002 old api", "README.md"), text)
	if got, _ := completeInactive(nil, nil, ""); !slices.Equal(got, []string{"P-009 loose", "home/P-003 shed", "work/P-002 old api"}) {
		t.Errorf("offers %q", got)
	}
	for want, args := range map[string][]string{
		"work/P-001 api is not inactive": {"1", "api"},
		"there is home/P-003 shed":       {"3"},
		"no project matches":             {"77"},
		"activate PROJECT":               nil,
		"is empty":                       {""},
	} {
		if out, _, err := ran(activateCmd(), args...); err == nil || out != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("activate %q: %q, %v; want an error with %q", args, out, err, want)
		}
	}
	for at, args := range map[string][]string{
		"work/P-002 old api": {"2"},
		"home/P-003 shed":    {"home/3"},
		"P-009 loose":        {filepath.Join(root, "x_inActive", "P-009 loose")},
	} {
		dir := filepath.Join(root, at)
		if out, _, err := ran(activateCmd(), args...); err != nil || out != at+" is active again, in "+dir+"\n" || !isFolder(dir) {
			t.Errorf("activate %q: %q, %v", args, out, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(root, "work", "P-002 old api", "README.md")); err != nil || string(got) != text {
		t.Errorf("its README.md is %q, %v", got, err)
	}
}
