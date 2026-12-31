package main

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/lock"
)

// releases is where GitHub has the releases of rex-proj. A test puts a server of its own there.
var releases = "https://github.com/carlisia/rex-proj/releases"

// howToInstall is the part of the README on both ways to install rex-proj.
const howToInstall = "https://github.com/carlisia/rex-proj#install"

// executable is os.Executable, and version what Go stamped into this program: the tag of a
// release, or a version made from the commit of any other build. A test puts others there.
var (
	executable = os.Executable
	version    = func() string {
		if info, ok := debug.ReadBuildInfo(); ok {
			return info.Main.Version
		}
		return ""
	}
)

func updateCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update rex-proj to the latest release, and the /proj skill with it",
		Long: "Update rex-proj to the latest release, and the /proj skill with it.\n\n" +
			"The release comes from GitHub, which rex-proj contacts for this command alone.\n" +
			"It takes the place of the program only once it has matched its checksum and has\n" +
			"started, so a run that fails or is stopped leaves the program as it was. A board\n" +
			"that is open goes on as it is until you open it again.\n\n" +
			"A program that was built from a checkout, that is newer than the latest release\n" +
			"or that a package manager installed is left alone.\n\n" +
			"The skill is updated also when the program is not. If it may have changes of\n" +
			"yours, the text that was there is kept beside it. A skill that is not installed,\n" +
			"or that rex-proj did not install, is left as it is.",
		Args: cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// A download that is stopped takes its half of a file with it.
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			defer stop()
			return update(ctx, cmd.OutOrStdout(), dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report what would change without changing anything")
	return cmd
}

func update(ctx context.Context, out io.Writer, dryRun bool) error {
	program, err := findProgram()
	if err != nil {
		return err
	}
	if program.link != "" {
		fmt.Fprintf(out, "%s is a link to %s, which is the file meant here\n", program.link, program.file)
	}
	now := cmp.Or(version(), "of no known version")
	if program.manager != "" {
		fmt.Fprintf(out, "left alone: %s belongs to %s; update it there\n", program.file, program.manager)
		return updateSkill(ctx, out, program.file, dryRun)
	}
	if !isRelease(now) {
		fmt.Fprintf(out, "left alone: %s is %s, which is no release\n", program.file, now)
		fmt.Fprintf(out, "to update it, pull in the checkout that it was built from, and run there: go build -o %s ./cmd/proj\n", quoted(program.file))
		fmt.Fprintf(out, "to have the latest release in its place: %s\n", howToInstall)
		return updateSkill(ctx, out, program.file, dryRun)
	}

	latest, err := latestRelease(ctx)
	if err != nil {
		return asBefore(ctx, program.file, now, err)
	}
	if !newer(latest, now) {
		if latest == now {
			fmt.Fprintf(out, "already the latest release: %s is %s\n", program.file, now)
		} else {
			fmt.Fprintf(out, "left alone: %s is %s, and the latest release is %s\n", program.file, now, latest)
		}
		return updateSkill(ctx, out, program.file, dryRun)
	}
	if dryRun {
		fmt.Fprintf(out, "would update: %s from %s to %s\n", program.file, now, latest)
		return updateSkill(ctx, out, "", dryRun)
	}
	if err := program.replace(ctx, latest); err != nil {
		return asBefore(ctx, program.file, now, err)
	}
	fmt.Fprintf(out, "updated: %s from %s to %s\n", program.file, now, latest)
	return updateSkill(ctx, out, program.file, dryRun)
}

// asBefore is the error of an update that left the program as it was.
func asBefore(ctx context.Context, file, now string, err error) error {
	if ctx.Err() != nil {
		err = errors.New("stopped")
	}
	return fmt.Errorf("%w\nnothing was changed: %s is still %s", err, file, now)
}

// program is the file that this proj was started from.
type program struct {
	file    string // no link, and in no folder that is one
	link    string // the link that proj was started through, or ""
	manager string // the package manager that the file belongs to, or ""
}

func findProgram() (program, error) {
	started, err := executable()
	if err != nil {
		return program{}, err
	}
	file, err := filepath.EvalSymlinks(started)
	if err != nil {
		return program{}, err
	}
	p := program{file: file}
	if info, err := os.Lstat(started); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		p.link = started
	}
	// Each of these keeps what it installs in folders of its own, and links to it.
	for _, m := range []struct{ folder, name string }{
		{"/Cellar/", "Homebrew"}, {"/Caskroom/", "Homebrew"}, {"/nix/store/", "Nix"}, {"/opt/local/", "MacPorts"},
	} {
		if strings.Contains(file, m.folder) {
			p.manager = m.name
		}
	}
	return p, nil
}

var (
	tag = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?$`)
	// Go makes such a version for a commit that has no tag.
	untagged = regexp.MustCompile(`[-.]\d{14}-[0-9a-f]{12}$`)
)

func isRelease(version string) bool {
	return tag.MatchString(version) && !untagged.MatchString(version)
}

// newer reports whether a release that is no pre-release comes after another release.
func newer(release, than string) bool {
	a, b := tag.FindStringSubmatch(release), tag.FindStringSubmatch(than)
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return b[4] != ""
}

const checksums = "checksums.txt"

// latestRelease returns the tag of the latest release, which is never a pre-release. The fixed
// URL of a file leads to the same file under that tag.
func latestRelease(ctx context.Context) (string, error) {
	from := releases + "/latest/download/" + checksums
	answer, _, err := get(ctx, from, func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
	if err != nil {
		return "", err
	}
	to, err := answer.Location()
	if err != nil {
		return "", fmt.Errorf("%s names no release; try again later", from)
	}
	latest := path.Base(path.Dir(to.Path))
	if !isRelease(latest) || strings.Contains(latest, "-") {
		return "", fmt.Errorf("%s leads to %s, which is no release of rex-proj; try again later", from, to)
	}
	return latest, nil
}

// fetch returns a file of a release.
func fetch(ctx context.Context, release, name string) ([]byte, error) {
	_, data, err := get(ctx, releases+"/download/"+release+"/"+name, nil)
	return data, err
}

// fetchLimit is how long one file may take, and fetchMost how large it may be.
const (
	fetchLimit = 10 * time.Minute
	fetchMost  = 200 << 20
)

// get asks for a URL, and returns the answer and what it holds. redirect is as in http.Client.
func get(ctx context.Context, from string, redirect func(*http.Request, []*http.Request) error) (*http.Response, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return nil, nil, err
	}
	answer, err := (&http.Client{Timeout: fetchLimit, CheckRedirect: redirect}).Do(request)
	if on, ok := errors.AsType[*url.Error](err); ok {
		return nil, nil, fmt.Errorf("cannot reach %s: %w; check your connection and run the command again", from, on.Err)
	}
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode >= http.StatusBadRequest {
		return nil, nil, fmt.Errorf("%s answers %s; try again later", from, answer.Status)
	}
	data, err := io.ReadAll(io.LimitReader(answer.Body, fetchMost+1))
	if err != nil {
		return nil, nil, fmt.Errorf("%s broke off: %w; check your connection and run the command again", from, err)
	}
	if len(data) > fetchMost {
		return nil, nil, fmt.Errorf("%s is larger than any rex-proj; try again later", from)
	}
	return answer, data, nil
}

// newName begins the name of the new program until it takes its place. A run that was killed
// can leave such a file beside the program.
const newName = ".proj-update-"

// replace puts the program of a release in the place of this one.
func (p program) replace(ctx context.Context, release string) error {
	// Where no lock can be had, the update goes on without one, and clears nothing away.
	if turn, err := lock.Try("update"); err == nil {
		if turn == nil {
			return errors.New("another proj update runs; wait for it to end")
		}
		defer turn.Close()
		for _, old := range p.leftovers() {
			os.Remove(old)
		}
	}
	was, err := os.Stat(p.file)
	if err != nil {
		return err
	}
	// The first step is the one that a folder can refuse, before anything is downloaded.
	tmp, err := os.CreateTemp(filepath.Dir(p.file), newName+"*")
	if err != nil {
		return fmt.Errorf("the folder of the program cannot be written to: %w; make it yours to write to, or install rex-proj in another one: %s", err, howToInstall)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	name := fmt.Sprintf("proj_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	sums, err := fetch(ctx, release, checksums)
	if err != nil {
		return err
	}
	archive, err := fetch(ctx, release, name)
	if err != nil {
		return err
	}
	if err := matches(sums, name, archive); err != nil {
		return err
	}
	if err := unpack(archive, tmp); err != nil {
		return fmt.Errorf("the new program cannot be written: %w", err)
	}
	if err := errors.Join(tmp.Chmod(was.Mode().Perm()), flush(tmp), tmp.Close()); err != nil {
		return fmt.Errorf("the new program cannot be written: %w", err)
	}
	if said, err := runProj(ctx, tmp.Name(), "--version"); err != nil {
		return fmt.Errorf("rex-proj %s does not start on this computer: %w", release, err)
	} else if !slices.Contains(strings.Fields(said), release) {
		return fmt.Errorf("the program of release %s says that it is %q; report it at https://github.com/carlisia/rex-proj/issues", release, strings.TrimSpace(said))
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return os.Rename(tmp.Name(), p.file)
}

// leftovers returns the files that an update that was killed left beside the program.
func (p program) leftovers() (all []string) {
	entries, _ := os.ReadDir(filepath.Dir(p.file))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), newName) && e.Type().IsRegular() {
			all = append(all, filepath.Join(filepath.Dir(p.file), e.Name()))
		}
	}
	return all
}

// matches checks a file against its line in the checksums of the release.
func matches(sums []byte, name string, data []byte) error {
	for line := range strings.Lines(string(sums)) {
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == name {
			if fields[0] == fmt.Sprintf("%x", sha256.Sum256(data)) {
				return nil
			}
			return fmt.Errorf("%s does not match its checksum; run the command again, and if it says so again, report it at https://github.com/carlisia/rex-proj/issues", name)
		}
	}
	return fmt.Errorf("the release has no checksum for %s, so there may be no rex-proj for this computer; see %s", name, releases)
}

// unpack writes the program in an archive of a release to a file.
func unpack(archive []byte, to io.Writer) error {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	files := tar.NewReader(unzipped)
	for {
		file, err := files.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("the archive has no proj")
		}
		if err != nil {
			return err
		}
		if file.Name == "proj" && file.Typeflag == tar.TypeReg {
			_, err := io.Copy(to, files)
			return err
		}
	}
}

// runLimit is how long a proj may take that another one runs.
const runLimit = time.Minute

// runProj runs a program that is a proj, and returns what it printed.
func runProj(ctx context.Context, file string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, runLimit)
	defer cancel()
	var out, errs strings.Builder
	cmd := exec.CommandContext(ctx, file, args...)
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		if said := strings.TrimSpace(strings.TrimPrefix(errs.String(), "Error: ")); said != "" {
			return "", errors.New(said)
		}
		return "", err
	}
	return out.String(), nil
}

// updateSkill has a program install the skill that is built into it, in the place of one that
// some rex-proj installed. What that one holds is kept in a file beside it unless it is the text
// that this rex-proj installs, since the user can have changed it. With no program, which a dry run
// has when it is still to come, it says what can be known.
func updateSkill(ctx context.Context, out io.Writer, file string, dryRun bool) error {
	s, err := findSkill()
	if err != nil {
		return err
	}
	switch s.state {
	case skillMissing:
		fmt.Fprintln(out, "the /proj skill is not installed; to install it: proj skill setup")
		return nil
	case skillForeign:
		fmt.Fprintln(out, "the /proj skill is left alone, since rex-proj did not install it:", s.what)
		return nil
	}
	failed := func(err error) error {
		return fmt.Errorf("the /proj skill was not updated: %w; to update it: proj skill setup", err)
	}
	if s.state == skillUnreadable {
		return failed(errors.New(s.what))
	}
	if file == "" {
		fmt.Fprintln(out, "would update the /proj skill if the new rex-proj has another:", s.dir)
		return nil
	}
	state, err := runProj(ctx, file, "skill", "status")
	if err != nil {
		return failed(err)
	}
	if strings.HasPrefix(state, skillCurrent) {
		fmt.Fprintln(out, "the /proj skill is up to date:", s.dir)
		return nil
	}
	if dryRun {
		fmt.Fprintln(out, "would update the /proj skill:", s.dir)
		return nil
	}
	if s.text != skillCopy() {
		kept, err := s.keep()
		if err != nil {
			return failed(err)
		}
		fmt.Fprintln(out, "the /proj skill may have changes of yours; as it was, it is kept in", kept)
	}
	if _, err := runProj(ctx, file, "skill", "setup"); err != nil {
		return failed(err)
	}
	fmt.Fprintln(out, "updated the /proj skill:", s.dir)
	return nil
}

// keep writes what the skill holds to a file of its own beside it, and returns that path.
func (s installedSkill) keep() (string, error) {
	kept := filepath.Join(s.dir, "SKILL.kept-"+time.Now().Format("20060102-150405.000")+".md")
	f, err := os.OpenFile(kept, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(s.text)
	if err := errors.Join(err, flush(f), f.Close()); err != nil {
		os.Remove(kept)
		return "", err
	}
	return kept, nil
}
