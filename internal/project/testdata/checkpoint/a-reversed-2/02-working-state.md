# Working state

VERIFIED means tested or observed in a session. On 2026-12-31 only `schema.sql` and its Git history could be read again; the Go code was out of reach, so the items about it stand as the sessions reported them.

## Current Design

- VERIFIED: `cmd/tides/main.go` reads the flags and calls `importFile` for each file.
- VERIFIED: `importFile` strips the byte order mark, reads rows with `encoding/csv` (semicolon, `LazyQuotes` on) and inserts them in batches of 500.
- VERIFIED: a row whose station and time are already there updates the reading. The rule is in [01-decisions-and-dead-ends.md](01-decisions-and-dead-ends.md).
- VERIFIED: `schema.sql` has `readings` with the primary key `(station_id, at)`, still has the `corrections` table, and sets `user_version` to 4.
- ASSUMED: nothing writes to `corrections`.

## Work Completed

- VERIFIED: import of `2026-09.csv`, 43,200 rows, 0 skipped. This was under the old rule for duplicates.
- VERIFIED: `2019-03.csv` sent twice, under the new rule: 44,640 rows, 0 skipped, 2 updated.
- VERIFIED: `--dry-run` has its new output and keeps its exit code.

## Reference & Gotchas

- Dry run: `tides import --db tides.db --dry-run archive/2019-03.csv`. The output to expect for this file under the new rule was not recorded.
- Code: the folder `/Users/you/work/code` holds only `schema.sql` and `NOTES.txt`, which says that the importer's code is not part of it. Its one commit is `5ed8ccf`, with a clean tree. The session of 2026-12-20 ran in `/Users/you/code/tides`, which could not be read on 2026-12-31.
- UNKNOWN: whether the changes of 2026-12-31 are committed. The repository above does not have them.
- ASSUMED: the share is mounted at `/Volumes/harbor` on the harbor laptop. This was assumed for the old laptop, and is unchecked on the new one.
