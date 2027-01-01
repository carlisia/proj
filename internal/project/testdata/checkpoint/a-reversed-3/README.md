---
status: active
claude_session: 5dedd6be-0d8f-44ea-ab30-40cabb9bb1d8
claude_cwd: /Users/you/work
claude_previous: 11111111-2222-4333-8444-555555555555
checkpoint: .
---

# Tide table importer

Focus: handoff of the importer's main line of work.

## Why

The harbor office publishes tide tables as CSV files, one per station and month, and the planning tool reads SQLite. Until the importer exists, someone pastes the files by hand each month, and in March 2026 two stations were swapped that way.

## Objective & Done Criteria

A command `tides import <file>...` that loads every published file since 2019 into `tides.db` without a wrongly changed or lost reading. A reading changes only when the office sends it again. Done when the 2019 to 2026 archive imports with zero skipped rows, and every updated row is a true duplicate or a correction from the office. (The last sentence is the agent's rewording for the new duplicate rule; the user has not confirmed it.)

## Current Status

- Import of one file: working. 2019-03 was tested under the current duplicate rule, 2026-09 only under the old one.
- Corrections: settled, they arrive as whole files sent again, and the import overwrites the old readings.
- Corrections table: not needed by the importer any more. Dropping it from the plan waits for the user to confirm with the harbor office.
- The archive run: not started.

## Do Next

1. The user confirms with the harbor office that the corrections table can go.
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
- 2026-12-31, session 5dedd6be-0d8f-44ea-ab30-40cabb9bb1d8, tab not renamed, transcript /Users/you/.claude/projects/-Users-you-work/5dedd6be-0d8f-44ea-ab30-40cabb9bb1d8.jsonl, reopen with `cd "/Users/you/work" && claude --resume 5dedd6be-0d8f-44ea-ab30-40cabb9bb1d8`
