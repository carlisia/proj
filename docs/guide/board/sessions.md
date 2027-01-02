---
title: Sessions list
weight: 2
description: Every open session, with the sessions that need you at the top.
---

The list has every session that is open in Rex, grouped by [what it's doing](_index.md#what-a-session-is-doing). The sessions that need you are at the top.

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

## Make a project from a session

On a session without a project, press `P`. The board asks for a title, filled in with the session's name, and for a category if you have any (`tab` goes to the next one).

`ctrl+u` clears the title, so you can type your own. `enter` makes the project and links the session to it. `esc` leaves everything as it was.

This doesn't save a checkpoint. To save one, type `/rex-proj-checkpoint` in the session.

To link the session to a project you already have, run `proj record NUMBER` in the session.

If you just started the session, send it a message first. Claude Code saves a session at its first message, and there's nothing to link before that.

## A session open in two tabs

You resume a session in a second tab while it's still open in the first tab. The list then has a row for each tab, and `enter` goes to the tab of the row you selected. The project still has only one card, and that card shows the first tab.

A question or a commit counts once and sends one alert, and `c` clears it on both rows. But an approval belongs only to the tab that waits for it.
