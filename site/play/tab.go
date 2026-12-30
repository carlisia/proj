//go:build js && wasm

package main

import (
	"path/filepath"
	"strings"

	"github.com/carlisia/rex-proj/internal/project"
)

// checkpoint is the README.md that /proj wrote for the project of a session.
func (t talk) checkpoint() string {
	goal, next, _ := strings.Cut(t.recap, " Next: ")
	var lines []string
	for _, part := range []struct{ name, text string }{{"Goal", goal}, {"Settled", t.settled}, {"Next", next}} {
		if part.text != "" {
			lines = append(lines, "- **"+part.name+":** "+strings.ToUpper(part.text[:1])+part.text[1:])
		}
	}
	return strings.Join(lines, "\n")
}

// tab is what the tab of a session shows, for the page to draw: a fresh one, or the one that a
// project or a row has. It is empty for a project that never had one, and for a fresh one that has
// no checkpoint to read.
func (w *world) tab(p project.Project, fresh bool) map[string]any {
	t, has := w.talks[p.Session]
	if !has {
		t.model = opus
	}
	name := strings.SplitN(t.model, "-", 3) // claude, the family and the version
	shown := map[string]any{
		"model": strings.ToUpper(name[1][:1]) + name[1][1:] + " " + strings.ReplaceAll(name[2], "-", "."),
		"dir":   "~/code/" + t.dir,
	}
	tool := func(name, on, result string) any { return map[string]any{"tool": name, "on": on, "result": result} }
	says := func(text string) any { return map[string]any{"says": text} }
	switch {
	case !has, fresh && p.Checkpoint == "":
		shown["dir"] = "~/.../" + filepath.Base(p.Dir)
	case fresh:
		shown["you"] = "Continue the work checkpointed in \u201cREADME.md\u201d. Read that file first, then the files it points to as you need them."
		shown["steps"] = []any{tool("Read", "README.md", "Read the checkpoint"), says("This is where the work stands:\n\n" + t.checkpoint())}
	default:
		var steps []any
		for i, s := range t.steps {
			switch s := s.(type) {
			case string:
				steps = append(steps, says(s))
			case step:
				result := ""
				if t.state == "working" && i == len(t.steps)-1 {
					result = "Running..."
				}
				steps = append(steps, tool("Bash", s.command, result))
			}
		}
		shown["you"], shown["steps"], shown["error"] = t.you, steps, t.asks
		shown["place"], shown["name"] = t.place()
	}
	return shown
}
