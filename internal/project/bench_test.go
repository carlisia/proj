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
	// "kept" is each look of a board after its first, with no README.md written since.
	notes := new(Notes)
	for name, current := range map[string]func(string) ([]Project, error){"read": Current, "kept": notes.Current} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if all, err := current(root); err != nil || len(all) != projects {
					b.Fatalf("%d projects, %v", len(all), err)
				}
			}
		})
	}
}

// What "proj record" compares at the end of a checkpoint that left every entry as it was: 300
// entries of the decisions file, with four other notes of 60 paragraphs beside it.
func BenchmarkFinish(b *testing.B) {
	const entries = 300
	b.Setenv("HOME", b.TempDir())
	b.Setenv("XDG_CACHE_HOME", "")
	dir := b.TempDir()
	sentence := func(n int) string {
		words := make([]string, 30)
		for i := range words {
			words[i] = fmt.Sprintf("word%d", (n*31+i)*7919%1500)
		}
		return strings.Join(words, " ")
	}
	notes := map[string]string{decisionsName: "# Decisions and dead ends\n\n## Decisions\n\n"}
	for i := range entries {
		notes[decisionsName] += "- " + sentence(i) + "\n"
	}
	for note := range 4 {
		name := fmt.Sprintf("%02d-notes.md", note+2)
		for i := range 60 {
			notes[name] += sentence(1000*(note+1)+i) + "\n\n"
		}
	}
	for name, text := range notes {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := Begin(dir, "s1"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if found, err := Finish(dir, "s1"); err != nil || found.Entries != entries || len(found.Gone) != 0 {
			b.Fatalf("%d entries, %d gone, %v", found.Entries, len(found.Gone), err)
		}
	}
}
