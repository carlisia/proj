package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

func recordCmd() *cobra.Command {
	var session string
	cmd := &cobra.Command{
		Use:   "record [NUMBER|WORDS|PATH]",
		Short: "Make this Claude Code session the one that \"proj open\" resumes",
		Long: "Make this Claude Code session the one that \"proj open\" resumes.\n\n" +
			"The session goes into the frontmatter of the project's README.md. A project\n" +
			"without a status becomes active. A path also makes the README.md in that\n" +
			"folder the checkpoint that a fresh session (\"proj open --fresh\") reads first.\n" +
			"Outside Claude Code a path sets only that.\n\n" +
			"With a path it also names each entry that the checkpoint had at \"proj\n" +
			"checkpoint begin\" and that no file of the folder has any more.",
		ValidArgsFunction: completeProject,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := project.Root()
			if err != nil {
				return err
			}
			if len(args) == 1 && isPath(args[0]) {
				if err := there(args[0]); err != nil {
					return err
				}
			}
			if session == "" {
				// A checkpoint needs no session, so a plain terminal can set one.
				if len(args) == 1 && isPath(args[0]) {
					p, err := project.SetCheckpoint(root, folder(args[0]))
					if err == nil {
						fmt.Fprintf(cmd.OutOrStdout(), "%s starts fresh from the checkpoint %s; its session is as it was\n", p.FullName(), p.Checkpoint)
						compared(cmd.OutOrStdout(), folder(args[0]), "")
					}
					return err
				}
				return fmt.Errorf("no session here: in the Claude Code session to record, type \"! proj %s\" or have Claude run it; or pass --session",
					strings.Join(append([]string{"record"}, args...), " "))
			}
			if session == "none" {
				return unlink(cmd, args)
			}
			if strings.ContainsAny(session, `/\`) {
				return fmt.Errorf("%q is a path, and a session ID has none; give the ID alone", session)
			}
			cwd, err := claude.SessionDir(session)
			if errors.Is(err, claude.ErrNoTranscript) {
				// Claude Code saves a session at its first message, and names it before.
				return fmt.Errorf("session %s: %w; Claude Code saves a session at its first message, so send it one and record again", session, err)
			}
			if err != nil {
				return fmt.Errorf("session %s: %w", session, err)
			}
			if cwd == "" {
				if cwd, err = os.Getwd(); err != nil {
					return err
				}
			}
			var readme string
			var p project.Project // as it was before
			if len(args) != 1 || !isPath(args[0]) {
				if p, err = choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args); err != nil {
					return err
				}
				if readme, err = p.SetSession(session, cwd, resumable); err != nil {
					return err
				}
			} else {
				if p, err = project.Load(folder(args[0])); err != nil {
					return err
				}
				if p, err = project.Containing(p); err != nil {
					return err
				}
				if readme, err = project.Record(root, folder(args[0]), session, cwd, resumable); err != nil {
					return err
				}
			}
			// The tab of the session that this one replaces can still be starting, and opening
			// the project would go there.
			if p.Session != session {
				for _, name := range claimNames(p, "") {
					if note, err := lock.Claimed(name, startup); err == nil && note != "" {
						_ = lock.Release(name, note)
					}
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "recorded session %s (%s) in %s\n", session, text.Shown(cwd), readme)
			describe(cmd.OutOrStdout(), root, filepath.Dir(readme))
			if len(args) == 1 && isPath(args[0]) {
				compared(cmd.OutOrStdout(), folder(args[0]), session)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&session, "session", os.Getenv("CLAUDE_CODE_SESSION_ID"),
		"Claude Code session ID, or \"none\" to unlink the project (default $CLAUDE_CODE_SESSION_ID)")
	cmd.Flags().Lookup("session").DefValue = "" // the help shows no value of the environment
	// Without this the shell would offer file names.
	_ = cmd.RegisterFlagCompletionFunc("session", cobra.FixedCompletions(
		[]string{"none\tunlink the project from its session"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

// unlink leaves the project that the arguments name without a session.
func unlink(cmd *cobra.Command, args []string) error {
	if len(args) == 1 {
		args = []string{folder(args[0])}
	}
	p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
	if err != nil {
		return err
	}
	// choose returns a project whose README.md cannot be read too, with nothing of it known.
	if p, err = project.Load(p.Dir); err != nil {
		return err
	}
	if p, err = project.Containing(p); err != nil {
		return err
	}
	if p.Session != "" {
		if err := p.ClearSession(); err != nil {
			return err
		}
		if p, err = project.Load(p.Dir); err != nil {
			return err
		}
	}
	if p.Session != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "%s now resumes session %s, the last one under Sessions in its README.md\n", p.FullName(), p.Session)
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s has no session now\n", p.FullName())
	return nil
}

// describe says what a project's README.md holds after a record, so that nobody has to read it
// to find out. What it cannot tell it leaves out, because the record itself is done.
func describe(out io.Writer, root, dir string) {
	p, err := project.Load(dir)
	if err != nil {
		return
	}
	checkpoint := "none"
	if rel, err := filepath.Rel(p.Dir, p.Checkpoint); err == nil {
		checkpoint = rel
	}
	fmt.Fprintf(out, "%s: status %s, checkpoint %s\n", p.FullName(), p.Status, checkpoint)
	project.WaitForCloud(false)
	defer project.WaitForCloud(true)
	all, err := project.Find(root, nil)
	if err != nil {
		return
	}
	name := p.FullName()
	if !slices.ContainsFunc(all, func(o project.Project) bool { return project.Same(o.Dir, p.Dir) }) {
		name = p.Dir
		fmt.Fprintf(out, "this is not a project in %s: only \"proj open PATH\" finds it\n", root)
	}
	for _, o := range all {
		if o.Session == p.Session && !project.Same(o.Dir, p.Dir) {
			fmt.Fprintf(out, "%s resumes this session too\n", o.FullName())
		}
	}
	if p.Previous != "" && p.Previous != p.Session && resumable(p.Previous) {
		// The command is on a line of its own, as after "proj open --fresh", to copy it whole.
		fmt.Fprintf(out, "to go back to the session before it:\nproj record %s --session %s\n", quoted(name), p.Previous)
	} else if p.Previous == "" {
		fmt.Fprintf(out, "to unlink it:\nproj record %s --session none\n", quoted(name))
	}
}

// resumable reports whether Claude Code may still hold a session's transcript.
func resumable(session string) bool {
	_, err := claude.SessionDir(session)
	return !errors.Is(err, claude.ErrNoTranscript)
}

// folder returns the folder that a path names, also through the README.md in it.
func folder(path string) string {
	if info, err := os.Stat(path); err == nil && !info.IsDir() && filepath.Base(path) == "README.md" {
		return filepath.Dir(path)
	}
	return path
}
