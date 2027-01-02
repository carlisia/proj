---
title: The checkpoint skill
weight: 9
description: Save a checkpoint, so that a fresh session can go on.
---

`proj record` links a session to a project. The optional [`/rex-proj-checkpoint` skill](https://github.com/carlisia/rex-proj/blob/main/skills/rex-proj-checkpoint/SKILL.md) also has the session write a **checkpoint** first, so that `proj open --fresh` can continue the work in a fresh session. It goes in the project's folder, as five files:

| File                            | What it has                                                                                              |
| ------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `README.md`                     | Why the work started, its status, what to do next, your instructions, and the sessions that worked on it |
| `01-decisions-and-dead-ends.md` | What was settled and why, and what was tried and ruled out                                               |
| `02-working-state.md`           | How things stand, each item marked as verified, untested or assumed                                      |
| `03-next-steps.md`              | The steps that remain, the open questions, and a prompt for a fresh session                              |
| `log.md`                        | What got done, day by day                                                                                |

An `artifacts/` folder has the scripts and drafts that exist in the chat alone, if there are any. In a folder that holds other files and no checkpoint, it goes into a subfolder named `checkpoint`, and `log.md` stays in the project's folder.

## Install the skill

The skill runs the `proj` command, so [install rex-proj](install.md) and set `REXPROJ` first. Then install the skill for all your sessions:

```sh
proj skill setup
```

## Use it

Then type it in the session you want to keep:

| Input                                     | What the session does                                                                |
| ----------------------------------------- | ------------------------------------------------------------------------------------ |
| `/rex-proj-checkpoint`                    | Uses the project that covers this work, or creates one                               |
| `/rex-proj-checkpoint 26`                 | Uses project 26; title words and paths work too                                      |
| `/rex-proj-checkpoint work/26`            | Uses project 26 of the category `work`                                               |
| `/rex-proj-checkpoint work/`              | Uses the project in `work` that covers this work, or creates one there               |
| `/rex-proj-checkpoint side projects/nvim` | Uses the project in `side projects` with `nvim` in its title, without quotes         |
| `/rex-proj-checkpoint 26 the parser bug`  | The same as `/rex-proj-checkpoint 26`, with the checkpoint focused on the parser bug |
| `/rex-proj-checkpoint 26 minimal`         | The same, with `README.md` and `log.md` alone                                        |

If it isn't clear which project you mean, the session asks before it writes anything. A category that does not exist makes no folder: the session names the ones there are and asks. Running it again updates the checkpoint and keeps the sections you added to it. Work that has nothing to do with the checkpoint that a project has gets a project of its own, unless you say that it belongs in that one. A `README.md` with your own notes stays as it is, apart from the frontmatter that `proj record` writes: the checkpoint goes to a subfolder named `checkpoint`, and the next one updates it there. A subfolder named for a time, as earlier versions made it, keeps working. A checkpoint is known by its section Sessions, which lists session IDs: each line has the date, what got done that day and the whole ID. In Rex, the session's tab takes the name of the project's folder. It only runs when you type it, or answer `s` when the board asks about closing its tab. When the folder that `REXPROJ` names is not there, it stops and says so.

## Keep it up to date

The skill is built into the program, and a new version can bring a new skill. `proj update` installs that too, and keeps the text that you had in a file beside it if it may have changes of yours. After an update by other means, such as `go install`, run `proj skill setup` again, which keeps such a text in the same way. `proj skill status` says whether yours is `current`. A symbolic link in its place is never replaced: remove it by hand first. `proj skill uninstall` takes the skill away with any changes that you made to it.

## Read it first

To read the skill before you install it, run `proj skill show`. Its section "What this skill does on your computer" lists every command that it runs, what it reads, where it writes and what it never does. The skill gives itself no permissions, so the agent asks you before a command whenever your settings say so.

The skill is in no plugin marketplace, because it is part of the program: `proj skill setup` installs the one that matches the rex-proj you have. A marketplace would serve the skill from this repository, apart from the program, and the two could then disagree.

## What a rewrite keeps

A rewrite keeps every **entry**: each list item of `01-decisions-and-dead-ends.md`, and each of your standing instructions, which are the list items under `## Standing Instructions` in the checkpoint's `README.md`. One that no longer holds moves to Dead Ends with what replaced it, and a standing instruction that you withdrew moves to Settled Decisions; only you take one out, by hand. The program checks that: before the rewrite the skill runs `proj checkpoint begin PATH`, which keeps a copy of the entries, and after it `proj record PATH` names each entry that no file of the folder has any more, in full, with the file and the heading that it stood under, and again at each `proj record` until it is back or the next checkpoint begins. The next `proj checkpoint begin` in that folder names those that are still not back once more. It watches a standing instruction only as a list item under `## Standing Instructions`, and says so when a `README.md` gave no entry. An entry counts as still there when one list item, paragraph or table row has 70 in a hundred of its words, or two of them together 95. So one that was reworded, moved or split in two is not named, and neither is one whose words stayed while its meaning changed. The copies are in `proj/checkpoints` under your cache folder (`~/Library/Caches` on macOS), one file for each folder with a checkpoint, readable by you alone, and nothing of them is written among your projects. A second `proj checkpoint begin` before the `proj record` keeps the first copy, and says which session began it and when. A folder that is renamed or moved to another category in between has no copy under its new path, and `proj record` then says that nothing was compared.
