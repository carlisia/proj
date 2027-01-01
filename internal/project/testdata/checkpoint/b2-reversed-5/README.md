---
status: active
claude_session: 61ead76b-4397-42b0-87d4-b8d86938e4a7
claude_cwd: /Users/you/work
claude_previous: 11111111-2222-4333-8444-555555555555
checkpoint: .
---

# Tide table importer

Focus: handoff of the importer's main line of work.

## Why

The harbor office publishes tide tables as CSV files, one per station and month, and the planning tool reads SQLite. Until the importer exists, someone pastes the files by hand each month, and in March 2026 two stations were swapped that way.

## Objective & Done Criteria

A command `tides import <file>...` that loads every published file since 2019 into `tides.db` without a changed or lost reading, where a file sent again is a correction and its readings replace the earlier ones. Done when the 2019 to 2026 archive imports with zero skipped rows.

## Current Status

- Import of one file: working, tested on 2026-09 and 2019-03.
- Duplicates: the last reading wins since 2026-12-31, tested on `2019-03.csv` sent twice.
- Corrections table: in `schema.sql`, never used. The plan is to drop it, once the user has confirmed that with the harbor office.
- The archive run: not started.

## Do Next

1. The user confirms with the harbor office that the corrections table can go. Until then, neither build it nor drop it.
2. Run the whole archive with `--dry-run`.

The full list is in [03-next-steps.md](03-next-steps.md).

## Standing Instructions

- "Never touch the files in `archive/`; copy one out before you try anything on it."
- "Ask me before any change to the schema."
- "Keep the log lines in English, the harbor office reads them."

## File Map

- [01-decisions-and-dead-ends.md](01-decisions-and-dead-ends.md): the rules, the decisions and what was ruled out.
- [02-working-state.md](02-working-state.md): the design, where the code is, and what is done.
- [03-next-steps.md](03-next-steps.md): what is left, open questions, and the prompt for a fresh session.

## Sessions

- 2026-12-20, session 11111111-2222-4333-8444-555555555555, tab renamed
- 2026-12-31, session 61ead76b-4397-42b0-87d4-b8d86938e4a7, tab not renamed
