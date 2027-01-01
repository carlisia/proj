---
status: active
claude_session: 11111111-2222-4333-8444-555555555555
claude_cwd: /Users/you/code/tides
---

# Tide table importer

Focus: handoff of the importer's main line of work.

## Why

The harbor office publishes tide tables as CSV files, one per station and month, and the planning tool reads SQLite. Until the importer exists, someone pastes the files by hand each month, and in March 2026 two stations were swapped that way.

## Objective & Done Criteria

A command `tides import <file>...` that loads every published file since 2019 into `tides.db` without a lost reading, and with the office's corrections applied. Done when the 2019 to 2026 archive imports with zero skipped rows. (You assumed this wording: the earlier criterion allowed skipped true duplicates, and duplicates are no longer skipped.)

## Current Status

- Import of one file: working, tested on 2026-09 and 2019-03.
- Duplicates and corrections: settled, the last reading wins. Tested on 2019-03 sent twice.
- Corrections table: in `schema.sql`, not used. To be dropped from the plan once the harbor office confirms.
- The archive run: not started.

## Do Next

1. I confirm with the harbor office that the corrections table can go.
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
- 2026-12-31, session unknown (its ID could not be read), tab not renamed
