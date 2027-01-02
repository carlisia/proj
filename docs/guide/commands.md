---
title: Commands
weight: 4
description: What each command is for, and how to say which project you mean.
---

You run `proj` in a shell. `/rex-proj-checkpoint`, with the slash, is the [skill](skill.md), which you type in a session.

This page has what each command is for. For its options and examples, add `--help`, as in `proj list --help`. To use them in a script, see [Scripting](scripting.md).

## Projects

| Command                      | What it does                                                         |
| ---------------------------- | -------------------------------------------------------------------- |
| `proj new TITLE`             | Makes a project. `--open` starts its first session too.              |
| `proj new --reuse TITLE`     | The same, unless the category has a project with that title.         |
| `proj open [PROJECT]`        | Goes to the project's session, or resumes or starts it.              |
| `proj open PROJECT --fresh`  | Starts a fresh session, which reads the checkpoint first.            |
| `proj list`                  | Lists all your projects with their status.                           |
| `proj list 21 nvim`          | Lists only the projects that match. See [below](#how-to-say-which-project-you-mean). |
| `proj list --category work`  | Lists only the projects in one category, or in several: `work,research`. |
| `proj list --status active`  | Lists only the projects in one column of the board, or in several.   |
| `proj list --no-archived`    | Leaves out the archived projects.                                    |
| `proj list --archived`       | Lists only the archived projects.                                    |
| `proj move PROJECT CATEGORY` | Moves a project to another category.                                 |
| `proj archive PROJECT`       | Archives a project, which takes it off the board.                    |
| `proj unarchive PROJECT`     | Brings an archived project back. It keeps its number.                |
| `proj categories`            | Lists your categories, with how many projects each has.              |

You can combine the filters of `proj list`. Ex: `proj list --category work --status active,waiting`. To get only the folders, for a script, add `--paths`.

If the category already has a project named `nvim`, `proj new nvim` names the new one `nvim 2`, and tells you.

To move, archive or unarchive every project that matches, add `--all`. Ex: `proj archive --all kiln`. If one can't be moved, `proj` names it and goes on with the others.

## Board, sessions and workers

| Command                      | What it does                                                         |
| ---------------------------- | -------------------------------------------------------------------- |
| `proj board`                 | Opens the board.                                                     |
| `proj record [PROJECT]`      | Links the session you're in to a project.                            |
| `proj record PATH`           | The same, and sets where the project's checkpoint is.                |
| `proj worker`                | Shows a worker that the agent didn't start. See [Workers](workers.md). |

## rex-proj itself

| Command          | What it does                                                                  |
| ---------------- | ----------------------------------------------------------------------------- |
| `proj skill`     | Installs, checks, shows or uninstalls the [`/rex-proj-checkpoint` skill](skill.md).          |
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
| A path                   | The project folder at that path, or around it. It has to be [in your workspace](workspace.md#the-project-folder-and-the-session-directory) |
| Nothing, in `proj open`  | You pick from a list of the projects that aren't archived |

If several match, you pick one. The ones in the category that the board showed last are at the top.

A script can't pick. There, the command stops and lists the projects that match, and you add the category, as in `work/26`.

<details>
<summary>More on how names match</summary>

- **If you mistype a category,** the error lists your categories.
- **`proj archive` looks first at the projects that aren't archived,** and `proj unarchive` at the archived ones. If every match is already where you want it, nothing changes, and `proj` says so. Ex: `work/P-021 nvim is archived already`.
- **`work/26` is a path** only if that path is there, in your workspace.
- **Accents** match however your disk spells them.

</details>

## When the session is already open

You run `proj open 26`, but you forgot that its session is still open in another window. `proj` never starts the same session twice. If the session is in a Rex tab and you're in Rex too, `proj` goes to that tab. If not, `proj` stops and tells you which process has the session.
