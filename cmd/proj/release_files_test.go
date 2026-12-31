package main

import (
	"debug/buildinfo"
	"os"
	"path/filepath"
	"testing"
)

// The archives and the checksums that GoReleaser wrote to the folder $PROJ_RELEASE are those that
// "proj update" asks for and can install. On the tag of a release, the programs have that version.
func TestUpdateTakesWhatGoReleaserBuilds(t *testing.T) {
	dist := os.Getenv("PROJ_RELEASE")
	if dist == "" {
		t.Skip("needs the folder of a release in PROJ_RELEASE: goreleaser release --snapshot --clean")
	}
	sums, err := os.ReadFile(filepath.Join(dist, checksums))
	if err != nil {
		t.Fatal(err)
	}
	files, stamped := map[string][]byte{checksums: sums}, ""
	for _, arch := range []string{"amd64", "arm64"} {
		name := "proj_darwin_" + arch + ".tar.gz"
		archive, err := os.ReadFile(filepath.Join(dist, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = archive
		if err := matches(sums, name, archive); err != nil {
			t.Error(err)
		}
		program, err := os.Create(filepath.Join(t.TempDir(), "proj"))
		if err != nil {
			t.Fatal(err)
		}
		defer program.Close()
		if err := unpack(archive, program); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		info, err := buildinfo.Read(program)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		stamped = info.Main.Version
		if tag := os.Getenv("GITHUB_REF_NAME"); os.Getenv("GITHUB_REF_TYPE") == "tag" && stamped != tag {
			t.Errorf("the program in %s is %q, want %s", name, stamped, tag)
		}
	}

	// The whole of an update, on the processor of this computer.
	hub, file := updateWorld(t, "v0.2.0")
	hub.latest, hub.files = stamped, files
	p, err := findProgram()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.replace(t.Context(), stamped); err != nil {
		t.Fatal(err)
	}
	if info, err := buildinfo.ReadFile(file); err != nil || info.Main.Version != stamped {
		t.Errorf("in place is %+v, %v; want %s", info, err, stamped)
	}
	alone(t, file)
}
