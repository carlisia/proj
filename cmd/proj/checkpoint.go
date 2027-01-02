package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

func checkpointCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "checkpoint",
		Short: "Keep what a checkpoint has before a session rewrites it",
		Long: "Keep what a checkpoint has before a session rewrites it.\n\n" +
			"A checkpoint is the notes that a session leaves in a project for the next\n" +
			"one, as the checkpoint skill writes them. A session that rewrites them can\n" +
			"take out a decision that they had. \"proj checkpoint begin\" keeps the entries\n" +
			"as they are before the rewrite, and \"proj record\" names those that are gone\n" +
			"after it.",
	}
	cmd.AddCommand(checkpointBeginCmd())
	return cmd
}

func checkpointBeginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "begin PATH",
		Short: "Keep a checkpoint's entries, for \"proj record\" to compare with",
		Long: "Keep a checkpoint's entries, for \"proj record\" to compare with.\n\n" +
			"PATH is the folder that holds the checkpoint, or will. Its entries are the\n" +
			"list items of 01-decisions-and-dead-ends.md and those under Standing\n" +
			"Instructions in README.md. Run it before the files are rewritten: after the\n" +
			"rewrite, \"proj record PATH\" names each entry that no file of the folder has\n" +
			"any more, in the same words or in others. One that is still not back when the\n" +
			"next checkpoint begins is named once more, here.\n\n" +
			"The copy is a file in ~/Library/Caches/proj, and nothing is written in the\n" +
			"folder. A checkpoint that began and was not recorded keeps its copy, and the\n" +
			"next one to begin hears which session began it and when.",
		Args: takes(cobra.ExactArgs(1)),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := inside(args[0]); err != nil {
				return err
			}
			session := os.Getenv("CLAUDE_CODE_SESSION_ID")
			brief, err := project.Begin(folder(args[0]), session)
			if err != nil {
				return err
			}
			out, dir := cmd.OutOrStdout(), text.Shown(brief.Dir)
			switch {
			case brief.Held && brief.By == session && session != "":
				fmt.Fprintf(out, "this session began a checkpoint in %s %s; the copy from then stays, with %s\n", dir, ago(time.Since(brief.Since)), counted(brief.Entries))
			case brief.Held:
				by := "a session without an ID"
				if brief.By != "" {
					by = "session " + brief.By
				}
				fmt.Fprintf(out, "%s began a checkpoint in %s %s and has not recorded it\n", by, dir, ago(time.Since(brief.Since)))
				fmt.Fprintf(out, "the copy from then stays, with %s; if that session is still writing, wait for it\n", counted(brief.Entries))
			case brief.Entries == 0:
				fmt.Fprintf(out, "the checkpoint in %s has no entries yet, so \"proj record\" will find none gone\n", dir)
			default:
				fmt.Fprintf(out, "kept a copy of the checkpoint in %s for \"proj record\" to compare with: %s\n", dir, counted(brief.Entries))
			}
			if brief.Unwatched {
				fmt.Fprintln(out, `README.md gave no entry: "proj record" watches a standing instruction only as a list item under "## Standing Instructions"`)
			}
			if len(brief.Holds) == 0 {
				fmt.Fprintln(out, "the folder is empty")
			} else {
				fmt.Fprintf(out, "the folder holds: %s\n", strings.Join(brief.Holds, ", "))
			}
			if len(brief.Lost) > 0 {
				was, it, last := `that the last "proj record" here named are still not back`, "each one", "They are"
				if len(brief.Lost) == 1 {
					was, it, last = `that the last "proj record" here named is still not back`, "it", "It is"
				}
				fmt.Fprintf(out, "\n%s %s:\n\n", counted(len(brief.Lost)), was)
				listEntries(out, brief.Lost)
				fmt.Fprintf(out, "\nPut %s back, in its own words. One that no longer holds goes under Dead Ends, with\n"+
					"what replaced it. %s named here for the last time.\n", it, last)
			}
			return nil
		},
	}
}

// compared says which entries the checkpoint in dir had when it began and has no more, to the
// session that rewrote it. It has no error to give: what it is part of, the record, is done.
func compared(out io.Writer, dir, session string) {
	found, err := project.Finish(dir, session)
	switch {
	case !found.Kept && err != nil:
		fmt.Fprintf(out, "nothing was compared: %v\n", err)
		return
	case !found.Kept:
		fmt.Fprintln(out, `nothing was compared: "proj checkpoint begin" was not run here for this checkpoint`)
		return
	case found.Entries == 0:
		fmt.Fprintln(out, "the checkpoint had no entries before, so none is gone")
	case len(found.Gone) == 0:
		fmt.Fprintf(out, "all %s from before this checkpoint are still there\n", counted(found.Entries))
	default:
		was, it := "were there before this checkpoint and are not now", "each one"
		if len(found.Gone) == 1 {
			was, it = "was there before this checkpoint and is not now", "it"
		}
		fmt.Fprintf(out, "%s %s:\n\n", counted(len(found.Gone)), was)
		listEntries(out, found.Gone)
		fmt.Fprintf(out, "\nPut %s back, in its own words. One that no longer holds goes under Dead Ends, with\n"+
			"what replaced it. Then run: proj record %s\n", it, quoted(dir))
	}
	if err != nil {
		fmt.Fprintln(out, err)
	}
}

// listEntries prints entries with a number each, and where each one stood.
func listEntries(out io.Writer, entries []project.Entry) {
	for i, e := range entries {
		fmt.Fprintf(out, "  %d. %s, %s\n     %s\n", i+1, e.File, e.Section, strings.ReplaceAll(e.Text, "\n", "\n     "))
	}
}

// counted returns a number of entries in words.
func counted(entries int) string {
	if entries == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", entries)
}

// ago says how long ago something was, as roughly as a person would.
func ago(d time.Duration) string {
	for _, unit := range []struct {
		name string
		is   time.Duration
		from time.Duration
	}{{"day", 24 * time.Hour, 48 * time.Hour}, {"hour", time.Hour, time.Hour}, {"minute", time.Minute, time.Minute}} {
		if d >= unit.from {
			if n := int(d / unit.is); n > 1 {
				return fmt.Sprintf("%d %ss ago", n, unit.name)
			}
			return "1 " + unit.name + " ago"
		}
	}
	return "a moment ago"
}
