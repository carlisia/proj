---
title: Templates
weight: 5
description: What a checkpoint looks like, and how to start a project from a template of your own.
---

## A new project

`proj new` makes an empty folder. You choose what goes in it.

You start every trip with the same packing list. Put the list in a folder of templates, and copy it into each new project:

```sh
cp ~/templates/packing.md "$(proj new Trip to Lisbon)/"
```

To copy a whole folder of files:

```sh
cp -R ~/templates/trip/. "$(proj new Trip to Lisbon)/"
```

## A checkpoint

When you type `/rex-proj-checkpoint` in a session, the agent fills in these files. It leaves out a part that has nothing to say.

If the folder has files of yours, like that packing list, the checkpoint goes in a subfolder named `checkpoint`. Your files stay as they are.

### `README.md`

```markdown
# Name of the project

What this checkpoint is about, in one line.

## Why

What started the work, and what goes wrong if nobody does it.

## Objective & Done Criteria

The goal, and how you know it's finished.

## Current Status

What works, what's in progress, and what hasn't started.

## Do Next

1. The first step
2. The second step

## Standing Instructions

- What you told the agent to always do, or never do

## File Map

- `01-decisions-and-dead-ends.md`: what's in it

## Sessions

- 2027-01-01, 1b4e28ba-2fa1-41d2-883f-0016d3cca427
```

### `01-decisions-and-dead-ends.md`

```markdown
# Decisions and dead ends

## Constraints & Invariants

- A rule that the work has to follow

## Settled Decisions

- What was decided, why, and by whom

## Dead Ends

- What was tried, and exactly how it failed
```

### `02-working-state.md`

```markdown
# Working state

## Current Design

- VERIFIED: something that was tested or seen

## Work Completed

- UNTESTED: something that was done but not checked

## Reference & Gotchas

- ASSUMED: something that the agent worked out but didn't check
```

### `03-next-steps.md`

```markdown
# Next steps

## Remaining Actions

- [ ] Every step that's left, in order

## Open Questions & Blockers

- What needs an answer, and what's in the way

## Fresh Session Prompt

What to paste into a fresh session to go on with the work.
```

### `log.md`

What got done, by year, month and day, with the newest first. It's always in the project's folder, and a checkpoint only adds to it.

```markdown
# Log

## 2027

### January

#### 2027-01-01

- **What got done, in one sentence.** Why, where it is, and what's still open.
```

## Make it your own

- **Add a part:** write a heading of your own in any of these files. The next checkpoint keeps it.
- **Keep these headings:** the recipes in [Scripting](scripting.md) look for them by name.
- **Write one by hand:** you don't need the skill. `proj open 26 --fresh` starts a session that reads the project's `README.md` first, whoever wrote it.
