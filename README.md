# proj

A kanban board for the Rex terminal that puts two things side by side: your **projects**, and every open **Claude Code session**, linked to a project or not. One look shows which session needs an answer, and an `enter` on any card takes you directly to its session tab on the terminal, or opens one when the project has none open.

![The board: three sessions without a project in the Sessions column on the left, and two projects with an open session in the Active column](assets/board.png)

## Two things on one board

|                 | Projects                                                              | Sessions                                                                                                                |
| --------------- | --------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| What it is      | A numbered folder for any kind of file: code, documents, images, data | A Claude Code session that is open in a tab of the Rex terminal                                                         |
| On the board    | A card in Unsorted, Backlog, Active, Waiting or Done                  | Linked to a project: on that project's card. Not linked: on a card of its own in the Sessions column                    |
| The board shows | Its status, and its order within that status                          | What it is doing now: working, needs you, commit ready, finished, failed or idle                                        |
| You can         | Create, find, move and reorder them                                   | Jump to its tab, filter the board by what sessions do, link one to a project, and have a command run when one needs you |
| Works in        | Any terminal                                                          | Rex                                                                                                                     |

### Card colors

A card with a bar of color across its top is an open session, and the color says what that session is doing:

| Card     | Badge            | What it means                                                                                                                                  | In the screenshot                 |
| -------- | ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------- |
| No color |                  | No session is open. A project's card then says `no session`, `session saved` when it has one to resume, or `checkpoint only`                   | `P-019 Book`, `P-003 Algo basics` |
| Yellow   | `! needs you`    | The session asks for something, such as a command to approve, or its last message ends with a question                                         |                                   |
| Purple   | `$ commit ready` | Its last message has a `git commit` command in a code block, and no closing question                                                           | `L2`                              |
| Red      | `x failed`       | Claude Code reported an error to Rex. It counts as one that needs you                                                                          |                                   |
| Blue     | `* working`      | The session is at work                                                                                                                         | `L4`                              |
| Green    | `+ finished`     | Claude Code ended a turn, and you have not been to its tab since                                                                               | `A1`                              |
| Gray     | `o idle`         | Nothing new: you have seen its last answer, or it has had no prompt yet                                                                        | `J1`, `K1`                        |
| No color | `? no report`    | Claude Code has sent Rex no state, so the session can be at work or need you. A state the board does not know has its name here, as `? paused` |                                   |

A finished session turns idle once the board sees its tab up in Rex after a look where it was not, or once you open it from the board, or make the commit it offered. One that finishes in the tab you have up stays finished until you leave and come back, since you may have been away from the screen. Every board on the computer shares what was seen.

Where such a card is says whether its session has a project. In a project column it is a project whose session is open, as `K1 P-030` and `A1 P-028` in Active. In the Sessions column, at the far left, it is a session without a project, as `J1`, `L2` and `L4`.

A project remembers one session: `proj open` resumes it, or starts the first one. A session needs no project: the board shows every Claude Code session that is open in Rex, and `proj record` links one to a project later. In Rex, the board also shows how much of your Claude plan is used, and whether that lasts until the reset.

The only file that `proj` writes in a project is its `README.md`, which holds the status and the linked session. An Obsidian vault works as the place for the projects, though nothing here needs Obsidian.

Outside Rex there are no sessions to track: the projects half works in any terminal, and `proj open` runs Claude Code in the current one.

## Requirements

- macOS or Linux. `proj` does not build for Windows.
- [Go](https://go.dev/dl/) 1.27.5 or later, to build it.
- [Claude Code](https://code.claude.com/docs/en/setup), to open a project. Other coding agents are not supported.

Optional:

- [Rex](https://www.superlogical.com/rex), a terminal, for everything in the Sessions column of the table above, and for plan usage.
- Git. With it, the board clears `commit ready` once you make the commit. Projects do not need to be Git repositories.

## Install

In a clone of this repository:

```sh
go install .
```

That puts `proj` in `~/go/bin`, or in the folder that `go env GOBIN` prints. Make sure that folder is in your `PATH`, and set `VAULT_MAIN` to your Obsidian vault, or to any other folder that exists. Both last in fish; in zsh, put `export PATH="$HOME/go/bin:$PATH"` and `export VAULT_MAIN="$HOME/path/to/vault"` in `~/.zshrc`:

```fish
fish_add_path ~/go/bin
set -Ux VAULT_MAIN ~/path/to/vault
```

Projects live in the `01 Projects/` subfolder of `VAULT_MAIN`, which the first `proj new` makes, one folder each, named `P-<number> <title>`. Folders in `01 Projects/x_inActive/` stay off the board, but `proj open` finds them.

Then make the first project and start a session in it:

```sh
proj new Website newsletter --open
```

To complete commands, flags and projects with Tab in fish (`proj completion --help` covers other shells):

```fish
proj completion fish \
  > ~/.config/fish/completions/proj.fish
```

## Commands

| Command                    | What it does                                                                                                                                                                                                                                              |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `proj new TITLE`           | Creates the next numbered folder and prints its path. The title needs quotes only for characters that the shell would read, such as `&`. `--open` then starts its first session. Concurrent calls get different numbers.                                  |
| `proj record 26`           | Makes the current Claude Code session the one that `proj open` resumes. A path instead of a number also sets the checkpoint, which must have a `README.md`; outside Claude Code it sets only that. `--session none` unlinks the project from its session. |
| `proj open 26`             | Resumes the recorded session in a new Rex tab, or switches to its tab when it is already open. A project without a session gets one, which reads the checkpoint if there is one.                                                                          |
| `proj open 26 --fresh`     | Starts a new session that reads the checkpoint, if there is one, and records it as the one to resume.                                                                                                                                                     |
| `proj board`               | Shows the projects as a kanban board.                                                                                                                                                                                                                     |
| `proj board --once`        | The same, but the board closes after it opens a card.                                                                                                                                                                                                     |
| `proj board --float`, `-f` | Shows the board over the current Rex tab, or hides it when it is there. Opening a card closes it.                                                                                                                                                         |

In Rex, opening a project again while its tab still starts switches to that tab, so that no session runs twice. When Rex does not say which tab that is, opening it again is refused for 15 seconds.

`proj open` and `proj record` also take words from the title (`proj open 21 nvim`) or a path, also one inside a project. When several projects match, it asks which one, and either command alone asks among all but the inactive ones. Its tab closes when Claude Code ends, unless that failed: then a shell stays, with the error above it. Outside Rex it runs Claude Code in the current terminal.

## Board

The titles Sessions and Projects, each with its count, stand on one line above the columns of each. When not all columns fit, `<` or `>` next to a heading marks that there are cards beyond that edge; a click on it goes there. Empty columns fold to their name, and columns with an open session are wider. A line closes the columns off at the bottom; under it are the selected card, its number on a tag, both in orange, and the keys. The board rereads the vault, Rex and the sessions' transcripts every few seconds.

### Projects

The project columns are Unsorted, Backlog, Active, Waiting and Done. Unsorted holds every project whose `status` is missing or is something else. Folders in `x_inActive` are left out. The bar above the columns shows the share of each, from Done on the left to Unsorted on the right, and leaves Sessions out.

### Sessions

Sessions show only in Rex. One that belongs to a project is on that project's card. A Sessions column at the far left holds the open Claude Code sessions that belong to no project, and a line from the bar down sets it apart from the project columns. Those open like a project, but cannot be moved or started fresh; `proj record NUMBER`, run by Claude in such a session, links it to a project.

A card of an open session has its name on a bar at the top, with how long ago its state was reported. When the label of its pane starts with a position, as in `K1 - Newsletter`, that goes first on the bar, as in `K1  P-030  Website newsletter`. Under the bar is what Claude Code is doing in that session, as one of the badges under [Card colors](#card-colors), and next to that the model, in red.

Under a card's name, on a line of its own, is the folder that its session works in, with a `/` after it, as in `proj/`: the one the session was started in, or else the one of its latest step. The folder is left out when it is unknown, and when the card names it already, as for a session that runs in its project's own folder. Under the title is what Claude asks for, such as a command to approve, or a line of its last message; while it works, under that line are the last two things it did, each as what Claude said it is for, or else the command itself.

A card that is `$ commit ready` shows the commit's title, and the `needs you` filter and `n` treat it as one that needs you, as they do one that failed. It stays so until the session's next turn, or until a commit of that title is made after the message, in the repository the session was in or in another that it worked in during the 40 minutes before. When the command gives no title, any later commit where the session was counts.

Other than for the model, the orange of the selected card's name at the bottom, and the usage limits at the top, color tells that state and nothing else: a card that needs you, has a commit ready or failed has a bar of solid color, one at work or finished a bar tinted with its color, and one that rests a gray bar. A session that sent no state has no bar, since nothing is known of it. The colors are the board's own, one set for dark terminals and one for light ones.

The top of the board counts the open sessions and shows how much of your Claude plan is [used](#usage-limits); a terminal with fewer than 24 lines leaves the top out, and names the filter after the selected card. The board starts with only the sessions that need you, or else only those at work, when there are any, and goes back to all projects when the last of them is gone. A badge never changes the status. While a session needs you, the board reports itself to Rex as blocked, with how many do, and as idle otherwise, so that Rex can mark the board's tab; how it shows that is up to Rex.

### Keys and mouse

| Key                                | Action                                                                                                                                                                                                                                     |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `h` `l` or left, right             | Select a column                                                                                                                                                                                                                            |
| `j` `k` or up, down                | Select a card                                                                                                                                                                                                                              |
| `g` `G` or home, end               | Select the first or last card of the column                                                                                                                                                                                                |
| `H` `L` or shift+left, shift+right | Move the card to another column, which writes `status` right away                                                                                                                                                                          |
| `J` `K` or shift+down, shift+up    | Move the card within its column, which writes `rank` right away                                                                                                                                                                            |
| `enter`                            | Same as `proj open`                                                                                                                                                                                                                        |
| `f`                                | Same as `proj open --fresh`, for a project                                                                                                                                                                                                 |
| `/`                                | Find a project by its number, or a project or session by words from its name, whatever the filter. `enter` opens it, the arrow keys select another match, and `esc` goes back to the board with it selected.                               |
| `n`                                | Show only the cards that need you, have a commit ready or failed, and then select the next of them                                                                                                                                         |
| `tab`, `shift+tab`                 | Show all cards, or only those with a session that is open, at work, finished with an answer you have not seen, or waiting for you; a filter with no cards is skipped                                                                       |
| `q` or `esc`                       | Quit                                                                                                                                                                                                                                       |
| click                              | Select a card, open the selected one, press `Answer` on a card that needs you, `Commit` on one with a commit ready or `Open` on one that failed, each of which goes to its tab, show what `more below` counts, or pick a filter at the top |
| drag                               | Move a project to another column, or to another place in its own                                                                                                                                                                           |
| wheel                              | Scroll the column under the pointer                                                                                                                                                                                                        |

### A key for the board

To show and hide the board with a key, define an action in Rex's `init.lua`. Rex's server has a `PATH` of its own, so give it the folders of `proj` and `rex`, which `which proj rex` prints. `rex config check` then says whether the file is right, and `rex config reload` reads it:

```lua
rex.action{
  name = "proj_board",
  title = "Show or Hide the Project Board",
  run = function(ctx)
    local proj, rex_folder = "/path/to/proj/folder", "/path/to/rex/folder"
    local r, err = rex.exec(
      { proj .. "/proj", "board", "--float" },
      { env = { PATH = proj .. ":" .. rex_folder .. ":" .. os.getenv("PATH"), REX_BLOCK = ctx.block_id } }
    )
    if not r then error(err, 0) end
    if r.code ~= 0 then error(r.stderr, 0) end
  end,
}
rex.bind("cmd+b", "proj_board")
```

### Alerts

To hear on a phone, or anywhere else, that a session needs you, give the board, in Rex, a shell command, with `--notify` or in `PROJ_NOTIFY`. The board runs it each time a session starts to need you, has a commit ready or fails, and not for those that already did when the board came up. Only a running board does so, shown or hidden, and when several are up, one of them. The command finds the notice in its environment: `PROJ_NOTIFY_NAME` is the project or session, `PROJ_NOTIFY_STATE` is `needs you`, `commit ready` or `failed`, `PROJ_NOTIFY_TEXT` is what Claude asks for or the commit's title, and `PROJ_NOTIFY_COUNT` is how many sessions need you now. A command that fails, or runs for over 20 seconds, shows its error on the board, and runs again while the session still needs you: after 10 seconds, and then after twice as long each time, 8 times in all. With [ntfy](https://ntfy.sh), whose app shows what is sent to a topic, and whose topic name is all that keeps others from reading it:

```sh
export PROJ_NOTIFY='curl -fsS -H "Title: $PROJ_NOTIFY_NAME" -d "$PROJ_NOTIFY_STATE: $PROJ_NOTIFY_TEXT" https://ntfy.sh/YOUR-TOPIC'
```

In the `init.lua` action above, the same goes into `env`, as `PROJ_NOTIFY = "..."`.

### Usage limits

In Rex, the top right of the board shows how much of your Claude plan is used: of the current 5 hours, of the week with all models, and of the week for a single model that may use only a part of that, such as Fable, as far as your plan has these limits. `22%  (~54% at reset)` means that 22% is used, and that 54% will be when the limit resets if you go on as you have since it last did. In the bar, the heavy line is what is used, the dashes are that forecast, and the thin line is the rest. A limit is green while it will last, yellow when the forecast is 80% or more, and red when it will run out before it resets, with the time it does, as in `60%  (runs out Sun 12 PM)`, or when 90% is used. The forecast is muted while the limit will last. In the first tenth of its time there is no forecast. A terminal with 36 lines or more spreads all of this out. One with fewer than 130 columns leaves out the forecast in numbers, and one with fewer than 90 leaves out all of it.

The numbers are the ones that Claude Code keeps in `~/.claude.json` from its last look at them. When they are over 5 minutes old, the board runs `claude -p /usage` in the background, which uses none of your plan and leaves no transcript. When that fails, such as while you are signed out, the age of the numbers stands before them once it is over 10 minutes.

That file's format is Claude Code's own and can change. As a fallback, when those numbers are missing or over 10 minutes old, the board reads the limits that Claude Code [gives your status line command](https://code.claude.com/docs/en/statusline), if that command saves them; these are only the 5 hours and the whole week. In a status line script for Bash that has `jq` and has read its input into `json`:

```sh
limits=$(jq -c '.rate_limits // empty' <<<"$json")
transcript=$(jq -r '.transcript_path // empty' <<<"$json")
saved="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/state/rate-limits.json"
if [ -n "$limits" ] && [ -f "$transcript" ] && ! [ "$saved" -nt "$transcript" ]; then
  mkdir -p "${saved%/*}" && printf '%s\n' "$limits" >"$saved.$$" &&
    touch -r "$transcript" "$saved.$$" && mv -f "$saved.$$" "$saved"
fi
```

The file takes the time of the session's transcript, so that an idle session, which still has old limits, does not replace newer ones.

### After a restart

To bring the board back after a Rex server restart, add this to Rex's `init.lua`:

```lua
rex.set("resume.trust.proj", { command = { "proj", "board" }, detect = true })
```

## Frontmatter

The state of a project is in its `README.md` frontmatter. `proj` changes only its own properties and keeps the rest of the file as it is.

| Property          | Meaning                                                                                                                                                                         |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `status`          | `backlog`, `active`, `waiting` or `done`. `proj record` sets `active` when there is none.                                                                                       |
| `rank`            | The order within a column, highest first. The project number counts when there is none.                                                                                         |
| `claude_session`  | The session that `proj open` resumes.                                                                                                                                           |
| `claude_cwd`      | The directory that session was started in.                                                                                                                                      |
| `claude_previous` | The session that the current one replaced. `proj open` goes back to it when the newer one has no transcript.                                                                    |
| `checkpoint`      | The folder, relative to the project, whose `README.md` a new session reads. Without it, or as `.`, that is the project's own `README.md`, if it has text below the frontmatter. |

A `README.md` without `claude_session` falls back to the last dated entry under `## Sessions`.

Claude Code deletes old transcripts (`cleanupPeriodDays` in its settings, 30 days by default). A session without a transcript cannot be resumed. `proj open` then starts a new one, from the checkpoint if there is one, and says so above it.
