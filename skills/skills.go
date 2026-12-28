// Package skills has the skills of this repository as text, so that the program carries them.
package skills

import _ "embed"

// Proj is the /proj skill for Claude Code, frontmatter and all.
//
//go:embed proj/SKILL.md
var Proj string
