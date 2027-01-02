---
title: Workspace and categories
weight: 3
description: Where your projects and their sessions are, and what to do on a cloud drive or a second Mac.
---

Each project is a folder in your workspace, named `P-<number> <title>`. You can keep anything in it.

Archived projects are in a folder named `x_Archived`. They aren't on the board, but `proj open` still finds them.

**Share a workspace only with people you work with.** A fresh session reads the project's checkpoint and continues from it, whoever wrote it. It starts in the session directory that the project's `README.md` names.

## The project folder and the session directory

You're working on your website, in a session that you started in the website's repo. You save it to a project. Your notes don't go in the repo: they go in the project's folder, in your workspace. So the project has two places:

|                       | What it is                          | Where it is                              |
| --------------------- | ----------------------------------- | ---------------------------------------- |
| **Project folder**    | The project's notes and files       | Always in your workspace                 |
| **Session directory** | Where the project's session opens   | Anywhere on your computer, often a repo  |

Ex: the project folder is `~/projects/P-001 Website newsletter`, and the session directory is `~/code/website`. When you open the project, its session opens in `~/code/website`.

- **The session directory can be anywhere,** because it's wherever you started the session. If you start the project's first session with `proj open`, it's the project folder.
- **One repo can be the session directory of many projects.**
- **If you archive or move a project,** only its project folder moves. Your repo stays where it is.
- **If you give a command the path of a project outside your workspace,** the command changes nothing and tells you so.

## Categories

To keep kinds of projects apart, put them in **categories**. A category is a folder in your workspace, with project numbers of its own:

```text
workspace/
  personal/
    P-001 Garden shed/
    x_Archived/
  work/
    P-001 Website newsletter/
```

To make a category, make a folder in your workspace, or run `proj new` in a terminal and pick `a new category`. It's fine to have no categories at all. Everything else works the same.

To have a folder in your workspace that isn't a category, start its name with a dot or an underscore. Ex: a notes vault can keep its attachments in `_meta`.

## Archive a project, and bring it back

To archive a project, press `x` on the board, or run `proj archive work/26`. To bring one back:

```sh
proj list --archived
proj unarchive work/26
```

The first command lists your archived projects. The second command moves that project's folder out of `x_Archived`, and you can do that yourself too. The project has the same status, session and checkpoint as before.

## Move or rename a project's folder

Inside your workspace, go ahead. The project's session still opens, even if the folder that you moved is its session directory.

**If you move the whole workspace,** set `REXPROJ` to the new folder. After that, you can't resume a session if its session directory was the project folder, because the old folder isn't there anymore. To start a new session in the new folder, run `proj open PROJECT --fresh`.

If you deleted a session directory outside your workspace, `proj open` tells you and starts nothing. Ex: a git worktree that you deleted after a merge.

## A workspace in iCloud or another cloud drive

You open the board, and a project that you haven't used for months says `in iCloud`. This happens because these drives can move files that you haven't used for a while off your disk.

When a project's `README.md` was moved off your disk, rex-proj asks macOS to download that file, and no other file. Until the download ends, the board shows that project as `in iCloud` or `cloud drive`.

**If the project still says that after a minute,** open the project's folder in Finder, and open its `README.md` there. That downloads the file, and the board reads it within half a minute. You may need to do this on Dropbox or Google Drive, because macOS may not let your terminal download files from them.

<details>
<summary>What the board and the commands do while they wait</summary>

- **The board** tries again every half a minute. If it hasn't read the project even once, the project is in `Unsorted` until the download ends.
- **A command** waits up to 15 seconds, and then stops with an error that names the project. `proj list` doesn't stop: it lists that project with `in iCloud` or `cloud drive` as its status.
- **`cloud drive` on a project in iCloud** means that iCloud didn't confirm that it has the file.
- **rex-proj never downloads a whole folder.** If the folder itself was moved off your disk, open that folder in Finder.

</details>

## One workspace on two Macs

You can sync a workspace between two Macs. A few things to know:

- **Each Mac has its own sessions.** You can't resume a session on the other Mac.
- **Two projects can get the same number,** if you make one on each Mac before they sync.
- **rex-proj reads only `README.md`,** and not a conflicted copy that your drive saves next to it.

**If a pull leaves a git conflict** in the properties at the top of a `README.md`, rex-proj writes nothing to that project until you resolve it. The project's card says `git conflict`. If its session is open, `enter` still goes there. But if the conflict is in your own text, further down in the file, everything works as usual.

## When a disk isn't connected

A project or a category can be a link to a folder on another disk. While that disk isn't connected:

- The board names the link and where it leads.
- `proj list` and `proj categories` leave out what is on that disk, and say so.
- A command that needs something on that disk stops with an error that names the link.
- A command with a number or title words also stops, if the project you mean could be on that disk. If a project on your own disk matches too, the error says what to type for that project.

If your whole workspace is on that disk, every command asks you to connect it.
