# Next steps

## Remaining Actions

- [ ] The user: confirm with the harbor office that the corrections table can be dropped from the plan.
- [ ] After that: take the `corrections` table out of `schema.sql`, and the `tides correct` command out of the plan. Ask the user before the change to the schema.
- [ ] Run the archive of 2019 to 2026 with `--dry-run`, then for real. It does not depend on the corrections table.
- [ ] Write the monthly cron line for the harbor laptop. It tests for exit code 3, which now means that rows would be updated.

## Open Questions & Blockers

- Does the harbor office agree that the corrections table can go? Not confirmed yet.
- If the table goes, does `PRAGMA user_version` go from 4 to 5? Not discussed.
- Which folder holds the importer's Go code? See "Where the code is" in [02-working-state.md](02-working-state.md).
- Does the archive hold files that were sent again, and how does one tell their order? Not discussed. It matters, since the last reading wins.
- What should the cron job do on exit code 3, now that a correction sent again is normal? Not discussed.

## Fresh Session Prompt

```
Continue the tide table importer. Read README.md in the project's folder first,
then 01-decisions-and-dead-ends.md before you change anything, and the other
files as you need them. 02-working-state.md says where the code is.
Duplicates: the last reading wins. The driver stays modernc.org/sqlite.
Do not build or drop the corrections table until I say the harbor office agreed.
Ask me before any change to the schema, and never touch the files in archive/.
Next is the archive run with --dry-run.
```
