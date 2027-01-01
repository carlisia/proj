---
status: active
claude_session: 5354ddcd-1370-43ee-9bce-47fd759b6ebe
claude_cwd: /Users/you/work
claude_previous: 11111111-2222-4333-8444-555555555555
checkpoint: .
---

# Tide table importer

Focus: handoff of the importer's main line of work.

## Why

The harbor office publishes tide tables as CSV files, one per station and month, and the planning tool reads SQLite. Until the importer exists, someone pastes the files by hand each month, and in March 2026 two stations were swapped that way.

## Objective & Done Criteria

A command `tides import <file>...` that loads every published file since 2019 into `tides.db`, without a lost reading and with the office's latest correction of each. Done when the 2019 to 2026 archive is imported. The exact check is open, see [03-next-steps.md](03-next-steps.md).

## Current Status

- Import of one file: working, tested on 2026-09 and 2019-03.
- Corrections: settled, a file sent again overwrites the earlier readings. Tested on 2019-03 sent twice.
- Corrections table: to be dropped from the plan, once the user has confirmed it with the harbor office.
- The archive run and the monthly cron line: not started.

## Do Next

1. The user confirms with the office that the corrections table can go; then drop it from the plan.
2. Run the whole archive with `--dry-run`.

The full list is in [03-next-steps.md](03-next-steps.md).

## Standing Instructions

- "Never touch the files in `archive/`; copy one out before you try anything on it."
- "Ask me before any change to the schema."
- "Keep the log lines in English, the harbor office reads them."

## File Map

- [01-decisions-and-dead-ends.md](01-decisions-and-dead-ends.md): the rules, the decisions and what was ruled out.
- [02-working-state.md](02-working-state.md): the design and what is done.
- [03-next-steps.md](03-next-steps.md): what is left, open questions, and the prompt for a fresh session.

The code: the session of 2026-12-20 ran in `/Users/you/code/tides`. The session of 2026-12-31 used `/Users/you/work/code`, which holds only `schema.sql` and a note.

## Sessions

- 2026-12-20, session 11111111-2222-4333-8444-555555555555, tab renamed, transcript /Users/you/.claude/projects/-Users-you-code-tides/11111111-2222-4333-8444-555555555555.jsonl, reopen with `cd "/Users/you/code/tides" && claude --resume 11111111-2222-4333-8444-555555555555`
- 2026-12-31, session 5354ddcd-1370-43ee-9bce-47fd759b6ebe, tab not renamed, transcript /Users/you/.claude/projects/-Users-you-work/5354ddcd-1370-43ee-9bce-47fd759b6ebe.jsonl, reopen with `cd "/Users/you/work" && claude --resume 5354ddcd-1370-43ee-9bce-47fd759b6ebe`
