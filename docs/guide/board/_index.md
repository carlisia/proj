---
title: Board
weight: 5
description: The two views of the board, and how to read its first and last lines.
---

```sh
proj board
```

The board has two views, and `p` goes from one to the other:

- **[Sessions](sessions.md):** every session that is open in Rex, whether it has a project or not. Select one to see its [details](detail.md).
- **[Projects](projects.md):** your projects, in the columns `Unsorted`, `Backlog`, `Active`, `Waiting` and `Done`. Outside Rex, this is the whole board.

Press `?` to see what every key does, unless you're typing a search or a title. They're also on the [Keys page](keys.md).

## Read the top line

```text
SESSIONS 25   ! 5   * 8   + 5   o 7   |   PROJECTS 31   ! 3   * 4   + 2   o 3
```

Ex: you have 25 open sessions, and 5 of them need you. After each view's name comes how many it has, and how many are in each [state](#what-a-session-is-doing).

Click a name to go to that view. Click a count to go to those sessions or projects.

At the right are your [usage limits](../usage-limits.md). With [categories](../workspace.md#categories), they have a line of their own under this one.

## What a session is doing

Both views use the same marks and colors:

| State            | Color  | What it means                                                     |
| ---------------- | ------ | ----------------------------------------------------------------- |
| `! asks`         | Yellow | The session waits for your answer, your approval or a sign-in.    |
| `$ commit ready` | Yellow | Its last message has a `git commit` that isn't made yet.          |
| `x failed`       | Red    | The agent reported an error.                                      |
| `* working`      | Blue   | The session is in a turn, or its workers are.                     |
| `+ unread`       | Green  | Its turn ended, and you haven't seen the answer yet.              |
| `o idle`         | Gray   | You've seen its last answer, or you haven't sent it anything yet. |
| `? no report`    | Gray   | Rex has no state for it yet.                                      |

The first three need you, and the top line counts them together under `!`.

<details>
<summary>How the board finds a question or a commit</summary>

- **A question:** one of the last lines of the message ends in a question mark, or has English words that ask for an answer, such as `Tell me which one you want.` In any other language, only the question mark counts.
- **A commit:** the message has a code block with `git commit` in it. If the message also asks you something, the board says `commit ready` first, and `asks` once the commit is made or cleared.

</details>

## Read the bottom lines

They have the name of what you selected, and the keys you can press. You can click a key too.

Messages and questions show up here as well. When the board asks you something, `enter` says yes and `esc` says no.

If you see `projects not read for 45s` or `sessions not read for 45s`, the board couldn't read them for that long, and shows what it read last.

## What the board opens on

- **A session is open:** the sessions list, on the first session that needs you. If no session needs you, it opens on a session that is working, then unread, then idle.
- **No session is open:** your projects.

A [floating board](floating.md) opens where you left it. You can also open your board [on your phone](phone.md).

If you select a session and press `p`, its project is selected, and the other way around.

<details>
<summary>How the board fits a small terminal</summary>

- **Under 120 columns,** the sessions list has no details beside it.
- **Under 92 columns,** the usage limits are hidden.
- **Under 24 rows,** the top has only one line, with the view you're in. Your categories are at the right end of that line, as many as fit.
- **Under 10 rows,** that line is hidden too, and the bottom line names the filter and the category.
- **Columns that don't fit:** click `<` and `>` to see the other columns. Empty columns are narrow, and columns with open sessions are wider.
- **Keys that don't fit** at the bottom still work.

</details>

<details>
<summary>What the counts include</summary>

- **The counts of your projects include every category,** even when you're looking at one category. If you click one of these counts from the sessions list, the board switches to `All`, so that you see as many projects as the count says.
- **A session without a report** is in the count of `SESSIONS`, but not in the count of any state.
- **If you click a count of zero,** you only go to that view.

</details>

The board reads Rex, your workspace and the transcripts of your sessions every few seconds. It also sends Rex the number of sessions that need you, and Rex shows that number on the board's own tab.
