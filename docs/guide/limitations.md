---
title: Limitations
weight: 11
description: What rex-proj doesn't do, and what to do in the meantime.
---

Support for several accounts, several machines and other agents is planned before v1. Until then:

## Several accounts

Use one Claude account at a time. You can sign out and in to another, and your sessions stay on the board.

If you keep a separate Claude Code folder for each account, with `CLAUDE_CONFIG_DIR`, the board reads only one of them, and a project can open under the wrong account.

## Several machines

A board shows the sessions and projects of the machine it runs on, even when Rex is connected to others.

If you sync your workspace, your projects and checkpoints go along, but you can resume a conversation only on the machine where it ran. See [One workspace on two Macs](workspace.md#one-workspace-on-two-macs).

## Other agents

Only Claude Code sessions are listed and resumed. Each agent stores and resumes its sessions in its own format, so support for other agents will come one agent at a time.

The board already shows the [usage limits](usage-limits.md) of other providers.

## Another terminal

Terminals other than Rex aren't supported, and what works there can break without notice. You can create, search and move projects, see the board of your projects, and open a project. But its session then runs in the terminal you're in, instead of in a new tab.

You don't get:

- the open sessions, or their state on the cards;
- alerts, usage limits and the floating board;
- a check for a session that is already open. If you open a project twice, you get the same conversation in two terminals.

What counts is the terminal that the board runs in. With Rex open beside it, a board in another terminal still shows no sessions.

## Smaller things to know

- **One workspace at a time:** a board reads only the workspace in `REXPROJ`.
- **Alerts:** you get them only if a board is open, shown or hidden.
- **Questions in English only:** if a session asks you something without a menu, rex-proj finds the question by its question mark or by English words. A question in another language, without a question mark, can show as `unread`, and you get no alert for it.
- **Commits are recognized by their title.** If a git hook changes the title, the session can still say `commit ready` after you commit, until its next turn.
