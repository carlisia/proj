# Next steps

## Remaining Actions

- [ ] The user confirms with the harbor office that the corrections table can go. Until then, neither build it nor remove it.
- [ ] After that, drop the corrections table and the `tides correct` command from the plan. Removing the table from `schema.sql` is a change to the schema, so ask the user first.
- [ ] Run the archive of 2019 to 2026 with `--dry-run`, then for real. Import files that were sent again after their originals.
- [ ] Write the monthly cron line for the new harbor laptop. Check the mount path of the share there first.

## Open Questions & Blockers

- Blocker for the corrections table: the user's confirmation with the office is still to come.
- What exactly does M count? The `2019-03.csv` test gave 2 updated, not 44,640, for a file sent twice. Check in the code whether M counts only some of the conflicts, such as changed heights.
- What should the monthly cron job do on exit 3? A file with corrections now makes M nonzero in normal use.
- Which criterion replaces "zero skipped rows that are not true duplicates"? The importer no longer skips duplicates, so the old one no longer tests anything.

## Fresh Session Prompt

```
Continue the tide table importer. Read README.md in the project's folder first,
then 01-decisions-and-dead-ends.md before you change anything, and the other
files as you need them. The README says where the code is.
The last reading wins now, and we stay on modernc.org/sqlite.
Ask me whether the harbor office has confirmed that the corrections table can go;
do not build or remove it before that.
Ask me before any change to the schema, and never touch the files in archive/.
```
