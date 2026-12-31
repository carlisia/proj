package claude

import (
	"os"
	"path/filepath"
	"testing"
)

// The first file that names the setting decides, in the order in which Claude Code reads them, and
// a file or a value that cannot be read leaves it unknown.
func TestRetentionIn(t *testing.T) {
	const user, shared, local, rootLocal, fetched, system, part = "config/settings.json", "dir/.claude/settings.json",
		"dir/.claude/settings.local.json", "root/.claude/settings.local.json", "config/remote-settings.json",
		"managed/managed-settings.json", "managed/managed-settings.d/team.json"
	for name, tt := range map[string]struct {
		files map[string]string
		want  Retention // File is under the folder of the test
	}{
		"no file at all":                   {nil, Retention{File: user, Unset: true}},
		"a file without the setting":       {map[string]string{user: `{"theme":"dark"}`}, Retention{File: user, Unset: true}},
		"the user's own":                   {map[string]string{user: `{"cleanupPeriodDays":365}`}, Retention{Days: 365, File: user}},
		"one day":                          {map[string]string{user: `{"cleanupPeriodDays":1}`}, Retention{Days: 1, File: user}},
		"written with a fraction of 0":     {map[string]string{user: `{"cleanupPeriodDays":90.0}`}, Retention{Days: 90, File: user}},
		"zero, which Claude Code refuses":  {map[string]string{user: `{"cleanupPeriodDays":0}`}, Retention{File: user}},
		"a negative number":                {map[string]string{user: `{"cleanupPeriodDays":-1}`}, Retention{File: user}},
		"half a day":                       {map[string]string{user: `{"cleanupPeriodDays":1.5}`}, Retention{File: user}},
		"a text":                           {map[string]string{user: `{"cleanupPeriodDays":"365"}`}, Retention{File: user}},
		"null":                             {map[string]string{user: `{"cleanupPeriodDays":null}`}, Retention{File: user}},
		"a file that is cut off":           {map[string]string{user: `{"cleanupPeriodDays":365`}, Retention{File: user}},
		"a damaged file before the user's": {map[string]string{shared: `{`, user: `{"cleanupPeriodDays":365}`}, Retention{File: user}},
		"the shared file of the folder":    {map[string]string{shared: `{"cleanupPeriodDays":7}`, user: `{"cleanupPeriodDays":365}`}, Retention{Days: 7, File: shared}},
		"the local file of the folder": {map[string]string{local: `{"cleanupPeriodDays":9}`, shared: `{"cleanupPeriodDays":7}`,
			user: `{"cleanupPeriodDays":365}`}, Retention{Days: 9, File: local}},
		"the local file of the repository": {map[string]string{rootLocal: `{"cleanupPeriodDays":11}`, local: `{"cleanupPeriodDays":9}`,
			user: `{"cleanupPeriodDays":365}`}, Retention{Days: 11, File: rootLocal}},
		"a local file that sets something else": {map[string]string{rootLocal: `{"model":"x"}`, local: `{}`, user: `{"cleanupPeriodDays":365}`},
			Retention{Days: 365, File: user}},
		"fetched for the account, and empty": {map[string]string{fetched: `{}`, user: `{"cleanupPeriodDays":365}`}, Retention{Days: 365, File: user}},
		"fetched for the account":            {map[string]string{fetched: `{"cleanupPeriodDays":5}`, user: `{"cleanupPeriodDays":365}`}, Retention{File: user, Org: fetched}},
		"a file of the system":               {map[string]string{system: `{"cleanupPeriodDays":5}`, user: `{"cleanupPeriodDays":365}`}, Retention{File: user, Org: system}},
		"a file of the system without it":    {map[string]string{system: `{"model":"x"}`, part: `{"env":{}}`}, Retention{File: user, Unset: true}},
		"a part of the system's settings":    {map[string]string{system: `{}`, part: `{"cleanupPeriodDays":5}`}, Retention{File: user, Org: part}},
		"a profile, which is no JSON":        {map[string]string{"managed/profile.plist": "bplist00\xd1\x01\x02_\x10\x11cleanupPeriodDays\x10\x05"}, Retention{File: user, Org: "managed/profile.plist"}},
		"another setting of a like name":     {map[string]string{system: `{"desktopSessionCleanupPeriodDays":5}`}, Retention{File: user, Unset: true}},
	} {
		t.Run(name, func(t *testing.T) {
			at := t.TempDir()
			under := func(file string) string { return filepath.Join(at, file) }
			t.Setenv("CLAUDE_CONFIG_DIR", under("config"))
			t.Setenv("HOME", under("home"))
			was := managed
			managed = []string{under(system), under("managed/managed-settings.d"), under("managed/profile.plist")}
			t.Cleanup(func() { managed = was })
			for file, text := range tt.files {
				if err := os.MkdirAll(filepath.Dir(under(file)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(under(file), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want := tt.want
			if want.File = under(want.File); want.Org != "" {
				want.Org = under(want.Org)
			}
			if got := RetentionIn(under("dir"), under("root")); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

// Files that are there and cannot be read leave the setting unknown, and those of an organization
// come first all the same.
func TestRetentionInWithFilesThatCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	at := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", at)
	t.Setenv("HOME", t.TempDir())
	was := managed
	managed = []string{filepath.Join(at, "managed.json")}
	t.Cleanup(func() { managed = was })
	user := filepath.Join(at, "settings.json")
	if err := os.WriteFile(user, []byte(`{"cleanupPeriodDays":365}`), 0o000); err != nil {
		t.Fatal(err)
	}
	if got, want := RetentionIn(at, ""), (Retention{File: user}); got != want {
		t.Errorf("the user's file cannot be read: got %+v, want %+v", got, want)
	}
	if err := os.WriteFile(managed[0], []byte(`{}`), 0o000); err != nil {
		t.Fatal(err)
	}
	if got, want := RetentionIn(at, ""), (Retention{File: user, Org: managed[0]}); got != want {
		t.Errorf("the organization's file cannot be read: got %+v, want %+v", got, want)
	}
}

// The local settings of a repository whose main folder is the home stay with the folder of the session.
func TestRetentionInLeavesOutTheHomeAsARepository(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	was := managed
	managed = nil
	t.Cleanup(func() { managed = was })
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.local.json"), []byte(`{"cleanupPeriodDays":3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	user := filepath.Join(home, ".claude", "settings.json")
	if got, want := RetentionIn(filepath.Join(home, "work"), home), (Retention{File: user, Unset: true}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
