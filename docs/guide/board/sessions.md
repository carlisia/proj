---
title: Sessions list
weight: 2
description: Every open session, with the sessions that need you at the top.
---

The list has every session that is open in Rex, in these groups:

| Group       | Mark        | What is in it                                                       |
| ----------- | ----------- | ------------------------------------------------------------------- |
| `NEEDS YOU` | `!` `$` `x` | It asks for something, has a commit ready, or failed.               |
| `WORKING`   | a spinner   | It's in a turn, or its workers are.                                 |
| `UNREAD`    | `+`         | Its turn ended, and you haven't seen the answer yet.                |
| `IDLE`      | `o`         | You've seen its last answer, cleared it, or haven't sent it anything yet. |
| `UNKNOWN`   | `?`         | Rex has no state for it yet, or has a state that isn't on this list. |

Press `n` to go to the next session that needs you, and `enter` to open that session.

In each group, the session that changed last is at the top. If the session you selected moves to another group, it's still selected.

## Read a row

From left to right:

- **The session's name:** its project's title. Without a project, it's the name you gave its tab, or the agent's title for it, or its folder.
- **Its workers,** if it has any: `5 workers`, or `5 workers, 1 waits` when one of those workers waits for an answer.
- **Its folder and branch,** as in `proj/ @ main`.
- **Its tab,** as in `K1`, if its pane has a [label with its position](tab-positions.md).
- **How long it has been like this.** For a session at work, that is the time since your last message.

A session that needs you has a second line with what it asks, as in `! asks  Which color?`.

<details>
<summary>What a row leaves out</summary>

- **On a narrow terminal,** the folder is cut first and then left out, and after that the tab is left out. Long names are cut too, but you always see the times.
- **Shell commands** aren't counted as workers, unless the session has another worker too, or a shell command is the only thing that is still running.
- **Workers aren't named here.** The [details](detail.md) name them.
- **A cleared session** has `cleared` after its name. What it asked is in the details.

</details>

## Make a project from a session

On a session without a project, press `P`. The board asks for a title, filled in with the session's name, and for a category if you have any (`tab` goes to the next one).

`ctrl+u` clears the title, so you can type your own. `enter` makes the project and links the session to it. `esc` leaves everything as it was.

This doesn't save a checkpoint. To save one, type `/proj` in the session.

To link the session to a project you already have, run `proj record NUMBER` in the session.

<details>
<summary>When it doesn't work</summary>

- **The project couldn't be made:** the question stays, with the reason.
- **The project was made but the link failed:** the bottom of the board has the command that makes the link.

</details>

## A session open in two tabs

You resume a session in a second tab while it's still open in the first tab. The list then has a row for each tab, and `enter` goes to the tab of the row you selected. The project still has only one card, and that card shows the first tab.

A question or a commit counts once and sends one alert, and `c` clears it on both rows. But an approval belongs only to the tab that waits for it.
