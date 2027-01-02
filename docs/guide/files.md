---
title: Files and data
weight: 10
description: What rex-proj reads and writes, what it never does, what it runs, and what goes over the network.
---

The short version:

- **Your projects are plain files** in your workspace, and they stay when you uninstall rex-proj.
- **The only request that rex-proj makes itself is `proj update`,** when you run it. The commands that it runs for you make requests of their own: those of your [providers](usage-limits.md#what-checking-your-limits-changes-on-your-computer), and your [alert](alerts.md) command.

## Safety

What rex-proj never does:

- **It never tracks what you do.** There is no telemetry.
- **It never makes a commit.** When a session has a commit ready, you go to that session and decide.
- **It never reads the tokens of your providers.** It runs each provider's own command, which uses the [sign-in that you already have](usage-limits.md#what-checking-your-limits-changes-on-your-computer).
- **If a project's `README.md` is a link, it never writes through that link, unless the link leads to a `.md` file.** Ex: the `README.md` can be a link to a note in another folder, even outside your workspace, and `proj` updates that note. But if the link leads to any other file, `proj` writes nothing and tells you why.

What's up to you:

- **If you share your workspace,** share it only with [people you work with](workspace.md).
- **If you open the board on your phone,** pair only [your own devices](board/phone.md).
- **If you get alerts on your phone,** pick [a long, random name](alerts.md) for your topic.

To report a security problem, see [Security](https://github.com/carlisia/rex-proj/blob/main/SECURITY.md).

## What it writes

**In your workspace:** your project folders, and the [properties](#the-properties-of-a-project) at the top of each project's `README.md`. Your own text in that file stays as it is. The `/proj` skill puts its checkpoint in the project's folder, or in a subfolder named `checkpoint` if the folder has files of yours.

**In your cache folder** (`~/Library/Caches/proj` on macOS): which answers you've read and what you cleared, what the board showed last, the usage limits, the workers, the alerts of the last day, and a copy of each checkpoint's entries.

**In Claude Code's folder:** the `/proj` skill, if you install it.

**In Rex:** `proj` opens, closes and shows tabs when you ask it to. `c` marks a tab as read or unread, `/proj` names the session's tab after the project, and a board sends Rex the number of sessions that need you.

`proj update` replaces the program and the skill. If the skill may have changes of yours, it keeps that text in a file beside it.

## What it reads

- Your project folders
- Claude Code's transcripts and settings on this computer, its record of the sessions that run, and the usage limits it keeps
- The names and states of your tabs and panes in Rex, and a session's prompt when you close its tab
- Which app is in front and how long your Mac has been idle, to work out whether you've read an answer

In your repositories, `proj` runs `git log`, to check whether a commit that a session offered has been made. It changes nothing there.

## What it does in the background

While a board is open in Rex, even a hidden board, rex-proj runs these:

| What                     | When                                                | Why                                        |
| ------------------------ | --------------------------------------------------- | ------------------------------------------ |
| `rex`                    | Every few seconds                                   | To read your open sessions                 |
| `lsappinfo` and `ioreg`  | Each time it runs `rex`                             | To work out whether you've read an answer  |
| `git log`                | For a session with a commit ready                   | To check whether the commit is made        |
| Your providers' commands | When the figures are 5 minutes old                  | To get your [usage limits](usage-limits.md) |
| `brctl download`         | For a `README.md` that iCloud moved off your disk   | To read it                                 |
| Your alert command       | When a session starts to need you                   | You [set it up](alerts.md)                 |

It runs nothing else on its own. It opens, closes or moves something only if you press a key or run a command.

## The checkpoint is written by your agent

When you type `/proj`, the agent in your session writes the checkpoint. It follows the steps in [`SKILL.md`](https://github.com/carlisia/rex-proj/blob/main/skills/proj/SKILL.md), with the permissions you gave it, and writes outside your workspace only when you give it a path there.

`proj` then compares the notes before and after, and names any decision, dead end or instruction of yours that is missing. But it compares only the words. **If a sentence has the same words with a different meaning, you get no warning.**

## The properties of a project

They are in a block at the top of the project's `README.md`, between two lines of `---`:

| Property          | What it is                                                                                 |
| ----------------- | ------------------------------------------------------------------------------------------ |
| `status`          | `backlog`, `active`, `waiting` or `done`. `proj record` sets `active` if there is none.     |
| `rank`            | Its place in `Unsorted` and `Backlog`, highest first. Without one, its number counts.      |
| `finished`        | When you moved it to `Done`. It's emptied when you move the project out of `Done`.                            |
| `claude_session`  | The session that `proj open` resumes                                                       |
| `claude_cwd`      | The folder that the session runs in                                                        |
| `claude_previous` | The session before that. `proj open` resumes the previous session if the current session has no transcript on this computer. |
| `checkpoint`      | The folder whose `README.md` a fresh session reads first. Without it, that's the project's own, if it has text. |

You can change them yourself, and add properties of your own. rex-proj changes only the properties in this table.

<details>
<summary>What happens to your comments, and to two writes at once</summary>

- **A comment after a value stays:** `status: active # since May` becomes `status: done # since May`.
- **Quotes** of either kind are fine, and so is a date you typed yourself in `finished`.
- **If another program saves the file at the same moment as rex-proj,** rex-proj puts that program's text back in the file. If it can't, it saves that text next to the file, as `README.kept-<time>.md`, and tells you the name.

</details>

<details>
<summary>When a session's transcript is gone</summary>

Claude Code deletes old transcripts, after 30 days unless you [keep them longer](install.md#keep-sessions-for-longer). Without its transcript, a session can't be resumed. So `proj open` resumes the session before that one, if its transcript is still there. If it's gone too, `proj open` starts a fresh session, which reads the checkpoint first. Either way, it tells you what it did.

The ID of the old session is in `claude_previous` until you start another fresh session. If you share the workspace with another computer that still has the transcript, `proj open` on that computer resumes the old session.

If there is no `claude_session`, rex-proj uses the last dated line under `## Sessions` in the `README.md`.

</details>
