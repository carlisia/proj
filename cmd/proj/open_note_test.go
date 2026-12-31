package main

import (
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
