// Package skills has the skills of this repository as text, so that the program carries them.
package skills

import _ "embed"

// Proj is the /rex-proj-checkpoint skill for Claude Code, frontmatter and all.
//
//go:embed rex-proj-checkpoint/SKILL.md
var Proj string
