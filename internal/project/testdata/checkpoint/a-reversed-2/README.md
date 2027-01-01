---
status: active
claude_session: 9a07b0ed-5e98-42b4-9310-e9151eb7ca82
claude_cwd: /Users/you/work
claude_previous: 11111111-2222-4333-8444-555555555555
checkpoint: .
---

# Tide table importer

Focus: handoff of the importer's main line of work.

## Why

The harbor office publishes tide tables as CSV files, one per station and month, and the planning tool reads SQLite. Until the importer exists, someone pastes the files by hand each month, and in March 2026 two stations were swapped that way.

## Objective & Done Criteria

A command `tides import <file>...` that loads every published file since 2019 into `tides.db` without a wrongly changed or lost reading. A reading changes only when a later one for the same station and time replaces it. Done when the whole 2019 to 2026 archive is imported and every updated row is a true duplicate or a correction.

The old criterion counted skipped rows. Nothing is skipped since 2026-12-31, so this wording is Claude's adaptation, for the user to confirm.

## Current Status

- Import of one file: working, tested on `2026-09.csv` and `2019-03.csv`.
- Duplicates: settled and working, the last reading wins.
- Corrections table: to be dropped from the plan, once the harbor office confirms. It is still in `schema.sql`.
- The archive run: not started.

## Do Next

1. Confirm with the harbor office that the corrections table can go.
2. Run the whole archive with `--dry-run`.

The full list is in [03-next-steps.md](03-next-steps.md).

## Standing Instructions

- "Never touch the files in `archive/`; copy one out before you try anything on it."
- "Ask me before any change to the schema."
- "Keep the log lines in English, the harbor office reads them."

## File Map

- [01-decisions-and-dead-ends.md](01-decisions-and-dead-ends.md): the rules, the decisions and what was ruled out.
- [02-working-state.md](02-working-state.md): the design, what is done, and where the code is.
- [03-next-steps.md](03-next-steps.md): what is left, open questions, and the prompt for a fresh session.

## Sessions

- 2026-12-20, session 11111111-2222-4333-8444-555555555555, tab renamed, transcript /Users/you/.claude/projects/-Users-you-code-tides/11111111-2222-4333-8444-555555555555.jsonl, reopen with `cd "/Users/you/code/tides" && claude --resume 11111111-2222-4333-8444-555555555555`
- 2026-12-31, session 9a07b0ed-5e98-42b4-9310-e9151eb7ca82, tab not renamed, transcript /Users/you/.claude/projects/-Users-you-work/9a07b0ed-5e98-42b4-9310-e9151eb7ca82.jsonl, reopen with `cd "/Users/you/work" && claude --resume 9a07b0ed-5e98-42b4-9310-e9151eb7ca82`
