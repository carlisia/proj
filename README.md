# rex-proj

`proj` is a kanban TUI for the Rex terminal that puts two things on one board: your **projects** and every open **Claude Code session**, linked to a project or not. At a glance you can see which sessions need you; pressing `enter` on a session or a project jumps straight to its Rex tab, or resumes or starts the project's session if none is open.

To turn a wip Claude Code session into a project, type this in it, once you have the [`/proj` skill](#the-proj-skill):

```text
/proj
```

## Two things on one board

|                  | Projects                                                        | Sessions                                                                                          |
| ---------------- | --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| **What it is**   | A numbered folder for any files: code, docs, images, data       | A Claude Code session open in a Rex terminal tab                                                  |
| **On the board** | A card in `Unsorted`, `Backlog`, `Active`, `Waiting`, or `Done` | A row of the sessions list. Linked: also shown on its project's card                              |
| **Shows**        | Status and rank within its column                               | What it does (`working`, `asks`, `commit ready`, `unread`, `failed`, `idle`)                      |
| **Actions**      | Create, search, move, and reorder                               | Jump to tab, clear what it asks or its commit, link to a project, run an alert when one needs you |
| **Works in**     | Any terminal                                                    | Rex (also shows the usage limits of Claude, Codex and Amp)                                        |

- **Plain folders, one metadata file:** `proj` only writes YAML frontmatter to `<project>/README.md` (status, rank, linked session, checkpoint, and when it was done). It moves a project's folder only when you file it under another category or make it inactive. The folders can lie among the files of your notes app, though nothing requires one.
- **Loose coupling:** Each project remembers one session (`proj open` resumes it or starts the first one). Open sessions in Rex don't need a project; `proj record` can link one later.
- **Outside Rex:** Project management and the kanban board work in any terminal, without the open sessions, alerts or usage limits, and `proj open` runs Claude Code in the current terminal.

## Requirements

- **macOS or Linux** (Windows is not supported)
- **[Claude Code](https://code.claude.com/docs/en/setup)** to open projects (other coding agents are not supported)

Optional:

- **[Rex](https://www.superlogical.com/rex)** for open sessions, tab jumping, alerts, and usage limits
- **Codex** or **Amp** so the board shows their [usage limits](#usage-limits) beside those of Claude, in Rex
- **Git** so the board clears `commit ready` once you commit (projects do not need to be Git repos)
- **Longer transcript history** so `proj open` can resume older sessions. Claude Code deletes transcripts after 30 days by default. To keep them for a year, add this key to the settings you already have in `~/.claude/settings.json`:

  ```json
  {
    "cleanupPeriodDays": 365
  }
  ```

  Transcripts take up disk space and hold everything said in a session, including any secrets, so keep them only as long as you need.

## Install

With Go:

```sh
go install github.com/carlisia/rex-proj/cmd/proj@latest
```

Without Go, download the archive for your computer from the [latest release](https://github.com/carlisia/rex-proj/releases/latest). On a Mac with Apple silicon, for example:

```sh
mkdir -p ~/go/bin
curl -fsSL https://github.com/carlisia/rex-proj/releases/latest/download/proj_darwin_arm64.tar.gz | tar -xz -C ~/go/bin proj
```

From a clone of this repo, `go install ./cmd/proj` builds what is checked out. `proj --version` says which version you have.

`proj update` brings an installed release to the latest one, and [the `/proj` skill](#the-proj-skill) with it. It contacts GitHub only when you run it. Versions up to v0.2.0 do not have it: install once more as above, and use it from then on. It leaves a build from a clone alone: pull, and build again.

Add `~/go/bin` (or `go env GOBIN`) to `PATH`, and point `REXPROJ` at your workspace, which is any existing folder that you choose to hold your projects, in your shell's startup file (`~/.zshrc`, `~/.bashrc`, or for bash on a Mac `~/.bash_profile`):

```sh
export PATH="$HOME/go/bin:$PATH"
export REXPROJ="$HOME/path/to/workspace"
```

Projects live in `$REXPROJ/01 Projects/` (created on your first `proj new`), named `P-<number> <title>`. Folders in `01 Projects/x_inActive/` stay off the board, though `proj open` still finds them.

To keep kinds of projects apart, file them under **categories**: folders of your own in `01 Projects/`, each with project numbers and an `x_inActive/` of its own.

```text
01 Projects/
  personal/
    P-001 Garden shed/
    x_inActive/
  work/
    P-001 Website newsletter/
```

Any folder in `01 Projects/` is a category, unless its name starts as a project's does (`P-` and a number) or with a dot, or is `x_inActive`. So make a folder there, or run `proj new` in a terminal and pick `a new category`. Without one, everything works as if there were no categories.

Create your first project:

```sh
proj new Website newsletter --open
```

For Tab completion, `proj completion --help` lists the supported shells, and `proj completion SHELL --help` says how to set up yours.

### Uninstall

Quit every board, a hidden one too, and run `proj uninstall`. It lists what goes and what stays, and asks before it removes the `/proj` skill, the files that `proj` keeps in your cache folder, and the program. Your projects and your sessions stay as they are. `proj uninstall --dry-run` shows the list alone.

It ends with what only you can take away: `REXPROJ`, `PROJ_NOTIFY` and the folder in `PATH`, the completion, and what starts the board in Rex's `init.lua`. If you have the skill in a second config directory, remove it there first: `CLAUDE_CONFIG_DIR=DIRECTORY proj skill remove`.

## Commands

| Command                       | Description                                                                                                                  |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `proj new TITLE [--open]`     | Creates the next numbered folder and prints its path (`--open` starts its first session, `--category NAME` files it).        |
| `proj open [PROJECT]`         | Resumes the project's session, in its tab in Rex when it is open, or starts a fresh one when it has none to resume.          |
| `proj open [PROJECT] --fresh` | Starts a fresh session, which reads the checkpoint first if there is one, and says how to go back to the one before it.      |
| `proj record [PROJECT]`       | Links the current Claude Code session to the project (`--session none` unlinks it).                                          |
| `proj record PATH`            | Links the current session and sets `checkpoint` to `PATH` (must have `README.md`; sets only checkpoint outside Claude Code). |
| `proj move PROJECT CATEGORY`  | Files the project under another category, with the next free number there.                                                   |
| `proj categories`             | Lists the categories, with how many projects each has and which one the board showed last.                                   |
| `proj board`                  | Opens the board (`--once` closes after opening a session or a card, and leaves in the shell what the footer said; `--float` / `-f` toggles one overlay for all of Rex). |
| `proj worker`                 | Reports a worker that Claude Code did not start, to its session ([Workers](#workers-outside-claude-code)).                   |
| `proj skill`                  | Sets up the `/proj` skill in Claude Code: `setup`, `status`, `remove`, `show` ([The `/proj` skill](#the-proj-skill)).        |
| `proj update`                 | Installs the latest release, and the `/proj` skill that comes with it (`--dry-run` only says what would change).             |
| `proj uninstall`              | Removes `proj`, the `/proj` skill and the files that `proj` keeps, once you say yes ([Uninstall](#uninstall)).               |

<details>
<summary>Project matching, quoting, and Rex tab lifecycle</summary>

- **Matching `PROJECT`:** Accepts a number (`26`), title words (`21 nvim`), a number or title words in a category (`work/26`), or a path to (or inside) a project folder. Multiple matches open a picker; omitting `PROJECT` picks from the projects outside `x_inActive/`.
- **`PROJECT` with categories:** A number or title words alone, and an omitted `PROJECT`, mean the category that the board showed last and the projects in none. When the board showed `All` last, they mean every category, and a number that several have opens the picker. What only another category has is named in the error, and so are the categories there are when you mistype one. When one project matches there and others match in the other categories, the command goes on with that one and names the others, as in `note: work/P-026 parser matches too`. `work/26` is a path when something is there by that path.
- **`proj new` with categories:** Asks which one the project goes into. `--category` or `-c` names it, which it needs where there is no terminal to answer in, as in a script or a Claude Code session: there it stops and lists them.
- **`proj move` details:** The project keeps its title, status, session and checkpoint, and an inactive one stays inactive. A project in no category is refused: drag its folder into one, which keeps its number. The folder is renamed on disk, so a link that spells out the old folder breaks. An open session of the project still has the old folder, and a file that it writes there can make that folder again. In Rex the command says so first (`Its session is open: close it first.`), and then moves the project all the same: close the session, or tell it the new folder. A project that is itself a link to a folder somewhere else is refused when the link would not lead to that folder from its new place: move it by hand.
- **`proj categories` details:** Has a line for each category, in the order of the board, after a line of headings. `PROJECTS` counts those on the board and `INACTIVE` those in its `x_inActive/`; `SEEN` is `last` for the one that the board showed last, or the first when it has shown none, or every one when it showed `All`, and `-` for the others. Projects beside the categories are `in no category`, and so are those in an `x_inActive/` beside them. The columns are at least two spaces apart. In a workspace without categories it prints a note alone, to standard error.
- **`proj new` details:** Quotes around `TITLE` are only needed for characters the shell interprets (such as `&`). Concurrent `proj new` calls safely receive distinct numbers.
- **A project that was moved or renamed:** Its session opens again, also when it was started in the project's own folder: Claude Code then resumes it in the folder that the project has now. When the folder that is gone was somewhere else, such as a removed worktree with the project's number, `proj open` says so and starts nothing.
- **A project that cannot be read:** One `README.md` that cannot be read stops `proj open` and `proj record` for its own project alone, with an error that names it. Every other project works as usual.
- **Duplicate-open guard:** Running `proj open` while a project's Rex tab is still starting switches to that tab so a session never runs twice. If Rex hasn't reported the tab ID yet, re-opening is blocked for 15 seconds, or for as long as Rex takes to make the tab if that is longer.
- **Exit behavior:** Rex tabs close automatically when Claude Code exits cleanly. On error, a shell stays open with the failure output above it.

</details>

## Workers outside Claude Code

Claude Code reports its own subagents and background shells to Rex, and the board shows them with their session. A worker that something else starts, such as a script, tmux, or an orchestrator that runs a fleet of agents, is unknown to Claude Code: the session that started it ends its turn, and reads `unread` while the worker runs on. `proj worker` puts such a worker on record. The session it works for then counts it as it counts the workers that Claude Code reports, on its row of the [sessions list](#sessions-list) and on its project's card, and reads `* working` while a worker is in a turn, unless the session needs you. Workers get no rows and no cards of their own.

| Command                                                                            | Description                                                                                                                    |
| ---------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `proj worker run [--id ID] [--title TEXT] [--model NAME] -- COMMAND...`            | Runs the command as a worker, on record from its start to its end. The command takes the place of `proj`, as the same process. |
| `proj worker start ID [--title TEXT] [--model NAME] [--state STATE] [--note TEXT]` | Reports a worker, or reports it again in place of what was on record. `--pid PID` or `--ttl DURATION` ends it.                 |
| `proj worker set ID [--state STATE] [--note TEXT] [--title TEXT]`                  | Changes what a worker is reported to do.                                                                                       |
| `proj worker done ID`                                                              | Reports a worker as over. One that is not on record is no error.                                                               |
| `proj worker parent`                                                               | Prints the session that a worker started here reports to, for `--parent`.                                                      |
| `proj worker list`                                                                 | Lists the workers that still run, whatever session they report to, and when each ends. Says so when none runs.                 |

```sh
proj worker run --title 'api tests' --model 'Opus 5.6' -- ./run-worker.sh
tmux new-window "proj worker run --parent '$(proj worker parent)' -- ./run-worker.sh"
```

| Who starts the worker                              | What it does                                                                                                                |
| -------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| Claude Code itself: a subagent, a background shell | Nothing. Claude Code reports these to Rex.                                                                                  |
| A command in Claude Code's Bash tool, or a hook    | Puts `proj worker run --title ... --` in front of the worker's command.                                                     |
| The same, into tmux                                | Also passes `--parent "$(proj worker parent)"`: a tmux window has the tmux server's environment.                            |
| A launcher with a start and a stop of its own      | `proj worker start ID` when it starts the worker, with `--pid` if it knows one, and `proj worker done ID` when it stops it. |
| A worker that is itself a coding agent             | In its turn hooks: `proj worker set "$PROJ_WORKER_ID" --state working`, and `--state idle` when the turn ends.              |
| A worker that starts workers                       | Nothing more: they report to the same session through `PROJ_WORKER_PARENT`.                                                 |

<details>
<summary>IDs, models, states, how a worker ends, and which session it reports to</summary>

- **ID:** Names one worker on this computer, and you choose it. Use `/` to nest, with the launcher's name first, as in `fm/api-tests`. It has 200 bytes at most, and no control characters, marks that reorder text, or spaces at an end or in a row. `set` and `done` take only the ID, so they work from any shell. `run` without `--id` makes one up, and gives its command the ID in `$PROJ_WORKER_ID`. A `run` with the ID of a worker that still runs takes its place on record and says so, and gives the ID back when its command does not start.
- **Model:** `--model` names the model that the worker runs on, by the name to show, such as `'Opus 5.6'`, and the detail of the session has it beside the worker. `set` keeps it, and a `start` without it drops it.
- **State:** `working` (in a turn), `blocked` (waits for an answer) or `idle` (rests between two turns). Only `working` keeps the session at `* working`. A `blocked` worker is counted on its session's row of the list, as `1 waits`, whatever the session itself does, and is named first in the detail and on a card that lists workers, there as `name waits: note`. It never makes the session one that needs you: its prompt is answered somewhere else. An `idle` worker is counted with the others, and has no line on a card; the detail names it last, with the mark `o`. `--note` is one line on what the worker does or waits for; a new state without `--note` drops the note.
- **How a worker ends:** With `proj worker done`, or when its process is gone, however it ended: the one given as `--pid`, or for `run` the command itself, which gets every signal directly and ends with its own exit code. Or when `--ttl` has run out, for a worker with no process on this computer, such as one on another host. `start` again with `--ttl` renews it, as a new worker under its ID: its time in the detail starts again. A worker with neither lasts until `done`. The board checks at every look, so a worker that was killed leaves the board within seconds. A process is known by its ID and the time it started, so a later process that got the same ID keeps no worker alive.
- **Which session:** A worker reports to `--parent`, or else to `$PROJ_WORKER_PARENT`, or else to the Claude Code session that runs the command, which Claude Code names in `CLAUDE_CODE_SESSION_ID`, `REX_BLOCK` and `CLAUDE_PID` for its Bash tool and its hooks. `proj worker parent` prints it as `session:<ID>,block:<pane>,pid:<process>`. `start` fails where none of these names a session. `run` still runs its command there, with a note that it is not reported.
- **Clear, close and resume:** `/clear` gives a session another ID while its pane and its process stay, and closing and resuming a session keeps the ID and changes the other two. A worker is found by either, and its record then takes what the session has now, so it is found again after the next change. The board does this at each look, and so does every `start` and `run` from the session, but not one from a worker of the session, whose `$PROJ_WORKER_PARENT` can be from before the clear. What that worker starts is still with the session, by the worker's own record. A worker is lost from its session only when that session is cleared and then closed with no board up and no report in between. It is still on `proj worker list`, and reporting it again brings it back.
- **A closed session:** Its workers stay on record and are not on the board. `proj worker list` has them, and they are back with the session once it is resumed.
- **Records:** One file for each worker in `proj/workers` under your cache folder (`~/Library/Caches` on macOS), readable by you alone. The board reads them every few seconds, and says in its footer when it cannot read one. `proj worker list` then lists the rest, says why, and exits 1. Rex is not told, so what the Rex app itself shows for a tab does not change.

</details>

## The `/proj` skill

`proj record` links a session to a project. The optional [`/proj` skill](skills/proj/SKILL.md) for Claude Code also has Claude write a **checkpoint** first, so that `proj open --fresh` can continue the work in a fresh session. It goes in the project's folder, as four files:

| File                              | What it has                                                                                                |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `README.md`                       | Why the work started, its status, what to do next, your instructions, and the sessions that worked on it   |
| `01-decisions-and-dead-ends.md`   | What was settled and why, and what was tried and ruled out                                                 |
| `02-working-state.md`             | How things stand, each item marked as verified, untested or assumed                                        |
| `03-next-steps.md`                | The steps that remain, the open questions, and a prompt for a fresh session                                |

An `artifacts/` folder has the scripts and drafts that exist in the chat alone, if there are any. In a folder that holds other files and no checkpoint, it goes into a subfolder named for the time.

The skill runs the `proj` command, so [install `proj`](#install) and set `REXPROJ` first. Then install the skill for all your Claude Code sessions:

```sh
proj skill setup
```

The skill is built into the program, and a new version can bring a new skill. `proj update` installs that too, and keeps the text that you had in a file beside it if it may have changes of yours. After an update by other means, such as `go install`, run `proj skill setup` again, which overwrites what you changed. `proj skill status` says whether yours is `current`. If you installed the skill with `curl` before, `proj` does not know the file as its own: replace it once with `proj skill setup --force`. A link in its place is never replaced: remove it by hand first.

To read the skill before you install it, run `proj skill show`. Its section "What this skill does on your computer" lists every command that it runs, what it reads, where it writes and what it never does. The skill gives itself no permissions, so Claude Code asks you before a command whenever your settings say so.

The skill is in no plugin marketplace, because it is part of the program: `proj skill setup` installs the one that matches the `proj` you have. A marketplace would serve the skill from this repository, apart from the program, and the two could then disagree.

Then type it in the session you want to keep:

| Input                     | What Claude does                                        |
| ------------------------- | ------------------------------------------------------- |
| `/proj`                   | Uses the project that covers this work, or creates one  |
| `/proj 26`                | Uses project 26; title words and paths work too         |
| `/proj work/26`           | Uses project 26 of the category `work`                  |
| `/proj 26 the parser bug` | The same, with the checkpoint focused on the parser bug |
| `/proj 26 minimal`        | The same, with `README.md` alone                        |

If it isn't clear which project you mean, Claude asks before it writes anything. Running it again updates the checkpoint and keeps the sections you added to it. In Rex, the session's tab takes the name of the project's folder. It only runs when you type it, and it creates `$REXPROJ/01 Projects` if that is missing.

## Board

The board has two views, and `p` goes from one to the other. The header has both on one line, each with how many it has, how many of those need you (`!`), are at work (`*`), unread (`+`) and idle (`o`). A click on a name shows that view, and a click on a count shows its view with those sessions or projects.

- **Sessions:** Every open Claude Code session in Rex, of a project or of none, in one list. The board opens on it when a session is open.
- **Projects:** A kanban of the projects alone, in the columns `Unsorted` (missing or unrecognized `status`), `Backlog`, `Active`, `Waiting`, and `Done`. An open session shows on its project's card, and a session of no project has no card. `Unsorted` and `Backlog` are in the order you give them, `Active` and `Waiting` in the order of activity, the latest first, and `Done` has the ten projects that were done last. `Unsorted` has a column only while it has a card. The board opens on it when no session is open, and outside Rex it is the whole board.

With [categories](#install), the projects are those of one category at a time, or of all of them: `f` goes to the next one and `F` to the one before, and the board opens in the one that it showed last. `All` comes first in the line of the categories. The counts of the projects in the header are of every category, whichever is up, as the sessions list and its counts always are.

`?` explains every key, in either view.

### Sessions list

The list groups the sessions by what they are to you, in this order, and leaves out a group that has none.

| Group       | Mark        | Sessions                                                                        | A row has                                                    |
| ----------- | ----------- | ------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| `NEEDS YOU` | `!` `$` `x` | Asking for an approval, an answer or a sign-in, with a commit ready, or failed. | Two lines: the session, and its state with what it asks      |
| `WORKING`   | a spinner   | Running a turn, or only its workers are at work.                                | One line                                                     |
| `UNREAD`    | `+`         | Ended a turn you haven't viewed yet, or marked as unread with `c`.              | Two lines: the session, and what it said last                |
| `IDLE`      | `o`         | Viewed since its last answer, marked as read or cleared with `c`, or not prompted yet. | One line                                                     |
| `UNKNOWN`   | `?`         | No state sent to Rex yet, or a state the board does not know.                   | One line, with its state after the name (`no report`)        |

<details>
<summary>Rows, the detail, and what the board opens on</summary>

- **A row's first line:** The session's name (its project's title; for a session of no project the label that somebody gave its tab, or else the title that Claude Code has for it, or else the name of its folder), its working folder and branch (`proj/ @ main`), the tab's position where your Rex configuration labels tabs with one (`K1`), and the time that its state has lasted: since the session last reported it, or for a session at work since your last message to it, as in the detail. The name, the folder and the position each start at one column on every row, and the times line up at the right. The number of its project and its model are in the detail. Within a group, the session with the shortest time is on top, so the times grow down the group. Sessions of one time are in the order of their tabs (`A2` before `A10`, `B1` before `AA1`), then by name. As the list gets narrower, the folders move from the middle of the row to the left, then they are cut, then they are left out, and then the positions are. A name is cut where the next column starts, down to 16 columns, and the times stay.
- **Under it:** A row in `NEEDS YOU` has its state and what the session asks, as in `! asks  Which color?`, and one in `UNREAD` has what the session said last, or `+ unread` where it said nothing. Both have a stripe at the left over their two lines, a thin line in the color of the state, and an empty line apart from the rows beside them. What they say is without its Markdown, while a command to approve stands as it is. Any other row is one line, with the mark of its state at the left. So is a session cleared with `c`: its row has the one word `cleared` after its name, in dim, in `UNREAD` and later in `IDLE`, and what it asked, or the title of its commit, is in the detail, under `Asked`. What a session is doing and its goal are in the detail too.
- **Workers:** The row of a session that gave work to an agent counts what it runs, after its name in dim: `1 worker`, or `5 workers`. That is all that it has, at work, waiting or idle, as the detail counts them, be it one of Claude Code's own subagents, a [worker reported with `proj worker`](#workers-outside-claude-code), or a shell command beside them. Shell commands with no agent beside them, however many, show neither here, nor in the detail, nor on a card, unless they are the only reason that the session is `working`, its own turn being over. A worker that waits on a prompt of its own is shown in yellow, as in `5 workers, 1 waits`, and by `1 waits` alone where the row has no room for more; it leaves the session in its group. The row names none of them; the detail does. The mark of a session at work is a spinner, also where only its workers are at work.
- **Selection and scrolling:** The selected row is the only one with a filled background, and nothing else of it changes. The list scrolls to keep it in view. A line above or below the rows says how many sessions are hidden there, and how many of those need you: `12 more below, 1 needs you`. With none hidden above, the list starts with the heading of its first group. A thin bar at the right edge of the list shows which part of it you see, and is not there while all of it shows. The columns of the projects and the listing of `?` have one too. Rows move: a session changes group when its state changes and goes to the top of its group when it reports, and the selected session stays selected wherever it goes.
- **The detail:** In a terminal of 120 columns or more, the selected session has its detail on the right of the list, past a rule. The list has 45% of the board's width, between 68 and 96 columns, and the detail has the rest. Both start on the same row, under an empty one that parts them from the header. A terminal under 24 rows, whose header is one line, has no empty row there. A narrower terminal has the list alone, and the name of the selected session over the keys. From the top, the detail has:
  - **The session:** Its name, in bold. Under it its state, in color, and how long that has lasted (`! asks  for 14 minutes`): since the session last reported that state. A session at work shows how long ago you sent it your last message instead (`* working  for 25 minutes`), because Claude Code reports that it works again at every step it takes, so the other time would start over each time. What programs send does not count: results of tools, hooks, notices of tasks and messages of other sessions. Where the session's transcript has no message of yours, the time of the last report stands. The row and the card of the session have the same time. Then, in dim, the number of its project with the category (`P-004 in career`), its tab, its working folder and branch, and its model in lower case (`fable 5.2`). The name has one line, and so has the place: each ends in `...` where it is cut. The place loses its model first, then its folder and its category, and keeps the number and the tab longest. A session with nothing to show there has an empty line.
  - **Its buttons:** Under that, the keys that act on the session, each of which takes a click too: the button of its card (`Answer`, `Approve`, `Sign in`, `Commit`), or `Open`, for `enter`, then `Fresh` for `R` where the session is a project's, and `Clear` for `c` where there is something to clear, or `Needs you again` to take that back. The last one is `Project` for `p`, which leads to the card of the session's project, or `New project` for `P` in a session of no project. That one goes first where the detail is too narrow for all of them. They are on the same line of the terminal for every session, whatever it asks and however long its name is, and stay however low the detail is: a low terminal has them higher up, for every session alike.
  - **What it asks:** Under the buttons, for a session that needs you, in plain text: the question, the title of the commit that is ready (or a line of the message, if its command gives none), or the error. A command to approve is in a gray block. A message that ends with what the session asks has it once: here, with its code as the message has it, and the message below then ends before it. A question that takes more than five rows is cut off here and whole in the message. A detail too low for the question leaves it out.
  - **Its labels:** Under an empty row, what there is to say about the session, each under a label in dim. Every text starts at one column, the same in each session whichever labels it has, and wraps under itself. An empty row parts two labels. A label with nothing to show is not there, and leaves no row. After `c` the first one is `Asked`, with `(cleared)` before what the session asked, or before the title of its commit.
  - **`Goal`, `Next`, `Waits on`:** What the newest recap says about the session, however far back in the session that is: the one Claude Code writes by itself when you have been away, or the one you ask for by typing `/recap`. `Goal` has its first sentence, `Next` its next step, and `Waits on` what it says the session waits on: the sentences of the next step from one that starts with `Awaiting`, `Waiting on` or `Waiting for`. Each is whole, on as many rows as it takes. Once Claude has said or done something since that recap, it may no longer hold: `Goal` then starts with `(may be out of date)`, `Next` with `(may be done)` and `Waits on` with `(may be over)`, each in dim. A search goes by the goal and the next step either way.
  - **`Doing` or `Done`:** The latest step the session took: what Claude said its command is for, or else the command, or the file it read or wrote. A command is one line, cut at its end. It starts at the first command that does more than set the stage: assignments, `cd`, `set`, `export` and comments before that are left out. It is `Doing` while the session is in its turn, also when that step waits for your approval. It is `Done` once the turn is over: when the session is `unread` or `idle`, asks you something in its last message, has a commit ready or has failed, and while only its workers go on. Any other step is cut off after four rows. A session with no step to show, such as one that has only talked of late, has neither.
  - **`Workers`:** What it started and still runs, for a session that gave work to an agent, or that is `working` only through its shell commands. First how many, in words, as in `2 running, 1 waits, 1 idle`. Under that, each by name, after the mark of its state in the color that it has everywhere: first those that wait (`!`), each with what for, in yellow, then those at work (`*`), with the shell commands after the others of their kind. Those that are idle are in the count alone, with `Show w` beside it: `w`, or a click on the count, names them too (`o`), last, in dim and under an empty line while there is room for one. This holds for every session until you press `w` again, and a new board starts without them. Between the mark and the name each has a time in dim (`40s`, `9m`, `3h`, `2d`), in a column of its own, so the names line up. For a worker reported with `proj worker` it is how long ago its `start` or `run` was while it works, and how long it has waited or been idle otherwise. A worker that Claude Code runs counts from its last report to Rex, which is all that Rex keeps. One that has no time leaves its place empty, and a worker that is over is no longer listed. At the right end is the model that it runs on, for a worker reported with `--model`, in dim and 20 columns wide at most. A shell command that the session runs in the background has the word `shell` there, and so has a monitor that runs one. Each worker has a row before any has a second one for its note, and none has more than two. The last message has eight rows under its heading, or as many as a shorter one takes, before any worker is named. With too few rows for all the names, the last line counts the rest (`2 more`).
  - **`Last message`:** Last, in the rows that the rest leaves. The names of the workers leave it eight rows under its heading, or as many as a shorter message takes. In a detail too low for that the names go first. The message has the rows that are left, down to three, and with fewer it goes too, then the texts above it from the last one up, and then the lines under the session's name; the count of the workers stays, and so do the buttons. The heading has at its right how many lines of the message come before those that show and how long ago Claude said it (`106 earlier lines   1d ago`). Under it, after an empty row, is the end of the message. It starts at whatever row fills the room, which can be in the middle of a paragraph. `K` and `J`, `shift+up` and `shift+down`, and the wheel over the detail scroll it a line at a time, and nothing else in the detail moves. The heading then also says how many lines are below (`66 earlier lines, 40 below   1d ago`), and leaves out the age where it has no room for all. The message stays where you scrolled it while the board looks at the session again, and goes back to its end when you select another session or the session says something new. The board reads the last 1,000 lines of a message: the heading counts those before them too, and `enter` opens the session for them, while `y` copies them with the rest. A line of more than 4,000 bytes has its start and its end, with ` ... ` between them. A thin bar at the right of the text shows which part of the message you see, and is not there while all of it shows. Headings and strong text are in bold, and emphasised text is slanted (`*so*` or `_so_`, without the marks). Code is as bright as the text around it, on a band a shade off the terminal's background: behind a code span, and behind a code block as wide as the text goes. A terminal that does not report its background color gets no band: code blocks are indented by two there, and a code span keeps its backticks. A line that takes more than one row goes on under its own text, past its indent and past the bullet or number of a list item. The lines of code blocks are cut at the edge.
  - **The rest of its Markdown:** A link shows its text, underlined, and one without a text its address; an address alone is underlined too, and whole over as many rows as it takes. A picture shows its text in the same way. `[text][1]` shows its text where the message has a line `[1]: address`, and that line stays. A quote has a thin dim line at the left of each of its rows, one for each level. A task has its box, `[ ]` or `[x]`, without the mark of the list before it, and the box of a done one is dim. A rule (`---`, `***` or `___`) is a thin line across the text; right under a line of text, `---` and `===` make that a heading. `~~text~~` is struck through. `&amp;`, `&lt;`, `&gt;`, `&quot;`, `&#39;` and `&nbsp;` are their characters, and `<br>` breaks the line, also in a cell of a table. Any other tag stays as it is written, and so does all of this in code and after a backslash.
  - **Tables in it:** A Markdown table has its columns lined up, each at the side that its `---:` or `:-:` names, under a bold heading with a thin line below it. Where it is wider than the detail, the widest columns give way: their cells wrap, and an empty line parts the rows. No column gives way to less than 12 characters. A table that would need that has the cells of each row one under another instead, with the heading before each (`Before: 32 of 60`). What counts as a table is what does on GitHub: a line of headings, and under it a line of dashes with as many cells. A bar in a code span is text here, though, and a cell more than the heading has is shown. Any other line that starts with a bar shows as it is and is cut at the edge, and so do the rows of a table whose heading is before the last 1,000 lines.
  - **Copying from it:** Drag over the detail to select text, in the detail alone, and let go to copy it. The footer says `copied 3 lines`, or what went wrong. What you get is the text and not its layout: a line that takes several rows comes out as one, and a code block as Claude wrote it, with its tabs and empty lines, so that a command can be pasted and run. A line that is cut at the edge is copied whole once the selection reaches its end. A label (`Goal`) is copied only when you drag over it. Links, quotes and the like are copied as they show, without the line beside a quote, and a rule is not; `y` has the Markdown. A table comes out as its rows, with a tab between two cells, so that it can be pasted into a sheet (a `<br>` in a cell is a space there): a drag within one cell copies the text that it went over, one over more cells of a row has each of them whole, and one over more rows has the rows whole. Past the first or the last row of the message the drag scrolls it, and the selection goes on. While you hold the button the detail stays as it was, whatever the session does. `y` copies the whole last message as Claude wrote it, with its Markdown and with the lines before the last 1,000. On a Mac the text goes to the clipboard of the computer that the board runs on, through `pbcopy`. Elsewhere the board asks the terminal to copy it (OSC 52), and says `asked the terminal to copy`, since a terminal does not answer whether it did.
- **What the board opens on:** With a session open, the sessions list, with its first row selected: a session that needs you, or else one at work, an unread one, one at rest. With no session open, the projects, with all cards. It is settled once, by the first look at the sessions or by your first key or click, whichever comes first. `n` alone, pressed before that look, waits for it, and goes to a session that needs you.
- **What the floating board opens on:** Where you left it, when that was the projects: the same category and the same card. When that was the sessions, and you press its key in a pane with a session, the sessions list with that session selected, whatever its state. A hidden board with a search in it, or with the title of a new project half typed, comes back as it was, and so does one that you bring up from a pane without a session. In all else it opens by the rule above. This holds for a hidden board and for a new one, as after `q`, in another tab or once Rex has restarted; a filter or a search on the projects is not kept for a new one. The floating board closes when it opens a session or a card. After a fresh start that replaced a session it hides instead, as with `esc`, so that the way back is in its footer when you bring it up again from the same tab.
- **From one view to the other:** What you selected in one view is selected in the other when that one has it: the row of a project's session, or the card of a session's project, for which a filter that hides the card gives way to one that shows it. A view in which you selected nothing leaves the other as it was, so going there and back changes nothing.
- **Sessions of no project:** Are rows of the list alone. `enter` opens one, and having Claude run `proj record NUMBER` inside the session links it to a project, which then shows it on its card. They cannot be started `--fresh`.
- **A project from a session (`P`):** On a session of no project the footer asks for the title of a new project, filled in with the session's name, and with categories for the one it goes into: that of the projects view, or the next with `tab`. While it asks, letters are text, `backspace` takes the last one off and `ctrl+u` all of them, and pasted text goes in too. `enter` makes the numbered folder and links the session to it, as `proj new` and `proj record` do, and `esc` leaves everything as it was. The session stays selected, and `p` then leads to its card in `Active`. No checkpoint is written: type `/proj` in the session to save one. If nothing could be made, the question stays with the reason. If the folder is there and the link failed, the footer has the command that makes it.
- **A session open in two tabs:** Has a row for each tab. The rows and their details share what is the session's: its project's name, its model, its folder and branch, and what its recap and its last message say. Each has the position and the state of its own tab, and `enter` goes to that tab. `R` on either starts the project fresh, and `p` leads to the project's one card, which shows the first of the tabs that Rex lists. A question in the last message and a commit that is ready are the session's too: they count once in `needs you`, give one alert, and `c` clears either on both rows. An approval that one tab waits for is that tab's alone.

</details>

### Card colors

On the projects, a project with an open session has a card with a gray outline, whose left side is a stripe in the color of the session's state. A project without one is a single line, and has no stripe. The selected card has a bright outline and a heavier stripe in the color that it had, and shows its button if it has one, and after it `Details` for `p`, which leads to the session's details in the list. That takes a click, which opens nothing, and is there only where the list has room for the details. `p` goes back to what the other view had if you have selected nothing since the view came up, and then neither view offers it. A selected line is on blue. Neither changes any other color. The state of a session never alters a project's kanban `status`. The sessions list and the detail have the same colors, and nothing in them but a state has one: names, models and workers are plain, and a worker that waits for you is yellow.

| Color  | Stripe | State            | Meaning                                                                                                                 |
| ------ | ------ | ---------------- | ----------------------------------------------------------------------------------------------------------------------- |
| Yellow | Yellow | `! asks`         | Waiting for command/tool approval or a sign-in, or its last message ends by asking you and has no commit ready.         |
| Yellow | Yellow | `$ commit ready` | Last message contains a `git commit` code block for a commit that is not made yet, also when it asks you something too. |
| Red    | Red    | `x failed`       | Claude Code reported an error to Rex (grouped with `needs you`).                                                        |
| Blue   | Blue   | `* working`      | Running a turn, or only its workers are at work.                                                                        |
| Green  | Green  | `+ unread`       | Ended a turn you haven't viewed yet, or marked as unread with `c`.                                                        |
| Gray   | Gray   | `o idle`         | Viewed since its last answer, marked as read or cleared with `c`, or not prompted yet.                                  |
| Gray   | Gray   | `? no report`    | No state sent to Rex yet (unrecognized states show their name, e.g., `? paused`).                                       |

<details>
<summary>Card anatomy, state transitions, filters, and responsive layout</summary>

- **A project without an open session:** Is one line: its title, and at the right, in dim, what there is to go on with: `closed` for a session that is on no pane and can be resumed (one that is open and does nothing is `idle`), `checkpoint` for a checkpoint alone, and `-` where there is neither. A status that the board does not know stands there instead. A title that is too long for what stands beside it ends in `...`. While the line is selected, the footer has the whole name with the number, then what `enter` does (`session closed, enter resumes it`, `checkpoint only, enter starts a session from it` or `no session, enter starts one`), a status that the board does not know, and the folder that the project was last worked in. On a narrow terminal what `enter` does goes before a long name: the words before the comma go first, and then the end of the name, but `no session` stays while 16 columns of the name do.
- **Columns:** A thin gray line is under the heading of each column, an empty one too. The titles, the text of the cards and the headings start two columns in from the left edge of the column, as the names in the header do from the edge of the board. Lines and cards follow each other without an empty line. The number of cards that are hidden has a line of its own above them and below them (`3 more above`, `2 more below`), which is there only while some are.
- **Open session card layout:**
  1. **Title:** The project's title, on up to two lines, with the state at its right. The project's number is in the footer while the card is selected. The card has a rounded outline and no background. The left side of the outline is a stripe in the color of the state, thin, and heavy while the card is selected. The other three sides are gray, and bright while the card is selected: white on a dark terminal and near black on a light one.
  2. **State:** Its mark and its word, in its color, and then in dim the time that its row in the sessions list has, as in `! asks 4m`. It stands at the right of the title and ends where `closed` does on the line of a project without an open session, so it is in the same place on every card. A long title is cut for it. Where the title would have fewer than 12 columns, the state has a line of its own under it, still at the right, and in a column too narrow for the time as well it stands there alone.
  3. **What it says:** What Claude is asking for, the title of a commit that is ready (or a line of the message, if its command gives none), or the start of its last message. Once the turn is over (`unread`, `idle`, `no report`) and Claude Code has written a recap of the session, the session's goal stands there as `Goal: ...`, which is the recap's first sentence, with the recap's next step under it as `Next: ...`. If Claude has said or done something since that recap, the next step starts with `(may be done)`. A recap that names no next step has the last message under the goal instead. Claude Code writes recaps by itself unless its settings turn that off, and one that you ask for with `/recap` counts either way. Without one the card shows the last message, and a recap never changes a card's state, the filters or the alerts.
  4. **Workers:** What the session reports as started and still running (a subagent, a long test run), and after it the [workers reported with `proj worker`](#workers-outside-claude-code), each on a line that starts with `&`; past two, the second line counts the rest, idle ones too. Shell commands with no agent beside them have a line only where they keep the session at work, its own turn being over. A worker that waits comes first, as `& name waits: what for`, and an idle one has no line. A session whose turn is over while a worker is at work stays `* working`, unless it needs you or has a commit ready. A card whose session is `unread` or `idle` lists no workers unless you cleared it, so a worker that waits while none is at work is not on it: the [sessions list](#sessions-list) has it, as `1 worker, 1 waits` on the row of its session.
  5. **Place:** The tab's position if the tab's label starts with one (`K1` for `K1 - Newsletter`), and the working folder with a trailing `/`, from where the session started or ran its latest step; the folder is omitted if unknown or already matching the project's own folder. The git branch follows it, as in `K1  proj/ @ main`, when Claude Code recorded one at the session's latest step; it is left out where Claude Code recorded none, as it does outside a repository, and once the session has moved out of the folder it started in.
  6. **Button:** On the selected card alone, under an empty line. On an `asks` card it says what is asked, when Claude Code tells Rex: `Approve` for a command or tool, `Sign in`, and `Answer` for anything else. `Commit` and `Open` are on `commit ready` and `failed`. Each one opens the session's tab, like `enter`.
- **Copying from a card:** Drag over the card of an open session to select text on that card alone, and let go to copy it. The footer says `copied 2 lines`, as it does for the detail. You get the text without the outline and with a line that wraps as one; the state and the time are copied only where you drag over them, and a text that the card cuts off is copied as it shows. While you hold the button the cards stay as they were at the press. Dragging never opens a session and never moves a card: only a click opens, let go where it was pressed. A card moves with `H` `L` and `J` `K`, or `shift` and an arrow.
- **Order of the cards:** `Unsorted` and `Backlog` are in your order: the `rank` of each project, highest first, which `J` `K` change. `Active` and `Waiting` are in the order of activity, the latest first, and there `J` `K` only say so, while the footer names `HL` alone. The activity of a project is when its open session last reported, which for a session at work is its latest step and not the time on its card; without an open session, when the session on its record said its last message; and without either, when its `README.md` was last written. A `README.md` that was written later than the time that the session gives counts for more: a move to another column writes it, so a card that you just moved is the first of its new column, and so does anything else that changes the file, such as an edit of your own. Sorting writes no `rank`, so a card that goes back to `Backlog` is where its rank puts it. `Done` has the cards of the ten projects that were done last, the latest first by their `finished` time, and a line under them counts the others (`27 done earlier`). With `All` up, those are the ten of each category. A project that was done before `proj` noted the time comes after all that have one, by its activity. An earlier one is a search away, since `/` finds every project, `proj open NUMBER` opens it, and its card is back while its session is open or it is selected.
- **Search (`/`):** Searches the view that is up. On the projects it ignores the active filter: every word you type must be in the card's number or title, or, for an open session, in what its card says: the tab's label, the working folder and branch, what Claude asks for or said last, the names and notes of its workers (but not of shell commands that do not show), and the goal and the next step of its recap. On the sessions list it goes by the same words and the name of the session, over the sessions. With categories, a search of the projects stays in the one that is up, and goes through every category with `All` up.
- **Clearing `+ unread` → `o idle`:** Transitions once you mark it as read with `c`, open the card from the board, make its proposed commit, switch _into_ its Rex tab after viewing another tab, or, on a Mac, read it where it ended: its pane shows in the tab in front, Rex is the app in front, and you use a key or the mouse 3 seconds or more after the turn ended. (Without that sign it stays `unread`, in case you stepped away. Keys that go to a floating board over the session do not count; the key that opens the board does.) `c` on an idle session marks it as unread, and it stays so until you look at it in one of these ways. Another turn of the session ends either mark. Seen state is shared across all board instances on the machine.
- **Clearing `! asks` and `$ commit ready` with `c`:** Clears the selected card or session, which then reads `o idle`, whatever it waits for: an approval, a sign-in, a question from Claude Code, a message that ends by asking you, or a commit to make. Where a message has a commit and also asks you something, the first `c` clears the commit, so that it reads `! asks`, the second clears the question, and the third takes both back. The card keeps what it asks or the title of its commit, with `cleared` before its state, its row of the list goes to `IDLE`, and `enter` still opens its tab; `n`, the `needs you` filter and count, the row the board opens on, and alerts all leave it out. It lasts for that one wait: once the session says or reports anything new, the card needs you again if it still waits. `c` on a cleared card takes it back at once. `c` does nothing on a session that works, failed or has no report, and the footer says why. Clearings are shared across all board instances on the machine and outlast a restart.
- **The filter follows the selected card:** On the projects, with a filter on, when the selected card's session changes state so that the filter no longer has it, the filter switches to the one that does and the card stays selected: `working` to `unread` when its turn ends, `needs you` to `working` once you answer, and so on. Nothing switches with no filter on, during a search, for a card that is not selected, or for a session that closed or that has no report (no filter has it, so the card stays in place until you move the selection). Clearing a card with `c` does not switch while other `needs you` cards remain: you stay with the rest of them, and the cleared card leaves that list when you move off it. Clearing the last one switches to `idle` with the card selected. The filter follows its card while the sessions list is up too, so the card is there when you come back.
- **A filter that empties:** When no project of any category passes the filter that is on and there is no selected card to follow, it steps to the nearest filter on its left that lets some through, in the order that the header has them: `needs you`, `working`, `unread`, `idle`. Left of `needs you` is every project, with no filter on. The selected card stays selected if that filter has it; otherwise the first card there is selected. Picking a filter that has nothing steps left the same way. A filter that only other categories have projects for stays on over an empty board, and the footer says so, as in `only + unread: none in craft, 2 in other categories (tab)`.
- **Clearing `$ commit ready`:** Displays the commit title, or a line of the message if the command gave none, and counts toward `needs you` filters, `n`, and alerts. Clears on the session's next turn, with `c`, or for good once a matching commit is made, also when you then amend it, undo it or leave its branch. A commit counts in the repo where the session is, and in any repo that it worked in during the prior 40 minutes (if the command gave no title, any later commit in the main folder of a repo that its block names clears it; where the block names none, any later commit where the session was does, and so does one in the main folder of another repo that it worked in, but not one in a linked worktree there). A repo counts as named or worked in when a command goes to it with `cd` or `git -C`, also through a variable that the same command or block gave a plain value, as in `set r ~/code/site`. The title is the one in quotes after `-m` or `--message`; in single quotes, `\'` is an apostrophe, as in fish. A title that only a shell could work out, such as one that goes on after its closing quote or starts with `$(`, counts as none. Once the commit is made or cleared, a session whose last message also asks you something reads `! asks`.
- **Categories:** With two or more categories, the projects have a line under that of the views with `All` and then each of them, in the order that `f` goes through them, each with how many projects it has on the board, and the one that is up lit: `All 31   career 4   learning 6   personal 12   research 3   side projects 6`. A click or tap on one goes to it. It is apart from the views above it and from the columns under it by the height of a pill. With one category, the first line of the header names it, after the counts of the projects (`in personal`). Where the terminal is too narrow for all, the line leaves out the last ones, though never the one that is up, and counts them at its end, as in `All 31   career 4   personal 12   3 more >`; a click on the count goes to the first one that it stands for. While projects lie beside the categories, `in no category` counts as one of them: it comes right after `All`, and `f` goes there too; it is gone once the last of them is filed. On the sessions list the detail names the category of the selected session's project, or the footer where there is no detail, and `p` goes to that category, or stays with `All`. The board keeps the name of the category that it showed last in the file `proj/category` under your cache folder (`~/Library/Caches` on macOS), for the next board and for the commands.
- **All categories (`All`):** Each column has the cards of every category, those of each together under a blue heading with its name (cyan in a terminal with 16 colors), in the order of the line and each in the order that it has by itself. An empty line is above each heading but the first. In a column that scrolls, the heading stays on top with the count of the cards above it (`career   3 above`). A card stays in its category there: `H` `L` move it to another column, `J` `K` order it among the cards of its own category, and the footer says why it stops where those of another begin. Only `m` takes it to another category. The footer and the messages name a project with its category, as in `career/P-004`, since several can have one number. A category that is itself named `All` reads `All/`.
- **Starting a project fresh (`R`):** The fresh session reads the project's checkpoint first. Where the project has a session and no checkpoint, the footer asks first (`No checkpoint: the new session will know nothing of this one. Start fresh anyway?`): `enter` starts it, and `esc` leaves everything as it is. Any other key leaves it too, and then does what it always does. Once it has started, the footer has the command that goes back to the session before it (`proj record "P-026" --session ID`), on a line of its own to copy, until your next key on the board. The new tab has it too. After that command, `enter` on the project resumes the old session.
- **Moving a project to a category (`m`), and making one inactive (`x`):** Both ask in the footer first: `enter` does it, and `esc` leaves the project where it is. Any other key leaves it too, and then does what it always does. After `m`, another `m` names the next category. The question says when the project's session is open (`Its session is open: close it first.`), since a session that stays open can make the old folder again; `enter` moves the project all the same. The project takes the next free number there, and with `All` up its card stays selected, under the new category. A project in no category is not moved: drag its folder into one, which keeps its number. `x` moves the folder to the `x_inActive/` of its category, with its number, and there is no key that takes it back. A project that is a link to a folder somewhere else is not made inactive, and `m` names only the categories from which the link would still lead to that folder. Where there is none, both say so in place of asking: move it by hand. In a workspace without categories `f`, `m` and `x` do nothing, and where one category has every project, `f` does nothing and `m` says that there is no other.
- **Columns, header, and footer:** One column at each side of the terminal stays empty, so that nothing with a background touches the border of the pane. The first row has the upper half of the pills, and the last one the keys. The table of the usage limits starts on the second row, beside the names, where that leaves an empty row under it, and else on the first row. One or two limits leave one, and more do not; nor do two on the projects of a workspace without a line of categories. The header has the two views on one line, which is the same in both: `SESSIONS 25   ! 5   + 5   * 8   o 7   │   PROJECTS 31   ! 3   + 2   * 4   o 3`. The line over the footer says what the marks mean (`! needs you  + unread  * working  o idle`), and so does `?`. Over the footer, the one of the selected session is on the blue ground too, with a column of it at each side. On the projects that is the one of the selected card, and none is while its session is closed. It has the color of its group there, or that of the text in a terminal that has 16 colors or does not report its background, where the group's would not read on blue. A count of nothing is dim. A session that has no report is in the count of `SESSIONS` alone, and its project in that of `PROJECTS`. The view that is up is lit, and so is one of its counts. On the sessions list that is the group of the selected session: a click on a count selects the first session of its group, and hides nothing. On the projects it is the filter that is on, which the footer names in words, with how many projects of the category that is up it lets through, as in `only ! needs you 1 in craft (tab)`. `PROJECTS` lit alone means no filter, and a click on it while it is up takes the filter off. A click on a count of the other view goes to that view, and to that group or filter there. From the sessions list, a count of the projects also puts up `All`, so that you see as many as it says; on the projects a click and `tab` stay in the category. What is lit is on a blue pill of three lines, and a click on any of the three counts. Two pills never touch. The names have two empty columns on each side for a pill where everything that the header can say fits so, the limits with their bars and forecasts too, and one in a narrower terminal: all of them alike, in both views and for every provider. Each count keeps room for a second digit. So from 120 columns on neither the other view, another provider nor a count under 100 moves the name of a view. Empty columns collapse, and an empty `Unsorted` goes away whole; columns with open sessions widen; clickable `<` and `>` indicators appear when columns overflow. A line that is too narrow for all of it gives up the category first, where it has one, then the room for second digits, then the counts of the view that is not up, then that view, and last the name of the one that is up, whose own counts stay. All but that last one also go where the usage limits would not fit in their shortest form, so the limits are there from 92 columns on, whichever provider is up. The footer shows the selected card over the key hints, or the selected session where the list has no detail beside it. The hints to select, `enter`, `R`, `/` and `n` come first, in the same place in both views, and those for `tab`, `p`, `u`, `q` and `?` are at the right edge of the board. `u` is there only while there is another provider to go to. On the projects `f` is there only with two or more categories, and `tab` only while a project of the category that is up has an open session, or a filter is on. A board too narrow for all of them leaves some out, `q` last of all and `?` just before it, and their keys still work. A click or tap on a hint presses its key (`enter`, `R`, `/`, `n`, `c`, `f`, `m`, `x`, `tab`, `p`, `u`, `q`, `?`, and those that a search or a question names, such as `esc`); only the hint's own text counts, not the gap beside it, and the hints that name several keys (`hjkl gG`, `jk gG`, `HJKL` or `HL`) take none. A terminal under 24 rows has no room for the header: the line of the views stays at the top by itself, with what is lit on a pill of one line that has round ends in Rex and square ones elsewhere. On the projects it has the categories at its right end, as far as they fit, or else the name of the one that is up. Under 10 rows that line goes too and the footer of the projects names the category as well. The board looks at Rex, the workspace, and the session transcripts every few seconds, and marks its own Rex tab as blocked (with count) while any session needs you, or idle otherwise.

</details>

### Keys and mouse

| Input                                | On the sessions list                                                                                                                                                                                                                                         | On the projects                                                                                         |
| ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------- |
| `p`                                  | Show the projects                                                                                                                                                                                                                                            | Show the sessions list                                                                                  |
| `j` `k` / `up` `down`                | Select session                                                                                                                                                                                                                                               | Select card                                                                                             |
| `g` `G` / `home` `end`               | Jump to first or last session                                                                                                                                                                                                                                | Jump to first or last card in column                                                                    |
| `h` `l` / `left` `right`             |                                                                                                                                                                                                                                                              | Select column                                                                                           |
| `H` `L` / `shift+left` `shift+right` |                                                                                                                                                                                                                                                              | Move project across columns (writes `status` immediately, and `finished` into and out of `Done`)        |
| `J` `K` / `shift+down` `shift+up`    | Scroll the last message in the detail                                                                                                                                                                                                                        | Reorder project within `Unsorted` or `Backlog` (writes `rank` immediately)                              |
| `enter`                              | Open or switch to session (`proj open`)                                                                                                                                                                                                                      | The same                                                                                                |
| `R`                                  | Start the project fresh (`proj open --fresh`, projects only), once you say yes where it has a session and no checkpoint                                                                                                                                      | The same                                                                                                |
| `P`                                  | Make a project from a session of no project: type its title, `enter` makes it, `esc` leaves it                                                                                                                                                               |                                                                                                         |
| `/`                                  | Search the sessions by tab, name, number, or text; `enter` opens, `up` `down` move, `esc` selects                                                                                                                                                            | Search the cards of the category that is up in the same way, by an open session's text too              |
| `n`                                  | Go to the next session that needs you (`asks`, `commit ready`, `failed`), around the list                                                                                                                                                                    | Show the sessions list, on its first session that needs you                                             |
| `w`                                  | Name the idle workers in the detail too, or no longer                                                                                                                                                                                                        |                                                                                                         |
| `y`                                  | Copy the whole last message                                                                                                                                                                                                                                  |                                                                                                         |
| `c`                                  | Clear the selected `asks` or `commit ready` session to `idle` until it says something new; again undoes it. Mark an unread one as read, and an idle one as unread                                                                                            | The same, for the selected card                                                                         |
| `tab` / `shift+tab`                  | Go to the next or previous group                                                                                                                                                                                                                             | Next or previous filter that is not empty here: needs you, working, unread, idle, or none               |
| `f` / `F`                            |                                                                                                                                                                                                                                                              | Show the next or previous category, or all of them at once                                              |
| `m`                                  |                                                                                                                                                                                                                                                              | Move project to another category, after asking (its number becomes the next free one there)             |
| `x`                                  |                                                                                                                                                                                                                                                              | Make project inactive, after asking (moves it to the `x_inActive` of its category)                      |
| `u`                                  | Show the usage limits of the next provider, where there are several                                                                                                                                                                                          | The same                                                                                                |
| `?`                                  | Show what every key does; `esc`, `q` or `?` closes that, `j` `k` or the wheel scroll it                                                                                                                                                                      | The same                                                                                                |
| `esc`                                | On a floating board, hide it; the key that opened it brings it back. In a tab, nothing                                                                                                                                                                          | The same                                                                                                |
| `q` / `ctrl+c`                       | Quit; in a search only `ctrl+c` does                                                                                                                                                                                                                         | The same                                                                                                |
| Click / Drag / Wheel                 | Select a session; click it again to open it (a drag never does); click a button of its detail, the count of its workers, a count in the header or a `more` line; drag over the detail to copy text; wheel over the list to scroll it, over the detail to scroll the last message | Select/open cards, click the selected card's button, `more below`, a category or a filter; drag over a card to copy text; scroll |

In either view, a click on a view's name in the header shows that view, and a click on a key hint in the footer presses its key. In a search, letters are part of what you look for, `?` too, and `backspace` takes the last one off. Pasted text goes in too. After a search that found nothing, `esc` selects what was selected before it.

### Rex keybinding and auto-resume

You can bind a shortcut like `cmd+b` to toggle a floating board (`proj board --float`), which is one for all your Rex sessions and comes up over the tab you are in, and automatically restore boards started with plain `proj board` (no flags) after a Rex server restart, both via Rex's `init.lua`. `esc` on the floating board hides it too, and the shortcut brings it back ([what it opens on](#sessions)).

<details>
<summary>Rex init.lua configuration snippets</summary>

Because the Rex server uses its own `PATH`, pass the directories from `which proj rex` explicitly, then verify with `rex config check` and apply with `rex config reload`:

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

-- Restore boards started with plain "proj board" after a Rex server restart:
rex.set("resume.trust.proj", { command = { "proj", "board" }, detect = true })
```

</details>

### Alerts

Set `--notify` or `PROJ_NOTIFY` (in your shell or inside `env` in the `init.lua` action above) to run a command whenever a session in Rex starts to need you: it asks something, has a commit ready, or failed. For example, with [ntfy](https://ntfy.sh):

```sh
export PROJ_NOTIFY='curl -fsS -H "Title: $PROJ_NOTIFY_NAME" -d "$PROJ_NOTIFY_STATE: $PROJ_NOTIFY_TEXT" https://ntfy.sh/YOUR-TOPIC'
```

<details>
<summary>Alert environment variables, deduplication, and retries</summary>

- **Environment variables:**
  - `PROJ_NOTIFY_NAME` — project or session name
  - `PROJ_NOTIFY_STATE` — `needs you` (for a session whose badge says `asks`), `commit ready`, or `failed`
  - `PROJ_NOTIFY_TEXT` — prompt/approval request or proposed commit title (a line of the message, if the command gives no title)
  - `PROJ_NOTIFY_COUNT` — how many sessions need you now, this one included
- **Firing & deduplication:** Fires only on new transitions (not for sessions already waiting when the board starts). A session that has a commit ready and also asks something fires for the commit, and for the question once the commit is made, but not when `c` clears the commit. A session whose tab is in front in a Rex app fires nothing, since you are looking at it; if you leave that tab while it still waits, it fires then. A question in the last message or a commit of a session that is open in two tabs fires once, and not while either tab is in front. "In front" is what the Rex server reports as the active tab of a session with an app attached, which can differ from what is on your screen, and it stays true while you are away from the computer with that tab up. Requires at least one running board (shown or hidden); if multiple boards are running, only one fires the command.
- **Timeouts & backoff:** Commands failing or running longer than 20 seconds show an error on the board and retry with exponential backoff (10s initially, doubling each attempt, up to 8 attempts in all) while the session still needs you.
- **ntfy privacy note:** Anyone who knows an ntfy topic name can read messages sent to it, so pick an unguessable topic string.

</details>

### Usage limits

In Rex, a small table in the top-right corner of both views shows how much you have used of what a provider lets you use. That is Claude, and also Codex and Amp when their commands (`codex`, `amp`) are on your `PATH`:

| Provider   | What it reports                                                                                                              |
| ---------- | ---------------------------------------------------------------------------------------------------------------------------- |
| **Claude** | Your 5-hour window, the weekly limit of all models, and any weekly cap of a single model (such as Fable)                     |
| **Codex**  | Each limit of your plan, named by the length of its window (such as `30d`), and the credits you have left                    |
| **Amp**    | The individual credit you have left, in words (`$17.46 of credit left`)                                                      |

With two or more, `u` goes from one to the next, and the table has the name of the one that is up at its right end, with its place under it (`Codex`, `2/3`), in one column for every provider. The board opens on the one that you went to last. A provider takes part once the board has figures from it.

- `5h  ━━━───── 38%  ~94% by 4:12 PM` means 38% is used (the heavy part of the bar) and ~94% is projected by the reset at 4:12 PM at your current pace. Without a forecast it says `resets 4:12 PM`.
- **Colors:** Plain when on pace to last; yellow at 80%+ projected; red at 90%+ used or when projected to run out early (e.g., `60%  runs out Sun 12 PM`).
- **At most four lines:** Of more limits, the red ones come first and then the yellow ones, the last ones are left out, and `+2 more` at the right end of the table counts them. The credits count as the last.

<details>
<summary>Terminal size thresholds, what the board asks each provider, and status line fallback</summary>

- **Forecasting & responsive sizing:** A reset that is more than a week away is a date (`resets Jan 12`), and a limit whose reset is not known has no forecast. No forecast is shown during the first 10% of a window either, and the forecast is muted while on pace to last. Where the table has no room beside the views and their counts, its bars go first, then what is to come of the limits on pace to last, and then every line but one, with the rest counted under it; fewer than 92 columns hide usage completely, and `u` does nothing there; fewer than 24 lines leave one line of the header, without usage, and fewer than 10 leave none, where the footer alone names the active filter.
- **Claude, in the background:** Reads Claude Code's cached limits from `~/.claude.json`. When older than 5 minutes, one of the open boards runs `claude -p /usage` in the background for all of them (consuming no plan quota and leaving no transcript). If that fails (e.g., signed out) and data is over 10 minutes old, the age stands left of the table, on its first line, with the reason before it when there is one and the line has room for both (`signed out, 3h ago`). Where the names leave no room for the two, the table starts on the first row. `proj` keeps the reason and the time of the failure, and no figures, in `proj/claude.json` under your cache folder, so that the other boards do not ask again before the 5 minutes are over.
- **Codex and Amp, in the background:** While a board is open in Rex, one of the open boards runs `codex app-server` and `amp usage` every 5 minutes for all of them. Neither starts a conversation, and `proj` reads no token of either: each command uses the sign-in that it has. **Asking Codex makes it update files of its own in `~/.codex`,** such as its databases and its list of models. `proj` keeps the figures, and no account or email, in `proj/codex.json` and `proj/amp.json` under your cache folder (`~/Library/Caches` on macOS).
- **When a provider stops answering:** The last figures of Codex and Amp stay for a day, and those of Claude until every limit has been reset, with their age from 10 minutes on and the reason before it (`signed out, 3h ago`). After that, a board that had figures from the provider reads `limits not known` in their place, with the reason when there is one (`limits not known: signed out`), and a board that you open then leaves Codex or Amp out. A provider that is the only one has no name beside its limits.
- **Status line fallback:** Because `~/.claude.json` is internal to Claude Code, when its values are missing or over 10 minutes old, the board falls back to 5-hour and weekly limits saved by your Claude Code [status line command](https://code.claude.com/docs/en/statusline) at `${CLAUDE_CONFIG_DIR:-$HOME/.claude}/state/rate-limits.json`.

In a status line script (using `jq`, with stdin read into `$json`), stamp the file with the transcript's mtime so idle sessions don't overwrite newer limits:

```sh
limits=$(printf '%s\n' "$json" | jq -c '.rate_limits // empty')
transcript=$(printf '%s\n' "$json" | jq -r '.transcript_path // empty')
saved="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/state/rate-limits.json"
if [ -n "$limits" ] && [ -f "$transcript" ] && ! [ "$saved" -nt "$transcript" ]; then
  mkdir -p "${saved%/*}" && printf '%s\n' "$limits" >"$saved.$$" &&
    touch -r "$transcript" "$saved.$$" && mv -f "$saved.$$" "$saved"
fi
```

</details>

## Frontmatter

`proj` stores project state in `<project>/README.md` YAML frontmatter, modifying only its own properties and leaving the rest of the file untouched:

| Property          | Meaning                                                                                                         |
| ----------------- | --------------------------------------------------------------------------------------------------------------- |
| `status`          | `backlog`, `active`, `waiting`, or `done` (`proj record` sets `active` if unset).                               |
| `rank`            | Order within `Unsorted` and `Backlog`, highest first (falls back to project number).                            |
| `claude_session`  | Session ID resumed by `proj open`.                                                                              |
| `claude_cwd`      | Directory where that session was started.                                                                       |
| `claude_previous` | Prior session ID; `proj open` falls back to it if the current session has no transcript.                        |
| `checkpoint`      | Relative folder whose `README.md` a fresh session reads first (defaults to `.` if text exists below frontmatter). |
| `finished`        | When the project was moved to `done`: set by that move, blanked when it leaves. A day by hand is read too.      |

<details>
<summary>What a write keeps, legacy session fallback, and transcript cleanup</summary>

- A value can be plain or in quotes of either kind. A comment after it stays when `proj` changes the value (`status: active # by hand` becomes `status: done # by hand`), and so does a byte order mark at the start of the file. `proj` reads the first line of a property that is there twice, and writes both.
- A `README.md` that starts with `---` and has no closing `---` counts as text: `proj` puts its properties in a block of their own above it.
- If `claude_session` is absent, `proj` falls back to the last dated entry under `## Sessions` in `README.md`.
- Claude Code deletes old transcripts automatically (after 30 days, unless you [keep them longer](#requirements)). If a session's transcript is gone, it cannot be resumed; `proj open` starts a fresh session (which reads the checkpoint first if there is one) and notes this above the session.

</details>

## Contributing

- **[GLOSSARY.md](GLOSSARY.md)** has the one word for each thing, in the code, on the screen and in the documents.
- **[docs/areas.md](docs/areas.md)** maps the code: which files belong to which area, and where two areas meet.
- **[docs/rex.md](docs/rex.md)** says how `proj` and `rex` behave together, for a change to anything that calls `rex` and for running either in a test.
- **[docs/releasing.md](docs/releasing.md)** says what a change leaves for the changelog and this file, and how a release is cut.
