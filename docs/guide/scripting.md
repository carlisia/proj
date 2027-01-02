---
title: Scripting
weight: 4
description: Ideas for using proj in your own scripts.
---

Your projects are plain folders, and two commands print their paths: `proj new` prints the folder it made, and `proj list --paths` prints one folder on each line. That's enough to use them with any other program.

These all work in zsh, bash and fish.

## Make a project for each open issue

You have ten open issues on GitHub, and you want a project for each one. In the folder of that repository, run:

```sh
gh issue list --json title \
  --jq '.[].title | gsub("/"; "-")' \
  | tr '\n' '\0' | xargs -0 -n1 proj new --category work --
```

This uses [`gh`](https://cli.github.com), GitHub's command, which lists 30 issues unless you add `--limit`. Any other command that prints one title on each line works too. The `gsub` part puts `-` in place of each `/`, because a project's title can't have a `/` in it.

If you have categories, `proj new` asks which one to use. A script can't answer that, so name the category with `--category`. If you have none, leave that out.

## Start from your own template

You start every project with the same plan. Keep that plan in a file, and copy it into each new project:

```sh
cp ~/templates/plan.md "$(proj new Trip to Lisbon)/"
```

## Go to a project's folder

```sh
cd "$(proj list --paths 26)"
```

This works only if one project matches. For the ways to name a project, see [How to say which project you mean](commands.md#how-to-say-which-project-you-mean).

## Search the notes of your active projects

You know you wrote something about Postgres, but not in which project:

```sh
proj list --active --paths \
  | tr '\n' '\0' | xargs -0 grep -ril --include='*.md' postgres
```

The `tr` is there because the names of your projects have spaces in them.

## Back up the projects on your board

```sh
proj list --active --paths \
  | tr '\n' '\0' | tar -czf ~/active-projects.tgz --null -T -
```

## See which projects take the most space

```sh
proj list --paths | tr '\n' '\0' | xargs -0 du -sh | sort -h
```

## Show a long job on the board

A session starts a script that runs for an hour. To see on the board that the script is still running, put `proj worker run` in front of it. See [Workers](workers.md).
