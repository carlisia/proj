package main

import (
	"io"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

// The note says how long Claude Code is set to keep a conversation, and names the file that says so.
func TestTheNoteNamesTheSettingOfThisUser(t *testing.T) {
	for name, tt := range map[string]struct {
		kept claude.Retention
		want string
	}{
		"not set": {claude.Retention{File: "HOME/.claude/settings.json", Unset: true},
			"Claude Code deletes conversations after 30 days by default, and you have not changed that. To keep them longer, set cleanupPeriodDays in ~/.claude/settings.json."},
		"set": {claude.Retention{Days: 365, File: "HOME/.claude/settings.json"},
			"Claude Code deletes conversations after 30 days by default; yours is set to 365 days (cleanupPeriodDays in ~/.claude/settings.json)."},
		"set to one day": {claude.Retention{Days: 1, File: "HOME/.claude/settings.json"},
			"Claude Code deletes conversations after 30 days by default; yours is set to 1 day (cleanupPeriodDays in ~/.claude/settings.json)."},
		"set for one folder": {claude.Retention{Days: 7, File: "/work/app/.claude/settings.local.json"},
			"Claude Code deletes conversations after 30 days by default; yours is set to 7 days (cleanupPeriodDays in /work/app/.claude/settings.local.json)."},
		"not known": {claude.Retention{File: "/elsewhere/settings.json"},
			"Claude Code deletes conversations after 30 days by default. To keep them longer, set cleanupPeriodDays in /elsewhere/settings.json."},
		"an organization's": {claude.Retention{File: "HOME/.claude/settings.json", Org: "/Library/Application Support/ClaudeCode/managed-settings.json"},
			"Claude Code deletes conversations after 30 days by default. Your organization's settings may say otherwise (see /Library/Application Support/ClaudeCode/managed-settings.json)."},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			tt.kept.File = strings.Replace(tt.kept.File, "HOME", home, 1)
			if got := deletes(tt.kept); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// On a terminal the note of an open breaks between words, and a command to paste stays whole.
func TestTheNoteBreaksBetweenWords(t *testing.T) {
	was := termWidth
	t.Cleanup(func() { termWidth = was })
	const (
		note    = "Starting fresh: the last session has no conversation on this computer. Either it was never used, it's on another computer, or Claude Code deleted it."
		command = "proj record 'work/P-026 Parser rewrite with a long title' --session 11111111-1111-4111-8111-111111111111"
	)
	for width, lines := range map[int]int{0: 2, 40: 5, 80: 3} {
		termWidth = func(io.Writer) int { return width }
		var out strings.Builder
		sayNote(&out, note+"\n"+command)
		said := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		if len(said) != lines || said[len(said)-1] != command || strings.Join(said[:len(said)-1], " ") != note {
			t.Errorf("at %d columns: %q", width, said)
		}
		for _, line := range said[:len(said)-1] {
			if width > 0 && len(line) > width {
				t.Errorf("at %d columns, a line of %d: %s", width, len(line), line)
			}
		}
	}
}
