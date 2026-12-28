package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/skills"
)

func skillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Set up Claude Code to use the /proj skill",
		Long: "Set up Claude Code to use the /proj skill, which checkpoints a session into a\n" +
			"project.\n\n" +
			"The skill is built into proj, so the two always fit each other. Run\n" +
			"\"proj skill setup\" again whenever you upgrade proj.\n\n" +
			"All the subcommands are safe to run multiple times.",
	}
	cmd.AddCommand(skillStatusCmd(), skillSetupCmd(), skillRemoveCmd(), skillShowCmd())
	return cmd
}

func skillShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print the /proj skill",
		Long:  "Print the /proj skill that this proj has built in, without installing it.",
		Args:  cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprint(cmd.OutOrStdout(), skills.Proj)
			return err
		},
	}
}

func skillStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report whether the /proj skill is installed",
		Long: "Report whether the /proj skill is installed in Claude Code. Nothing is changed.\n\n" +
			"The skill is reported as one of:\n\n" +
			"  current      installed and up to date\n" +
			"  outdated     installed by another proj, or edited since\n" +
			"  missing      not installed\n" +
			"  foreign      a file or a link of the same name that proj did not install\n" +
			"  unreadable   the file could not be read\n\n" +
			"The word says it: the exit status is 0 for each of them.",
		Args: cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := findSkill()
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-11s  %s\n", s.state, s.what)
			return nil
		},
	}
}

func skillSetupCmd() *cobra.Command {
	var dryRun, force bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Install the /proj skill into Claude Code",
		Long: "Install the /proj skill into Claude Code, for all your sessions.\n\n" +
			"The skill goes into skills/proj in the directory that CLAUDE_CONFIG_DIR names, or\n" +
			"in ~/.claude when the variable is not set. If you use more than one config\n" +
			"directory, run setup once for each, with the variable set to that directory.\n" +
			"Running setup again is safe, and updates a skill that another proj installed.\n" +
			"What you changed in an installed skill is lost then.\n\n" +
			"If a skill named proj is already installed and proj did not install it, it is left\n" +
			"alone and reported as a conflict. Use --force to replace it. A link is never\n" +
			"replaced or written through: remove it by hand first.",
		Args: cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := findSkill()
			if err != nil {
				return err
			}
			did, would := "installed", "would install"
			switch s.state {
			case skillCurrent:
				fmt.Fprintln(cmd.OutOrStdout(), "already up to date:", s.dir)
				return nil
			case skillOutdated:
				did, would = "updated", "would update"
			case skillForeign:
				if s.fixed {
					return fmt.Errorf("conflict: %s; proj neither replaces it nor writes through it: remove it by hand first", s.what)
				}
				if !force {
					return fmt.Errorf("conflict: proj did not install the skill in %s; to replace it: proj skill setup --force", s.dir)
				}
				did, would = "replaced", "would replace"
			case skillUnreadable:
				return errors.New(s.what)
			}
			if dryRun {
				fmt.Fprintln(cmd.OutOrStdout(), would+":", s.dir)
				return nil
			}
			if err := s.write(); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), did+":", s.dir)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report what would change without changing anything")
	cmd.Flags().BoolVar(&force, "force", false, "replace a skill named proj that proj did not install")
	return cmd
}

func skillRemoveCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove the /proj skill from Claude Code",
		Long: "Remove the /proj skill from Claude Code.\n\n" +
			"Only a skill that proj installed is removed, and its folder when nothing else is\n" +
			"in it. A file or a link that proj did not install is left as it was.",
		Args: cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := findSkill()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch s.state {
			case skillMissing:
				fmt.Fprintln(out, "not installed:", s.dir)
				return nil
			case skillForeign:
				fmt.Fprintln(out, "left alone, since proj did not install it:", s.what)
				return nil
			case skillUnreadable:
				return errors.New(s.what)
			}
			if dryRun {
				fmt.Fprintln(out, "would remove:", s.dir)
				return nil
			}
			if err := os.Remove(s.file()); err != nil {
				return err
			}
			// A folder with other files in it says that it exists, and stays.
			if err := os.Remove(s.dir); errors.Is(err, fs.ErrExist) {
				fmt.Fprintln(out, "removed:", s.file(), "(its folder has other files, and stays)")
				return nil
			} else if err != nil {
				return err
			}
			fmt.Fprintln(out, "removed:", s.dir)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report what would change without changing anything")
	return cmd
}

// The states of an installed skill, in the words of "rex skill status".
const (
	skillCurrent    = "current"
	skillOutdated   = "outdated"
	skillMissing    = "missing"
	skillForeign    = "foreign"
	skillUnreadable = "unreadable"
)

// skillMark begins the line that an installed copy has under its frontmatter. By this line, in
// any version of the skill, proj knows a copy as one that it installed.
const skillMark = `<!-- Installed by "proj skill setup"`

// skillCopy returns the text that setup installs: the skill with the line of skillMark.
func skillCopy() string {
	front, guide, _ := strings.Cut(skills.Proj, "\n---\n")
	return front + "\n---\n" + skillMark + `, which overwrites changes. Remove it with "proj skill remove". -->` + "\n" + guide
}

// installedSkill is what Claude Code has in the place of the /proj skill.
type installedSkill struct {
	dir   string // the folder of the skill, there or not
	state string
	what  string // the folder, or what is wrong with it
	fixed bool   // foreign, and not a plain file that --force may replace
}

func (s installedSkill) file() string { return filepath.Join(s.dir, "SKILL.md") }

// findSkill looks at the place of the skill. It follows no link at the folder or at the file.
func findSkill() (installedSkill, error) {
	config, err := claude.ConfigDir()
	if err != nil {
		return installedSkill{}, err
	}
	s := installedSkill{dir: filepath.Join(config, "skills", "proj")}
	s.what = s.dir
	for _, path := range []string{s.dir, s.file()} {
		info, err := os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			s.state = skillMissing
			return s, nil
		case err != nil:
			s.state, s.what = skillUnreadable, err.Error()
			return s, nil
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				target = err.Error()
			}
			s.state, s.what, s.fixed = skillForeign, path+" is a link to "+target, true
			return s, nil
		case path == s.dir && !info.IsDir():
			s.state, s.what, s.fixed = skillForeign, path+" is not a folder", true
			return s, nil
		case path != s.dir && !info.Mode().IsRegular():
			s.state, s.what, s.fixed = skillForeign, path+" is not a file", true
			return s, nil
		}
	}
	text, err := os.ReadFile(s.file())
	switch {
	case err != nil:
		s.state, s.what = skillUnreadable, err.Error()
	case string(text) == skillCopy():
		s.state = skillCurrent
	case strings.Contains(string(text), "\n"+skillMark):
		s.state = skillOutdated
	default:
		s.state = skillForeign
	}
	return s, nil
}

// write puts the skill in its place, whole or not at all. A link that takes the place of the
// file in the meantime is replaced, and what it leads to is not touched.
func (s installedSkill) write() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(skillCopy())
	if err := errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.file())
}
