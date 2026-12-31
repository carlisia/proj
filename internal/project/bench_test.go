package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The projects of a workspace with 200 of them, as each look of the board reads them.
func BenchmarkCurrent(b *testing.B) {
	const projects = 200
	root := b.TempDir()
	b.Setenv("REXPROJ", root)
	for i := range projects {
		dir := filepath.Join(root, "work", fmt.Sprintf("P-%03d Some project", i+1))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		text := fmt.Sprintf("---\nstatus: active\nclaude_session: s%d\n---\n", i) + strings.Repeat("A line of the notes.\n", 200)
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(text), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if all, err := Current(root); err != nil || len(all) != projects {
			b.Fatalf("%d projects, %v", len(all), err)
		}
	}
}
