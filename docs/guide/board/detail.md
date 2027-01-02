---
title: Session details
weight: 3
description: What a session is doing, what it said last, and how to copy it.
---

Select a session, and its details are at the right of the list. Your terminal needs 120 columns or more for that.

They have what the session asks, what it's working on, its workers and its last message. The buttons show what you can do with the session, each with its key.

## Recaps

`Goal`, `Next` and `Waits on` come from the session's newest recap. The agent writes one when you've been away, and you can ask for one by typing `/recap` in the session. If the session did more work after that recap, you see one of these next to them: `(may be out of date)`, `(may be done)` or `(may be over)`.

## Times

A session at work shows the time since your last message. Any other session shows the time since it reported its state.

<details>
<summary>More on how the times are counted</summary>

- **For a session at work,** only messages that you typed count.
- **`started 3d ago`** is the first time in its transcript. Resuming or compacting a session doesn't change that. A fork counts from when it was forked.
- **A worker that you reported with `proj worker`** shows how long ago it started, or how long it has been waiting or idle. A worker that the agent runs itself shows the time since its last report.

</details>

## Workers

Idle workers are counted, but not named. Press `r` to see their names, and `r` again to hide them.

To show a worker that the agent didn't start, see [Workers](../workers.md).

## Read the last message

You see the end of it. To scroll, press `K` and `J`, or use the wheel.

The board reads the last 1,000 lines of a message. For a longer one, press `enter` to read it in the session.

## Copy from it

- **The whole message:** press `y`. You get it as the session wrote it, with its Markdown.
- **A part of it:** drag over the text and let go. You can drag over a card on your projects too.

When you drag, you get the text and not its layout: a line that wraps is one line, and a code block is as the session wrote it, so you can paste a command and run it. From a table, you can paste the rows into a spreadsheet.

The text goes to the clipboard of the computer that the board runs on.
