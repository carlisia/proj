package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/github"
	"github.com/carlisia/rex-proj/internal/project"
)

// gitHub stands in for the releases of rex-proj on GitHub.
type gitHub struct {
	latest  string            // the tag of the latest release
	files   map[string][]byte // of the latest release, by name
	asked   []string
	broken  bool   // the archive breaks off half way
	arrived func() // runs when the archive is asked for
}

func (g *gitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.asked = append(g.asked, r.URL.Path)
	name := filepath.Base(r.URL.Path)
	data, there := g.files[name]
	switch r.URL.Path {
	case "/latest/download/" + name:
		if g.latest == "" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/download/"+g.latest+"/"+name, http.StatusFound)
	case "/download/" + g.latest + "/" + name:
		if !there {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(name, ".tar.gz") && g.arrived != nil {
			g.arrived()
		}
		if strings.HasSuffix(name, ".tar.gz") && g.broken {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			data = data[:len(data)/2]
		}
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}

func archiveName() string { return "proj_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz" }

// packed is an archive as .goreleaser.yaml makes it, with this text as the program.
func packed(t *testing.T, program string) []byte {
	t.Helper()
	var all bytes.Buffer
	zipped := gzip.NewWriter(&all)
	files := tar.NewWriter(zipped)
	for _, file := range [][2]string{{"LICENSE", "a license"}, {"README.md", "# rex-proj"}, {"proj", program}} {
		head := &tar.Header{Name: file[0], Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(file[1]))}
		if err := files.WriteHeader(head); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(files, file[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(files.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	return all.Bytes()
}

// release makes a program the latest release, with its checksum.
func (g *gitHub) release(t *testing.T, tag, program string) {
	t.Helper()
	archive := packed(t, program)
	g.latest = tag
	g.files = map[string][]byte{
		archiveName(): archive,
		checksums:     fmt.Appendf(nil, "%x  other.tar.gz\n%x  %s\n", sha256.Sum256(nil), sha256.Sum256(archive), archiveName()),
	}
}

// projOf is a program that says it has a version, and that for the rest is this proj, with the
// skill that is built into it.
func projOf(t *testing.T, version string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return "#!/bin/sh\n[ \"$1\" = --version ] && echo 'proj version " + version + "' && exit\n" +
		asProj + "=1 exec '" + self + "' '-test.run=^TestProj$' -- \"$@\"\n"
}

// updateWorld has a proj of a version in a folder of its own, a GitHub, and an empty config
// folder of Claude Code. It returns the path of that proj.
func updateWorld(t *testing.T, installed string) (hub *gitHub, file string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("GORACE", "atexit_sleep_ms=0") // or every proj that is run takes a second with -race
	skillPlace(t)
	bin, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(bin, "proj")
	if err := os.WriteFile(file, []byte(projOf(t, installed)), 0o755); err != nil {
		t.Fatal(err)
	}
	hub = &gitHub{}
	hub.release(t, "v0.3.0", projOf(t, "v0.3.0"))
	server := httptest.NewServer(hub)
	wasReleases, wasVersion, wasExecutable := github.Releases, version, executable
	t.Cleanup(func() {
		server.Close()
		github.Releases, version, executable = wasReleases, wasVersion, wasExecutable
	})
	github.Releases = server.URL
	version = func() string { return installed }
	executable = func() (string, error) { return file, nil }
	return hub, file
}

// updated runs "proj update" with these arguments and returns what it printed.
func updated(args ...string) (string, error) {
	var out strings.Builder
	cmd := updateCmd()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func textOf(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// alone fails the test when a folder has anything but one file.
func alone(t *testing.T, file string) {
	t.Helper()
	if entries, err := os.ReadDir(filepath.Dir(file)); err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(file) {
		t.Errorf("the folder has %v, %v; want %s alone", entries, err, filepath.Base(file))
	}
}

func TestUpdatePutsTheLatestReleaseInPlace(t *testing.T) {
	hub, file := updateWorld(t, "v0.2.0")
	put(t, filepath.Join(filepath.Dir(file), newName+"1"), "half") // of a run that was killed
	if err := os.Chmod(file, 0o700); err != nil {
		t.Fatal(err)
	}
	was := tree(t, filepath.Dir(file))
	out, err := updated("--dry-run")
	if err != nil || !strings.Contains(out, "would update: "+file+" from v0.2.0 to v0.3.0\n") || tree(t, filepath.Dir(file)) != was {
		t.Errorf("--dry-run: %q, %v", out, err)
	}
	out, err = updated()
	if err != nil || !strings.HasPrefix(out, "updating to v0.3.0, which has to be downloaded first\nupdated: "+file+" from v0.2.0 to v0.3.0\n") ||
		!strings.Contains(out, "the /rex-proj-checkpoint skill is not installed; to install it: proj skill setup") {
		t.Errorf("update: %q, %v", out, err)
	}
	if textOf(t, file) != projOf(t, "v0.3.0") {
		t.Error("the program is not that of the release")
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the program is %v, %v", info, err)
	}
	alone(t, file)
	wantState(t, "missing")
	if last := hub.asked[len(hub.asked)-1]; last != "/download/v0.3.0/"+archiveName() {
		t.Errorf("asked for %v", hub.asked)
	}
}

func TestUpdateNeverGoesBack(t *testing.T) {
	for _, test := range []struct {
		installed, says string
		asks, updates   bool
	}{
		{"v0.2.9", "updated: ", true, true},
		{"v0.3.0-rc.1", "updated: ", true, true},
		{"v0.3.0", "already the latest release: ", true, false},
		{"v0.3.1-rc.1", "left alone: ", true, false},
		{"v0.10.0", "left alone: ", true, false},
		{"v1.0.0", "left alone: ", true, false},
		{"v0.2.1-0.20261230025855-a5cc949ed5ab", "go build -o ", false, false},
		{"v0.2.1-0.20261230025855-a5cc949ed5ab+dirty", "go build -o ", false, false},
		{"v0.0.0-20261230025855-a5cc949ed5ab", "go build -o ", false, false},
		{"v0.2.0+dirty", "go build -o ", false, false},
		{"(devel)", "go build -o ", false, false},
		{"", "of no known version, which is no release", false, false},
	} {
		hub, file := updateWorld(t, test.installed)
		was := tree(t, filepath.Dir(file))
		out, err := updated()
		if err != nil || !strings.Contains(out, test.says) || !strings.Contains(out, file) {
			t.Errorf("%s: %q, %v; want %q", test.installed, out, err, test.says)
		}
		if changed := tree(t, filepath.Dir(file)) != was; changed != test.updates {
			t.Errorf("%s: the program was updated: %v", test.installed, changed)
		}
		if asked := len(hub.asked) > 0; asked != test.asks {
			t.Errorf("%s: asked GitHub for %v", test.installed, hub.asked)
		}
	}
}

// Whatever goes wrong, the program is as it was, and nothing else is left in its folder.
func TestUpdateThatFailsLeavesTheProgram(t *testing.T) {
	for name, test := range map[string]struct {
		breaks func(hub *gitHub, file string)
		says   []string
	}{
		"no network":        {func(*gitHub, string) { github.Releases = "http://127.0.0.1:1" }, []string{"cannot reach", "check your connection"}},
		"no release":        {func(hub *gitHub, _ string) { hub.latest = "" }, []string{"404", "try again later"}},
		"a strange tag":     {func(hub *gitHub, _ string) { hub.latest = "nightly" }, []string{"no release of rex-proj"}},
		"a pre-release":     {func(hub *gitHub, _ string) { hub.latest = "v0.4.0-rc.1" }, []string{"no release of rex-proj"}},
		"a wrong checksum":  {func(hub *gitHub, _ string) { hub.files[archiveName()] = packed(t, "bad") }, []string{"does not match its checksum", "run the command again"}},
		"no checksum":       {func(hub *gitHub, _ string) { hub.files[checksums] = nil }, []string{"no checksum for " + archiveName()}},
		"no archive":        {func(hub *gitHub, _ string) { delete(hub.files, archiveName()) }, []string{"404"}},
		"a broken download": {func(hub *gitHub, _ string) { hub.broken = true }, []string{"broke off", "check your connection"}},
		"no program inside": {func(hub *gitHub, _ string) { hub.empty(t) }, []string{"the archive has no proj"}},
		"one that fails":    {func(hub *gitHub, _ string) { hub.release(t, "v0.3.0", "#!/bin/sh\necho no >&2; exit 1\n") }, []string{"does not start on this computer", "no"}},
		"one that hangs": {func(hub *gitHub, _ string) {
			runLimit = 300 * time.Millisecond
			hub.release(t, "v0.3.0", "#!/bin/sh\nexec sleep 30\n")
		}, []string{"does not start on this computer: no answer in 300ms"}},
		"another version":    {func(hub *gitHub, _ string) { hub.release(t, "v0.3.0", projOf(t, "v0.1.0")) }, []string{"says that it is"}},
		"a full disk":        {func(*gitHub, string) { flush = func(*os.File) error { return syscall.ENOSPC } }, []string{"cannot be written", "no space left"}},
		"a protected folder": {func(_ *gitHub, file string) { _ = os.Chmod(filepath.Dir(file), 0o555) }, []string{"cannot be written to", howToInstall}},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "a protected folder" && os.Getuid() == 0 {
				t.Skip("root writes everywhere")
			}
			hub, file := updateWorld(t, "v0.2.0")
			_, skillFile := skillPlace(t)
			put(t, skillFile, skillCopy()+"mine\n")
			t.Cleanup(func() {
				flush, runLimit = project.Flush, time.Minute
				_ = os.Chmod(filepath.Dir(file), 0o755)
			})
			test.breaks(hub, file)
			out, err := updated()
			for _, says := range append(test.says, "nothing was changed: "+file+" is still v0.2.0") {
				if err == nil || !strings.Contains(err.Error(), says) {
					t.Errorf("%q, %v; want %q", out, err, says)
				}
			}
			if textOf(t, file) != projOf(t, "v0.2.0") || textOf(t, skillFile) != skillCopy()+"mine\n" {
				t.Error("the program or the skill was changed")
			}
			alone(t, file)
			alone(t, skillFile)
		})
	}
}

// empty makes the latest release one whose archive has no proj.
func (g *gitHub) empty(t *testing.T) {
	t.Helper()
	var all bytes.Buffer
	zipped := gzip.NewWriter(&all)
	if err := errors.Join(tar.NewWriter(zipped).Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	g.files[archiveName()] = all.Bytes()
	g.files[checksums] = fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(all.Bytes()), archiveName())
}

func TestUpdateThatIsStoppedLeavesTheProgram(t *testing.T) {
	hub, file := updateWorld(t, "v0.2.0")
	ctx, stop := context.WithCancel(t.Context())
	hub.arrived = stop
	err := update(ctx, io.Discard, false)
	if err == nil || !strings.HasPrefix(err.Error(), "stopped\nnothing was changed") {
		t.Errorf("stopped: %v", err)
	}
	if textOf(t, file) != projOf(t, "v0.2.0") {
		t.Error("the program was changed")
	}
	alone(t, file)
}

func TestUpdateFollowsALinkAndKeepsIt(t *testing.T) {
	_, file := updateWorld(t, "v0.2.0")
	link := filepath.Join(t.TempDir(), "proj")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	executable = func() (string, error) { return link, nil }
	out, err := updated()
	if err != nil || !strings.Contains(out, link+" is a link to "+file) || !strings.Contains(out, "updated: "+file) {
		t.Errorf("%q, %v", out, err)
	}
	if to, err := os.Readlink(link); err != nil || to != file {
		t.Errorf("the link leads to %q, %v", to, err)
	}
	if textOf(t, file) != projOf(t, "v0.3.0") {
		t.Error("the file behind the link was not updated")
	}
}

func TestUpdateLeavesTheProgramOfAPackageManager(t *testing.T) {
	for at, manager := range map[string]string{
		"Cellar/proj/0.2.0/bin":                            "Homebrew",
		".local/share/mise/installs/proj/0.2.0":            "mise",
		".local/share/mise/installs/go-rex-proj/0.2.0/bin": "mise",
		".asdf/installs/proj/0.2.0/bin":                    "asdf",
		".local/share/aquaproj-aqua/pkgs/github_release/x": "aqua",
		// "go install" put it there.
		".local/share/mise/installs/go/1.27.5/bin": "",
		".asdf/installs/golang/1.27.5/bin":         "",
	} {
		t.Run(at, func(t *testing.T) {
			hub, file := updateWorld(t, "v0.2.0")
			installed := filepath.Join(filepath.Dir(file), at, "proj")
			put(t, installed, projOf(t, "v0.2.0"))
			if err := os.Chmod(installed, 0o755); err != nil {
				t.Fatal(err)
			}
			executable = func() (string, error) { return installed, nil }
			out, err := updated()
			if manager == "" {
				if err != nil || !strings.Contains(out, "updated: "+installed) || textOf(t, installed) != projOf(t, "v0.3.0") {
					t.Errorf("%q, %v", out, err)
				}
				return
			}
			if err != nil || !strings.Contains(out, "left alone: "+installed+" belongs to "+manager+";") || len(hub.asked) > 0 {
				t.Errorf("%q, %v, asked for %v", out, err, hub.asked)
			}
			if textOf(t, installed) != projOf(t, "v0.2.0") {
				t.Error("the program was changed")
			}
		})
	}
}

// The program and the skill go together: the skill that is installed is the one of the program
// that is there at the end.
func TestUpdateRefreshesTheSkill(t *testing.T) {
	const older = "---\nname: rex-proj-checkpoint\n---\n" + skillMark + " in other words. -->\nold guide\n"
	for _, installed := range []string{"v0.2.0", "v0.3.0", "(devel)"} {
		for name, test := range map[string]struct {
			before, state, says string
			keeps               bool
		}{
			"current":  {skillCopy(), "current", "the /rex-proj-checkpoint skill is up to date", false},
			"outdated": {older, "current", "updated the /rex-proj-checkpoint skill", true},
			"edited":   {skillCopy() + "mine\n", "current", "updated the /rex-proj-checkpoint skill", true},
			// As go install or an update that failed at the skill leaves it.
			"of another version": {copyOfAnother(), "current", "updated the /rex-proj-checkpoint skill", false},
			"foreign":            {ownSkill, "foreign", "left alone, since rex-proj did not install it", false},
		} {
			t.Run(installed+" "+name, func(t *testing.T) {
				updateWorld(t, installed)
				dir, file := skillPlace(t)
				put(t, file, test.before)
				was := tree(t, dir)
				if out, err := updated("--dry-run"); err != nil || tree(t, dir) != was || !strings.Contains(out, "/rex-proj-checkpoint skill") {
					t.Errorf("--dry-run: %q, %v", out, err)
				}
				out, err := updated()
				if err != nil || !strings.Contains(out, test.says) {
					t.Errorf("%q, %v; want %q", out, err, test.says)
				}
				wantState(t, test.state)
				kept, _ := filepath.Glob(filepath.Join(dir, "SKILL.kept-*.md"))
				if (len(kept) == 1) != test.keeps {
					t.Fatalf("kept %v", kept)
				}
				if test.keeps && (textOf(t, kept[0]) != test.before || !strings.Contains(out, kept[0])) {
					t.Errorf("%s has %q; said %q", kept[0], textOf(t, kept[0]), out)
				}
			})
		}
	}
}

// A skill that this rex-proj installed and nobody changed has nothing worth keeping.
func TestUpdateReplacesItsOwnSkillWithoutACopy(t *testing.T) {
	hub, _ := updateWorld(t, "v0.2.0")
	_, file := skillPlace(t)
	put(t, file, skillCopy())
	next := "#!/bin/sh\ncase \"$1 $2\" in\n--version*) echo proj version v0.3.0;;\n'skill status') echo 'outdated     x';;\n" +
		"'skill setup') echo next >\"$CLAUDE_CONFIG_DIR/skills/rex-proj-checkpoint/SKILL.md\";;\nesac\n"
	hub.release(t, "v0.3.0", next)
	if out, err := updated(); err != nil || !strings.Contains(out, "updated the /rex-proj-checkpoint skill") {
		t.Errorf("%q, %v", out, err)
	}
	if textOf(t, file) != "next\n" {
		t.Error("the skill is not that of the new program")
	}
	alone(t, file)
}

func TestUpdateSaysWhenTheSkillIsLeftBehind(t *testing.T) {
	hub, file := updateWorld(t, "v0.2.0")
	_, skillFile := skillPlace(t)
	put(t, skillFile, skillCopy())
	hub.release(t, "v0.3.0", "#!/bin/sh\n[ \"$1\" = --version ] && echo proj version v0.3.0 && exit\necho 'Error: no room' >&2\nexit 1\n")
	out, err := updated()
	if err == nil || !strings.Contains(out, "updated: "+file) || err.Error() != "the /rex-proj-checkpoint skill was not updated: no room; to update it: proj skill setup" {
		t.Errorf("%q, %v", out, err)
	}
	if textOf(t, skillFile) != skillCopy() {
		t.Error("the skill was changed")
	}
}
