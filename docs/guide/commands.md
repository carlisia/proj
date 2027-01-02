---
title: Commands
weight: 4
description: Every proj command.
---

You run `proj` in a shell. `/proj`, with the slash, is the [skill](skill.md), which you type in a session.

For the options of a command, add `--help` to it, as in `proj new --help`.

## Projects

| Command                      | What it does                                                         |
| ---------------------------- | -------------------------------------------------------------------- |
| `proj new TITLE`             | Makes a project. `--open` starts its first session too.              |
| `proj open [PROJECT]`        | Goes to the project's session, or resumes or starts it.              |
| `proj open PROJECT --fresh`  | Starts a fresh session, which reads the checkpoint first.            |
| `proj list [PROJECT]`        | Lists your projects with their status.                               |
| `proj move PROJECT CATEGORY` | Moves a project to another category.                                 |
| `proj activate PROJECT`      | Makes an inactive project active again. It keeps its number.         |
| `proj categories`            | Lists your categories, with how many projects each has.              |

## Board, sessions and workers

| Command                      | What it does                                                         |
| ---------------------------- | -------------------------------------------------------------------- |
| `proj board`                 | Opens the board.                                                     |
| `proj record [PROJECT]`      | Links the session you're in to a project.                            |
| `proj record PATH`           | The same, and sets where the project's checkpoint is.                |
| `proj checkpoint begin PATH` | Used by the `/proj` skill, before it rewrites a checkpoint.          |
| `proj worker`                | Shows a worker that the agent didn't start. See [Workers](workers.md). |

## rex-proj itself

| Command          | What it does                                                                  |
| ---------------- | ----------------------------------------------------------------------------- |
| `proj skill`     | Installs, checks, shows or uninstalls the [`/proj` skill](skill.md).          |
| `proj update`    | Installs the latest release. See [Update](install.md#update).                 |
| `proj uninstall` | Uninstalls rex-proj, once you say yes. See [Uninstall](install.md#uninstall). |

## How to say which project you mean

Where a command takes `PROJECT`, you can write any of these:

| You write                | It means                                           |
| ------------------------ | -------------------------------------------------- |
| `26`                     | The project with that number                       |
| `21 nvim`                | Words from its title                               |
| `work/26`                | Number 26 in the category `work`                   |
| `"work/P-026 Gaps skill"` | That project and no other, by its whole name      |
| A path                   | The project folder at that path, or around it      |
| Nothing                  | You pick from a list of your active projects       |

If several match, you pick one.

With categories, a number or title words mean the category that the board showed last, and the projects in no category. If the board showed `All`, they mean every category.

<details>
<summary>More on how names match</summary>

- **When another category matches too,** the command uses the project it found in this category, and prints the names of the other projects. Ex: `note: work/P-026 parser matches too`.
- **When only another category has a match,** the error names it. If you mistype a category, the error lists your categories.
- **`work/26` is a path** when something is there by that path.
- **Accents** match however your disk spells them.
- **An empty name** is refused.

</details>

## proj new

```sh
proj new Website newsletter
```

It prints the path of the new folder. Put quotes around the title only when it has characters that your shell reads in its own way, such as `&`.

With categories, it asks which one to use. In a script or a session there's nobody to ask, so name it: `proj new Newsletter --category work`, or `-c work`.

It's fine to run it twice at the same moment. Each project gets its own number.

## proj open

It does the first of these that fits:

1. The session is open in Rex: it goes to that tab.
2. The session is closed: it resumes it.
3. There's no session to resume: it starts one.

With `--fresh`, it always starts a new conversation, and tells you how to go back to the old conversation.

When the agent exits without an error, its Rex tab closes. After an error, the tab stays open, so that you can read the error. Under it, you have a shell.

<details>
<summary>When the session already runs somewhere else</summary>

`proj` never starts a session twice. Before it resumes a session that has no tab in Rex, it reads the records that Claude Code keeps of its own processes (`sessions/<pid>.json` in `~/.claude`, or in the folder that `CLAUDE_CONFIG_DIR` names). If a process is still running that session:

- **It's in the background of a Rex tab:** `proj` goes to that tab, and tells you how to go back to the process (`fg`) or end it (`kill` and its number).
- **It's in a terminal outside Rex:** `proj` stops, and names the process, its folder and how to get to it.
- **It has no terminal,** because an editor or an app started it: `proj` tells you to end it in that app, or with `kill`.
- **Rex didn't respond:** `proj` tells you that the session may be open in one of your tabs.

If you run `proj open` again while the tab is still starting, it goes to that tab. If Rex hasn't named that tab yet, `proj open` refuses to start the session again for 15 seconds, or longer if Rex needs longer to make the tab.

</details>

## proj list

| Option             | What it lists                                              |
| ------------------ | ---------------------------------------------------------- |
| `--category work`  | One category. `work/` does the same.                       |
| `--active`         | Projects on the board                                      |
| `--inactive`       | Inactive projects alone                                    |
| `--paths`          | Folders alone, one on each line, for use in a script       |

Ex: how much disk space each project takes:

```sh
proj list --paths | tr '\n' '\0' | xargs -0 du -sh
```

<details>
<summary>What the list says, and when it ends in an error</summary>

- **`STATUS` is `-`** for a project without a status, or whose `README.md` can't be read or has a git conflict. A note under the list names those. It's `inactive` for an inactive project.
- **With `PROJECT`,** it lists what `proj open` would find, and under `IN ANOTHER CATEGORY` what matches elsewhere. With `--paths`, that part is a note on standard error.
- **Without `PROJECT`,** it lists every category, whatever the board showed last.
- **When nothing matches,** it ends in an error. Having no projects yet is not an error.

</details>

## proj move

```sh
proj move 26 work
```

**This renames the project's folder on your disk,** and gives the project the next free number in the new category. Two things to know first:

- **Close the project's session.** If the session is still open, it keeps using the old folder, and can create that folder again by writing there. In Rex, the command tells you when one is open, but moves the project all the same.
- **Links break.** A link in your notes that spells out the old folder doesn't find the new one.

The title, the status, the session and the checkpoint stay. An inactive project stays inactive.

<details>
<summary>Projects that can't be moved</summary>

- **A project in no category:** move its folder into one yourself. It keeps its number that way.
- **A project that is a link to a folder somewhere else,** when the link wouldn't work from its new place: move it yourself.

</details>

## proj categories

| Column     | What it has                                                                 |
| ---------- | --------------------------------------------------------------------------- |
| `PROJECTS` | How many are on the board                                                   |
| `INACTIVE` | How many are inactive                                                       |
| `SEEN`     | `last` for the category the board showed last, and `-` for the others        |

If the board showed `All`, every line says `last`. Projects beside your categories are counted as `in no category`.

## proj record

```sh
proj record 26
```

Run it in a session to link that session to the project. `proj record 26 --session none` takes the link away.

With a path, as in `proj record PATH`, it also sets the project's checkpoint to that folder, which needs a `README.md`. It then names anything that the last rewrite of the checkpoint lost. The [`/proj` skill](skill.md#what-a-rewrite-keeps) does this for you.

## proj board

| Option            | What it does                                                                    |
| ----------------- | ------------------------------------------------------------------------------- |
| `--float`, `-f`   | Shows or hides one [floating board](board/floating.md) for all of Rex.          |
| `--once`          | Closes the board when you open something from it. You see its last message in the shell. |
| `--notify`        | Runs a command when a session needs you. See [Alerts](alerts.md).                |
