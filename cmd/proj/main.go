// Command proj manages numbered project folders and the Claude Code sessions behind them.
package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:          "proj",
		Short:        "Manage project folders and the Claude Code sessions behind them",
		Long:         about,
		SilenceUsage: true,
	}
	// Go stamps the version: the tag of a release, or one made from the commit of any other build.
	if info, ok := debug.ReadBuildInfo(); ok {
		root.Version = info.Main.Version
	}
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return fmt.Errorf("%w\n\n%s takes:\n%s", err, cmd.CommandPath(), strings.TrimRight(cmd.Flags().FlagUsages(), "\n"))
	})
	root.AddCommand(newCmd(), recordCmd(), openCmd(), moveCmd(), categoriesCmd(), boardCmd(), workerCmd())
	if root.Execute() != nil {
		os.Exit(1)
	}
}

// about opens the help of proj, above the commands, which cobra lists by itself.
const about = `proj - project folders and Claude Code sessions on a kanban board

Manages numbered project folders and the Claude Code sessions that work on them.
A project is a plain folder for any type of file. Built for the Rex terminal.

Requirements:
  - macOS or Linux
  - Claude Code, to open projects; other coding agents are not supported

Optional:
  - Rex, for open sessions, alerts and plan usage
  - Git, to clear "commit ready" on the board once you commit

Environment:
  VAULT_MAIN   Directory that holds "01 Projects" (required)
  PROJ_NOTIFY  Command the board runs when a session needs you

Files:
  $VAULT_MAIN/01 Projects/             Folders named "P-<number> <title>"
  $VAULT_MAIN/01 Projects/x_inActive/  Inactive ones: not on the board, but
                                       "proj open" finds them
  $VAULT_MAIN/01 Projects/<category>/  A folder that you name, for projects of
                                       one kind: with numbers and an x_inActive
                                       of its own
  <project>/README.md                  The only project file proj writes:
                                       status, rank, session and checkpoint`
