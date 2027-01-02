---
title: Commands
weight: 4
description: What each command is for, and how to say which project you mean.
---

You run `proj` in a shell. `/proj`, with the slash, is the [skill](skill.md), which you type in a session.

This page has what each command is for. For its options and examples, add `--help`, as in `proj list --help`. To use them in a script, see [Scripting](scripting.md).

## Projects

| Command                      | What it does                                                         |
| ---------------------------- | -------------------------------------------------------------------- |
| `proj new TITLE`             | Makes a project. `--open` starts its first session too.              |
| `proj open [PROJECT]`        | Goes to the project's session, or resumes or starts it.              |
| `proj open PROJECT --fresh`  | Starts a fresh session, which reads the checkpoint first.            |
| `proj list`                  | Lists all your projects with their status.                           |
| `proj list 21 nvim`          | Lists only the projects that match. See [below](#how-to-say-which-project-you-mean). |
| `proj list --category work`  | Lists only the projects in one category.                             |
| `proj list --active`         | Leaves out the inactive projects.                                    |
| `proj list --inactive`       | Lists only the inactive projects.                                    |
| `proj move PROJECT CATEGORY` | Moves a project to another category.                                 |
| `proj activate PROJECT`      | Makes an inactive project active again. It keeps its number.         |
| `proj categories`            | Lists your categories, with how many projects each has.              |

You can combine the filters of `proj list`. Ex: `proj list --category work --active`. To get only the folders, for a script, add `--paths`.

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
| Nothing, in `proj open`  | You pick from a list of your active projects       |

If several match, you pick one.

With categories, a number or title words mean the category that the board showed last, and the projects in no category. If the board showed `All`, they mean every category.

<details>
<summary>More on how names match</summary>

- **When another category matches too,** the command uses the project it found in this category, and prints the names of the other projects. Ex: `note: work/P-026 parser matches too`.
- **When only another category has a match,** the error names it. If you mistype a category, the error lists your categories.
- **`work/26` is a path** when something is there by that path.
- **Accents** match however your disk spells them.

</details>

## When the session is already open

You run `proj open 26`, but you forgot that its session is still open in another window. `proj` never starts the same session twice. If the session is in a Rex tab and you're in Rex too, `proj` goes to that tab. If not, `proj` stops and tells you which process has the session.
