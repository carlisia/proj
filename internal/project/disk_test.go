package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A category that cannot be read is named once, and its inactive folder, which lies in it, is not.
func TestAnUnreadableCategoryIsNamedOnce(t *testing.T) {
	root := filed(t, "P-001 a", "locked/P-002 b", "work/P-001 g")
	locked := filepath.Join(root, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	_, current := Current(root)
	_, search := Search(root, nil)
	_, tallies := Tallies(root)
	for name, err := range map[string]error{"Current": current, "Search": search, "Tallies": tallies} {
		if err == nil || strings.Count(err.Error(), locked) != 1 || strings.Contains(err.Error(), inactiveDir) {
			t.Errorf("%s: %v; want %s once", name, err, locked)
		}
	}
}

// A FAT disk lists a name with an accent in another spelling than the one it was made with, and
// the project that was just made is still not another one with its title.
func TestANewProjectIsNotItsOwnTwinOnADiskThatSpellsAnAccentApart(t *testing.T) {
	root := fatDisk(t)
	const title = "Caf\u00e9"
	dir, err := Create(root, title)
	if err != nil {
		t.Fatal(err)
	}
	if twin, err := Titled(root, title, dir); err != nil || twin != "" {
		t.Errorf("Titled but itself = %q, %v", twin, err)
	}
	second, err := Create(root, title)
	if err != nil {
		t.Fatal(err)
	}
	if twin, err := Titled(root, title, second); err != nil || !strings.HasPrefix(twin, "P-001 ") {
		t.Errorf("Titled with a twin = %q, %v", twin, err)
	}
}

// A workspace on a disk that is not connected is no folder to make.
func TestAWorkspaceOnADiskThatIsNotConnected(t *testing.T) {
	t.Setenv("REXPROJ", "/Volumes/no disk of rex-proj/ws")
	if _, err := Root(); err == nil || !strings.Contains(err.Error(), "on a disk that is not connected") || strings.Contains(err.Error(), "make it") {
		t.Errorf("Root = %v", err)
	}
	t.Setenv("REXPROJ", filepath.Join(t.TempDir(), "ws"))
	if _, err := Root(); err == nil || !strings.Contains(err.Error(), "make it, or name another") {
		t.Errorf("Root of a folder to make = %v", err)
	}
}
