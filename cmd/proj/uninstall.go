package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/worker"
)

func uninstallCmd() *cobra.Command {
	var dryRun, yes bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall rex-proj, its checkpoint skill and the files it keeps",
		Long: "Uninstall rex-proj, its checkpoint skill and the files it keeps.\n\n" +
			"It lists what goes and what stays, and asks before it starts. What goes is the\n" +
			"checkpoint skill if rex-proj installed it, what rex-proj keeps in your cache\n" +
			"folder, and last the program itself. Your projects, their notes and your\n" +
			"Claude Code sessions stay as they are.\n\n" +
			"Close every board first, a hidden one too: an open board writes its files again.\n" +
			"A worker that runs goes on, and is no longer on record.\n\n" +
			"A run that was stopped is finished by running the command again.",
		Args: takes(cobra.NoArgs),

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return uninstall(cmd.InOrStdin(), cmd.OutOrStdout(), dryRun, yes)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list what goes and what stays without uninstalling anything")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "uninstall without asking")
	return cmd
}

// boards is openBoards, and onTerminal reports whether there is someone to ask. A test puts
// others there.
var (
	boards     = openBoards
	onTerminal = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
)

func uninstall(in io.Reader, out io.Writer, dryRun, yes bool) error {
	program, err := findProgram()
	if err != nil {
		return err
	}
	skill, err := findSkill()
	if err != nil {
		return err
	}
	kept, err := findKept()
	if err != nil {
		return fmt.Errorf("nothing was uninstalled: %w", err)
	}
	anything := listParts(out, program, skill, kept)

	if !anything {
		fmt.Fprintln(out, "\nthere is nothing to uninstall")
		return nil
	}
	open := noBoards()
	if dryRun {
		if open != nil {
			fmt.Fprintf(out, "\nit would not start yet: %v\n", open)
		}
		fmt.Fprintln(out, "\nnothing was uninstalled")
		return nil
	}
	if open != nil {
		return fmt.Errorf("nothing was uninstalled: %w", open)
	}
	if !yes {
		if !onTerminal() {
			return errors.New("nothing was uninstalled: there is no terminal to ask on; to uninstall without being asked: proj uninstall --yes")
		}
		fmt.Fprint(out, "\nUninstall rex-proj? [y/N] ")
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if answer = strings.ToLower(strings.TrimSpace(answer)); answer != "y" && answer != "yes" {
			fmt.Fprintln(out, "nothing was uninstalled")
			return nil
		}
		// The answer can take a while.
		if open := noBoards(); open != nil {
			return fmt.Errorf("nothing was uninstalled: %w", open)
		}
		if now, err := findSkill(); err != nil || now != skill {
			return fmt.Errorf("nothing was uninstalled: %s changed while this asked; look at it, and run proj uninstall again", skill.dir)
		}
	}
	// Where no lock can be had, it goes on without one, as an update does.
	if turn, err := lock.Try("update"); err == nil {
		if turn == nil {
			return errors.New("nothing was uninstalled: a proj update or another proj uninstall runs; wait for it to end")
		}
		defer turn.Close()
	}
	// Another proj command can have kept something since, and the lock is a file there too.
	if kept, err = findKept(); err != nil {
		return fmt.Errorf("nothing was uninstalled: %w", err)
	}
	fmt.Fprintln(out)

	// The program goes last: it is what finishes the job when any of this fails.
	var failed error
	switch {
	case inProjects(skill.dir):
	case skill.state == skillUnreadable:
		fmt.Fprintln(out, "left alone, since it cannot be read:", skill.what)
	default:
		failed = uninstallSkill(out, false)
	}
	if !inProjects(kept.dir) {
		failed = errors.Join(failed, kept.remove(out))
	}
	if failed = errors.Join(failed, noBoards()); failed != nil {
		return fmt.Errorf("%w\nnot finished, and %s is still there: once that is put right, run proj uninstall again", failed, program.file)
	}
	if why := program.stays(); why == "" {
		for _, file := range append(program.leftovers(), program.file) {
			if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("the program is all that is left, and it cannot be removed: %w; remove it by hand", err)
			}
			fmt.Fprintln(out, "removed:", file)
		}
	}
	fmt.Fprintf(out, "\nOnly you can take away the rest, where you have it:\n"+
		"  REXPROJ and PROJ_NOTIFY: their lines in your shell's startup file, or in fish:\n"+
		"    set -eU REXPROJ PROJ_NOTIFY\n"+
		"  %s in PATH, if nothing else of yours is there: in that file, or in\n"+
		"    fish_user_paths\n"+
		"  the completion of proj: a line in that file, or a file of its own, which is one of\n"+
		"    ~/.config/fish/completions/proj.fish\n"+
		"    $(brew --prefix)/share/zsh/site-functions/_proj\n"+
		"    $(brew --prefix)/etc/bash_completion.d/proj\n"+
		"  in Rex's init.lua: what starts the board\n"+
		"  the /rex-proj-checkpoint skill in another config directory of Claude Code: its folder skills/rex-proj-checkpoint\n", filepath.Dir(program.file))
	return nil
}

// listParts says what goes and what stays, and reports whether anything goes.
func listParts(out io.Writer, program program, skill installedSkill, kept keptFiles) bool {
	var goes, stays []string
	switch {
	case inProjects(skill.dir):
		stays = append(stays, skill.dir+", since it is among your projects")
	case skill.state == skillCurrent:
		goes = append(goes, skill.dir+", the /rex-proj-checkpoint skill")
	case skill.state == skillOutdated:
		goes = append(goes, skill.dir+", the /rex-proj-checkpoint skill, with any changes that you made to it")
	case skill.state == skillForeign:
		stays = append(stays, "a skill that rex-proj did not install: "+skill.what)
	case skill.state == skillUnreadable:
		stays = append(stays, "a skill that cannot be read: "+skill.what)
	}
	// Without its SKILL.md too, since a text that a setup kept stays when the skill goes.
	if skill.state == skillCurrent || skill.state == skillOutdated || skill.state == skillMissing {
		entries, _ := os.ReadDir(skill.dir)
		for _, e := range entries {
			if e.Name() != "SKILL.md" && !strings.HasPrefix(e.Name(), asideName) {
				stays = append(stays, filepath.Join(skill.dir, e.Name())+", in the folder of the skill")
			}
		}
	}
	if inProjects(kept.dir) {
		stays = append(stays, kept.dir+", since it is among your projects")
	} else {
		if len(kept.files) > 0 {
			goes = append(goes, fmt.Sprintf("%s, where rex-proj keeps what its board has to remember and a copy of each checkpoint: %s", kept.dir, kept.count()))
		}
		for _, other := range kept.others {
			stays = append(stays, other+", which rex-proj did not make")
		}
	}
	if why := program.stays(); why != "" {
		stays = append(stays, program.file+", the program, since "+why)
	} else {
		goes = append(goes, program.leftovers()...)
		goes = append(goes, strings.TrimSuffix(program.file+", the program, "+version(), ", "))
	}
	if program.link != "" {
		stays = append(stays, program.link+", a link to the program")
	}
	for _, other := range program.others() {
		stays = append(stays, other+", another command of that name")
	}
	stays = append(stays, "your projects and their notes, and your Claude Code sessions",
		"the /rex-proj-checkpoint skill in any other config directory of Claude Code; to uninstall one now:\n    CLAUDE_CONFIG_DIR=DIRECTORY proj skill uninstall")
	if len(goes) > 0 {
		fmt.Fprintf(out, "This goes:\n  %s\n\n", strings.Join(goes, "\n  "))
	}
	fmt.Fprintf(out, "This stays:\n  %s\n", strings.Join(stays, "\n  "))
	if len(kept.workers) > 0 {
		fmt.Fprintf(out, "\nThese workers still run. They go on without a record, and a proj command in one fails\nonce the program is gone:\n  %s\n", strings.Join(kept.workers, "\n  "))
	}
	if kept.unread != nil {
		fmt.Fprintf(out, "\nnote: more workers can still run: %v\n", kept.unread)
	}
	return len(goes) > 0
}

// noBoards returns an error that names the boards that are open. One of them would write its
// files again after they are removed.
func noBoards() error {
	open, err := boards()
	if err != nil {
		return fmt.Errorf("cannot tell whether a board is open: %w", err)
	}
	if len(open) == 0 {
		return nil
	}
	ids := strings.Trim(fmt.Sprint(open), "[]")
	return fmt.Errorf("a board is open, or hidden in Rex, and would write its files again; quit it with q, or with: kill %s", ids)
}

// inProjects reports whether a path is among the projects, where uninstall removes nothing.
func inProjects(path string) bool {
	root, err := project.Root()
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	// The disk decides whether two spellings name one folder.
	for !project.Same(root, path) {
		over := filepath.Dir(path)
		if over == path {
			return false
		}
		path = over
	}
	return true
}

// stays returns why uninstall leaves the program, or "" when it goes.
func (p program) stays() string {
	switch {
	case p.manager != "":
		return "it belongs to " + p.manager + ": uninstall it there"
	case inProjects(p.file):
		return "it is among your projects"
	}
	return ""
}

// others returns the other commands named proj that the shell can find.
func (p program) others() (all []string) {
	own, _ := os.Stat(p.file)
	for _, folder := range filepath.SplitList(os.Getenv("PATH")) {
		file := filepath.Join(folder, "proj")
		if info, err := os.Stat(file); err == nil && !info.IsDir() && !os.SameFile(info, own) && !slices.Contains(all, file) {
			all = append(all, file)
		}
	}
	return all
}

// keptFiles are the files that rex-proj keeps in the cache folder of the user.
type keptFiles struct {
	dir     string
	files   []string // the ones that some rex-proj made
	others  []string // whatever else is there
	workers []string // that still run, by ID and title
	unread  error    // why workers can be missing there
}

// ownNames has the names of the files that rex-proj makes in its folder and in the ones inside it,
// also those that a write that was stopped leaves. The names of 64 digits are the locks, and
// tasks is a folder of workers too.
var ownNames = map[string]*regexp.Regexp{
	".":       regexp.MustCompile(`^([0-9a-f]{64}|(seen|notices|claude|codex|amp|copilot|grok)\.json(\.tmp)?|provider|category|view|from|\.(provider|category|view)-\d+)$`),
	"workers": regexp.MustCompile(`^([0-9a-f]{32}\.json|\.put-\d+)$`),
	"tasks":   regexp.MustCompile(`^([0-9a-f]{32}\.json|\.put-\d+)$`),

	// The copies of checkpoints, each named for its folder.
	"checkpoints": regexp.MustCompile(`^([0-9a-f]{64}\.json|\.put-\d+)$`),
}

func findKept() (keptFiles, error) {
	dir, err := cacheFile("")
	if err != nil {
		return keptFiles{}, err
	}
	k := keptFiles{dir: dir}
	// Opening the store can move the records of workers, so it comes before the files are read.
	if store, err := worker.Open(); err == nil {
		running, err := store.List()
		k.unread = err
		for _, w := range running {
			k.workers = append(k.workers, strings.TrimSpace(w.ID+"  "+w.Title))
		}
	}
	for folder, own := range ownNames {
		in := filepath.Join(k.dir, folder)
		entries, err := os.ReadDir(in)
		// A file in the place of a folder is among the others.
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return keptFiles{}, fmt.Errorf("cannot tell what rex-proj keeps in its cache folder: %w; make that folder readable, and run proj uninstall again", err)
		}
		for _, e := range entries {
			path := filepath.Join(in, e.Name())
			switch {
			case own.MatchString(e.Name()) && e.Type().IsRegular():
				k.files = append(k.files, path)
			case folder != "." || ownNames[e.Name()] == nil || !e.IsDir():
				k.others = append(k.others, path)
			}
		}
	}
	slices.Sort(k.others)
	return k, nil
}

func (k keptFiles) count() string {
	if len(k.files) == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", len(k.files))
}

// remove removes the files of rex-proj, and each folder that has nothing else in it.
func (k keptFiles) remove(out io.Writer) error {
	var failed error
	for _, file := range k.files {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = errors.Join(failed, err)
		}
	}
	if failed != nil {
		return failed
	}
	for _, folder := range []string{"workers", "tasks", "checkpoints", "."} {
		path := filepath.Join(k.dir, folder)
		// A link is of the user's own making.
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrExist) {
			failed = errors.Join(failed, err)
		}
	}
	if now, err := findKept(); failed == nil && err == nil && len(now.files) > 0 {
		failed = fmt.Errorf("another proj command wrote %s to %s meanwhile", now.count(), k.dir)
	}
	if failed == nil && len(k.files) > 0 {
		fmt.Fprintf(out, "removed: %s in %s\n", k.count(), k.dir)
	}
	return failed
}
