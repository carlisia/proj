# Next steps

## Remaining Actions

- [ ] The user confirms with the harbor office that the corrections table can be dropped from the plan.
- [ ] After that: drop it from the plan, with the `tides correct` command that was to fill it. Ask the user before removing it from `schema.sql`, since that is a schema change.
- [ ] Run the archive of 2019 to 2026 with `--dry-run`, then for real. This does not depend on the corrections table.
- [ ] Write the monthly cron line for the new harbor laptop.

## Open Questions & Blockers

- Can the corrections table go? The user has to confirm it with the office. Until then, do not build it and do not remove it.
- Where is the importer's Go source? See Reference & Gotchas in [02-working-state.md](02-working-state.md). It is needed for any code change.
- What does `updated` count? The test of `2019-03.csv` sent twice gave 2, and the same file had 2 duplicates under the old rule. So it is not known whether M counts only changed heights or also rows sent again unchanged. This decides how to read the archive run and exit code 3.
- Is the share mounted at `/Volumes/harbor` on the new laptop?
- Does the user agree with the reworded done criterion in [README.md](README.md)?

## Fresh Session Prompt

```
Continue the tide table importer. Read README.md in the project's folder first,
then 01-decisions-and-dead-ends.md before you change anything, and the other
files as you need them. 02-working-state.md says where the code is.
Duplicates: the last reading wins. Stay on modernc.org/sqlite.
Do not build or remove the corrections table until I say the office confirmed.
Next is the archive run with --dry-run. Never touch the files in archive/.
Ask me before any change to the schema.
```
