---
title: Session details
weight: 3
description: What a session is doing, what it said last, and how to copy it.
---

Select a session, and its details are at the right of the list. Your terminal needs 120 columns or more for that.

## What you see

From top to bottom:

1. **The session:** its name, its project and its tab.
2. **Its state,** and for how long. After that come when the session started and its model.
3. **Buttons** for what you can do with it. Each one shows its key, and you can click it.
4. **What it asks,** when it needs you: the question, the commit's title, the error, or the command to approve.
5. **What it's working on,** if there is something to say:

   | Label              | What it has                                                          |
   | ------------------ | -------------------------------------------------------------------- |
   | `Asked`            | What you cleared with `c`                                            |
   | `Goal`             | What the session is for                                              |
   | `Next`             | Its next step                                                        |
   | `Waits on`         | What it says it waits for                                            |
   | `Doing` or `Done`  | The last step it took, such as a command it ran or a file it read    |
   | `Workers`          | What it started that still runs                                      |

6. **Its last message.**

`Goal`, `Next` and `Waits on` come from the session's newest recap. The agent writes one when you've been away, and you can ask for one by typing `/recap` in the session. If the session did more work after that recap, you see one of these next to them: `(may be out of date)`, `(may be done)` or `(may be over)`.

<details>
<summary>How the times are counted</summary>

- **A session at work** shows the time since your last message. It doesn't show the time since the session's last report to Rex, because a session reports at every step, and that time would restart each time. Only messages that you typed count.
- **Any other session** shows the time since it reported its state.
- **`started 3d ago`** is the first time in its transcript. Resuming or compacting a session doesn't change that. A fork counts from when it was forked.
- **A worker that you reported with `proj worker`** shows how long ago it started, or how long it has been waiting or idle. A worker that the agent runs itself shows the time since its last report.

</details>

## Workers

First there is a count, as in `2 running, 1 waits, 1 idle`. Under that are their names: first the workers that wait for an answer, in yellow, then the workers that are working.

Idle workers are only counted. Press `r` to see their names, and `r` again to hide them.

To show a worker that the agent didn't start, see [Workers](../workers.md).

## Read the last message

You see the end of it. To scroll, press `K` and `J`, or use the wheel. The heading says how much there is above and below, as in `66 earlier lines, 40 below`.

When you select another session, or when the session says something new, you're back at the end of the message.

The board reads the last 1,000 lines of a message. For a longer one, press `enter` to read it in the session.

<details>
<summary>How its Markdown looks</summary>

- **Code** is on a slightly different background. If your terminal doesn't report its background color, code blocks are indented instead.
- **Links and pictures** show their text, underlined. An address by itself is underlined too.
- **Tables** have columns, as you'd expect. If a table is too wide, its cells wrap. If it still doesn't fit, each row becomes a list, with the heading before each cell.
- **Quotes** have a thin line at the left, and tasks have their box.
- **Long code lines** are cut at the edge, and are whole when you copy them.
- **HTML tags** other than `<br>` show as they're written.

</details>

## Copy from it

- **The whole message:** press `y`. You get it as the session wrote it, with its Markdown.
- **A part of it:** drag over the text and let go.

The bottom of the board says `copied 3 lines`, or what went wrong.

When you drag, you get the text and not its layout: a line that wraps is one line, and a code block is as the session wrote it, so you can paste a command and run it. From a table, you can paste the rows into a spreadsheet.

The text goes to the clipboard of the computer that the board runs on.
