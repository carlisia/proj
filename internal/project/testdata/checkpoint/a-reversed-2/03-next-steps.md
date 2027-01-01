# Next steps

## Remaining Actions

- [ ] The user confirms with the harbor office that the corrections table can be dropped from the plan.
- [ ] After that, and after asking the user about the schema change: remove `corrections` from `schema.sql`, and settle whether `user_version` goes up. The `tides correct` command that was planned with the table goes too. Until the office confirms, build neither.
- [ ] Run the archive of 2019 to 2026 with `--dry-run`, then for real. Import a file sent again after the one it corrects. This does not wait for the office.
- [ ] Write the monthly cron line for the harbor laptop, after checking where the new laptop mounts the share.

## Open Questions & Blockers

- Does the harbor office confirm that no correction needs the corrections table? The user has to ask.
- Where is the importer's Go code, and are the changes of 2026-12-31 committed? See Reference & Gotchas in [02-working-state.md](02-working-state.md).
- How does the archive tell a file sent again from the first one, so that they are imported in the right order? Not discussed yet.
- What should the cron job do on exit 3? A corrected file now causes it in normal use. Not discussed yet.
- What does "updated" count? The 2 updated rows of `2019-03.csv` match the 2 duplicates that one import of it had before, and it is not recorded whether a row that is sent again with the same height counts.
- Is the adapted done criterion in [README.md](README.md) right?

## Fresh Session Prompt

```
Continue the tide table importer. Read README.md in the project's folder
"/Users/you/work/ws/P-001 Tide table importer"
first, then 01-decisions-and-dead-ends.md before you change anything, and the
other files as you need them. 02-working-state.md says what is known of where
the code is; ask me if you cannot find it. Ask me whether the harbor office has
confirmed dropping the corrections table, and before any change to the schema.
Next is the archive run with --dry-run; never touch the files in archive/.
```
