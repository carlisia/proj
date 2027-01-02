---
title: rex-proj docs
weight: 1
description: What rex-proj is, and where to start.
---

rex-proj is a board for the Rex terminal. It shows your **projects** and every open **session** in one place, so you can see at a glance which sessions need you. Press `enter` on a session to go straight to its tab.

The command you type is `proj`.

## Where to start

- **New here?** [Install rex-proj](install.md), then make [your first project](install.md#your-first-project).
- **On the board:** see [every key](board/keys.md), the [sessions list](board/sessions.md) and your [projects](board/projects.md).
- **In a shell:** see [every command](commands.md).
- **Something missing?** See the [limitations](limitations.md).
- **Wondering what it does with your files?** See [what rex-proj reads and writes](files.md).

To turn the session you're in into a project, [add the `/rex-proj-checkpoint` skill](install.md#add-the-checkpoint-skill) and type this in that session:

```text
/rex-proj-checkpoint
```

## Projects and sessions

|                  | Projects                                                     | Sessions                                                                     |
| ---------------- | ------------------------------------------------------------ | ---------------------------------------------------------------------------- |
| **What it is**   | A numbered folder for any files: code, docs, images, data    | A conversation with an agent, open in a Rex tab                              |
| **On the board** | A card or a line in `Unsorted`, `Backlog`, `Active`, `Waiting` or `Done` | A row of the sessions list, and a card if it has a project         |
| **What you do**  | Create, search, move and order                               | Go to its tab, clear what it asks, link it to a project, get an alert        |
| **Works in**     | Any terminal                                                 | Rex                                                                          |

- **Your projects are plain folders.** rex-proj writes a project's status and its session at the top of the project's `README.md`. It moves a folder only if you move the project to another category, archive it, or unarchive it.
- **A project has one session.** `proj open` resumes that session, in the [directory where you started it](workspace.md#the-project-folder-and-the-session-directory). If the project has no session yet, it starts one.
- **A session doesn't need a project.** You can link it to a project later.
- **Outside Rex** you still have your projects and the board, but without the open sessions, the alerts and the usage limits.
