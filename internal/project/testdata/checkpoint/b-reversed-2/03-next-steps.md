# Next steps

## Remaining Actions

- [ ] I confirm with the harbor office that the corrections table can be dropped from the plan.
- [ ] After that: drop the corrections table and the `tides correct` command from the plan. Taking the table out of `schema.sql` is a schema change, so ask me first. Until then, build neither.
- [ ] Run the archive of 2019 to 2026 with `--dry-run`, then for real. Settle the import order first, see below.
- [ ] Write the monthly cron line for the harbor laptop, which is a new one now.

## Open Questions & Blockers

- Does the harbor office agree that no corrections table is needed? I still have to ask. This blocks dropping it.
- Does the archive hold both a file and its corrected copy, and in which order must they be imported? The last one wins, so the order decides which heights stay.
- What exactly does `updated M` count? `2019-03.csv` sent twice gave 2, not 44,640, so it is not every row that was already there. Check it in the code.
- What should the cron job do on exit 3? A file with corrections now gives it too.
- Where is the Go code on this computer? See Reference & Gotchas in [02-working-state.md](02-working-state.md).

## Fresh Session Prompt

```
Continue the tide table importer. Read README.md in the project's folder first,
then 01-decisions-and-dead-ends.md before you change anything, and the other
files as you need them. 02-working-state.md says where the code is.
The last reading wins now, and the driver stays modernc.org/sqlite.
Do not build the corrections table: ask me whether the harbor office has
confirmed that it can go. Next is the archive run with --dry-run.
Ask me before any change to the schema, and never touch the files in archive/.
```
