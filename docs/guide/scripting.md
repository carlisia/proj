---
title: Scripting
weight: 4
description: Get a morning report, write your standup, find what you already tried, and use proj in your own scripts.
---

`proj list --paths` prints the folder of each project, and your notes in there are plain text. So a script can ask all your projects the same question. With `-0`, each folder ends the way `xargs -0` expects, so spaces in a title are no problem.

These all work in zsh, bash and fish. The results are from made-up projects.

## Get a morning report

What's next, in everything you're working on? This is the answer for the categories `work` and `research`:

```text
# Passkey recovery
1. Ask for a second passkey at the third sign-in

# API versioning policy
1. Pick a date to retire v1

# Postgres as a queue
1. Find out if the queue shares the orders database
2. Add the answer to queue-comparison.md
```

```sh
proj list --status active --no-archived \
    --category work,research --paths -0 \
  | xargs -0 -I% find % -maxdepth 2 -name README.md \
    -exec awk 'FNR == 1 {on = 0}
      /^# / {title = $0}
      /^## / {on = /Do Next/; if (on) print "\n" title; next}
      on && NF' {} +
```

For all your categories, leave out `--category work,research`. To see what you're waiting for too, write `--status active,waiting`.

## Write your standup

What you did since yesterday, what's next, and what's in the way:

```text
# P-001 Postgres as a queue
Done:
- Ruled out Redis.
- Got the first worker running.
Next:
1. Find out if the queue shares the orders database

# P-003 Passkey recovery
Done:
- Wrote the texts for the second passkey.
Next:
1. Ask for a second passkey at the third sign-in
In the way:
- Legal has to approve the texts.

# P-005 Broken links
Done:
- Fixed the last 12 links.
```

```sh
proj list --paths -0 \
  | xargs -0 -I% find % -maxdepth 2 \
    '(' -name log.md -o -name README.md \
      -o -name '03-*.md' ')' \
    -exec awk -v since="$(date -v-1d +%F)" '
      FNR == 1 {part = ""}
      match(FILENAME, "P-[0-9]+ [^/]*") {
        title = substr(FILENAME, RSTART, RLENGTH)}
      /^##(##)? / {part = $2; next}
      !NF {next}
      /^- / && part ~ /^20/ && part >= since {
        sub(/\.\*\* .*/, "."); gsub(/\*\*/, "")
        did = did "\n" $0}
      part == "Do" {todo = todo "\n" $0}
      part == "Open" {stuck = stuck "\n" $0}
      END {if (!did) exit
        print "\n# " title "\nDone:" did
        if (todo) print "Next:" todo
        if (stuck) print "In the way:" stuck}' {} +
```

It lists only projects with something in their [`log.md`](templates.md#logmd) from yesterday or today. On a Monday, write `-v-3d` in place of `-v-1d`, to start from Friday.

## Find out if you already tried something

You're about to try Redis, and you have a feeling you've been here before. You have, twice:

```text
/Users/you/projects/research/P-001 Postgres as a queue/01-decisions-and-dead-ends.md:- Redis with BRPOP: a worker that crashes loses its job.
/Users/you/projects/work/x_Archived/P-002 Rate limits/01-decisions-and-dead-ends.md:- Redis for the counters: one more server to run, for one number.
```

```sh
proj list --paths -0 \
  | xargs -0 grep -ri --include='01-*.md' redis
```

This searches your archived projects too.

## List what nobody checked

In a checkpoint, the agent marks what it didn't test as `UNTESTED`, and what it only assumed as `ASSUMED`.

```sh
proj list --no-archived --paths -0 \
  | xargs -0 grep -rE --include='02-*.md' 'UNTESTED|ASSUMED'
```

## Keep deadlines

You can add [properties of your own](files.md#the-properties-of-a-project) to a project. Ex: put `due: 2027-01-15` at the top of its `README.md`, between the two lines of `---`. To list your deadlines, the first one first:

```sh
proj list --no-archived --paths -0 \
  | xargs -0 -I% find % -maxdepth 2 -name README.md \
    -exec awk '/^due:/ {print $2, FILENAME}' {} + | sort
```

## List what you finished this month

```sh
proj list --paths -0 \
  | xargs -0 grep -rl --include=README.md \
    "^finished:.*$(date +%Y-%m)"
```

## Find the projects you forgot

To list each `README.md` that hasn't changed in 30 days:

```sh
proj list --no-archived --paths -0 \
  | xargs -0 -I% find % -maxdepth 2 -name README.md -mtime +30
```

## Ask your own question

Every checkpoint has the same files with the same headings. This is where the answers are:

| Your question                          | File                            | Look for                   |
| -------------------------------------- | ------------------------------- | -------------------------- |
| Did I already try this?                | `01-decisions-and-dead-ends.md` | `## Dead Ends`             |
| What did I decide?                     | `01-decisions-and-dead-ends.md` | `## Settled Decisions`     |
| What's next, in everything I work on?  | `README.md`                     | `## Do Next`               |
| What did nobody check?                 | `02-working-state.md`           | `UNTESTED` and `ASSUMED`   |
| Which questions are still open?        | `03-next-steps.md`              | `## Open Questions`        |
| What did I finish this month?          | `README.md`                     | `finished:`, at the top    |

The files are in the project's folder, or in a subfolder named `checkpoint` if the folder has files of yours. A small checkpoint is only a `README.md`.

## Back up your projects

```sh
proj list --no-archived --paths -0 \
  | tar -czf ~/projects.tgz --null -T -
```

To back up the archived ones too, leave out `--no-archived`.

## Go to a project's folder

```sh
cd "$(proj list --paths work/26)"
```

If you have categories, always name the category too, as in `work/26`. Another category can have a project 26 as well.

This works only if one project matches. For the ways to name a project, see [How to say which project you mean](commands.md#how-to-say-which-project-you-mean).

## Start from your own template

You start every project with the same plan. `proj new` prints the folder it made, so you can copy the plan into it:

```sh
cp ~/templates/plan.md "$(proj new Trip to Lisbon)/"
```

For the template of a checkpoint, see [Templates](templates.md).

## Make a project for each open issue

You have ten open issues on GitHub, and you want a project for each one. In the repository, run:

```sh
gh issue list --json title --jq '.[].title' \
  | tr '\n' '\0' \
  | xargs -0 -n1 proj new --reuse --category work --
```

You can run this every morning, and it makes projects only for the new issues. With `--reuse`, `proj new` makes nothing if the category already has a project with that title, archived ones included. It prints that project's folder instead.

`proj new` always makes projects in your [workspace](workspace.md), never in the folder you're in. Nothing is added to the repository.

An issue with a `/` in its title is skipped, with an error. [`gh`](https://cli.github.com) lists 30 issues unless you add `--limit`.

If you have categories, `proj new` asks which one to use. A script can't answer that, so name the category with `--category`. If you have none, leave that out.

## Show a long job on the board

A session starts a script that runs for an hour. To see on the board that the script is still running, put `proj worker run` in front of it:

```sh
proj worker run --title 'nightly build' -- ./build.sh
```

For more context, see [Workers](workers.md).
