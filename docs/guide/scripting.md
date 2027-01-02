---
title: Scripting
weight: 4
description: Use proj in your own scripts.
---

These all work in zsh, bash and fish.

## Get the folders of your projects

`proj list --paths` prints one folder on each line, and nothing else:

```sh
proj list --paths
proj list --paths --active
proj list --paths --category work
```

The names have spaces in them. To pass the folders on to another command, like `du -sh`:

```sh
proj list --paths | tr '\n' '\0' | xargs -0 du -sh
```

## Ask all your projects one question

Every checkpoint has the same files with the same headings. So a script can find the same thing in all your projects:

| Your question                          | File                            | Look for                   |
| -------------------------------------- | ------------------------------- | -------------------------- |
| Did I already try this?                | `01-decisions-and-dead-ends.md` | `## Dead Ends`             |
| What did I decide?                     | `01-decisions-and-dead-ends.md` | `## Settled Decisions`     |
| What's next, in everything I work on?  | `README.md`                     | `## Do Next`               |
| What did nobody check?                 | `02-working-state.md`           | `UNTESTED` and `ASSUMED`   |
| Which questions are still open?        | `03-next-steps.md`              | `## Open Questions`        |
| What did I finish this month?          | `README.md`                     | `finished:`, at the top    |

You can add [properties of your own](files.md#the-properties-of-a-project) too. Ex: `due: 2027-01-15`.

The files are in the project's folder, or in a subfolder named `checkpoint` if the folder has files of yours. A small checkpoint is only a `README.md`.

## Go to a project's folder

```sh
cd "$(proj list --paths work/26)"
```

If you have categories, always name the category too, as in `work/26`. Without it, `proj` finds only projects in the category that the board showed last.

This works only if one project matches. For the ways to name a project, see [How to say which project you mean](commands.md#how-to-say-which-project-you-mean).

## Start from your own template

You start every project with the same plan. `proj new` prints the folder it made, so you can copy the plan into it:

```sh
cp ~/templates/plan.md "$(proj new Trip to Lisbon)/"
```

## Make a project for each open issue

You have ten open issues on GitHub, and you want a project for each one. In the repository, run:

```sh
gh issue list --json title --jq '.[].title' \
  | tr '\n' '\0' | xargs -0 -n1 proj new --category work --
```

`proj new` always makes projects in your [workspace](workspace.md), never in the folder you're in. Nothing is added to the repository.

An issue with a `/` in its title is skipped, with an error. [`gh`](https://cli.github.com) lists 30 issues unless you add `--limit`.

If you have categories, `proj new` asks which one to use. A script can't answer that, so name the category with `--category`. If you have none, leave that out.

## Show a long job on the board

A session starts a script that runs for an hour. To see on the board that the script is still running, put `proj worker run` in front of it:

```sh
proj worker run --title 'nightly build' -- ./build.sh
```

For more context, see [Workers](workers.md).
