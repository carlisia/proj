# Working state

VERIFIED marks what was tested or observed in a session. On 2026-12-31 only `schema.sql` could be read again: the Go code was not in the folder at hand, see Reference & Gotchas.

## Current Design

- VERIFIED: `cmd/tides/main.go` reads the flags and calls `importFile` for each file.
- VERIFIED: `importFile` strips the byte order mark, reads rows with `encoding/csv` (semicolon, `LazyQuotes` on) and inserts them in batches of 500.
- VERIFIED: a reading that is already there is updated. The rule is in [01-decisions-and-dead-ends.md](01-decisions-and-dead-ends.md).
- VERIFIED: `schema.sql` has `readings`, with the primary key (station_id, at), still has the `corrections` table, and sets `user_version` to 4.
- UNTESTED: nothing writes to `corrections`.

## Work Completed

- VERIFIED: import of `2026-09.csv`, 43,200 rows, 0 skipped. This was under the former rule for duplicates.
- VERIFIED: import of `2019-03.csv` sent twice, 44,640 rows, 0 skipped, 2 updated, under the present rule.
- UNTESTED: `--dry-run` with its new output. It is done, but no run of it is on record.

## Reference & Gotchas

- `tides import --db tides.db --dry-run archive/2019-03.csv` prints `rows N updated M`, and exits 3 when M is not 0.
- Importing an older file after its corrected one puts the old heights back, since the last one wins.
- The code: the session of 2026-12-20 ran in `/Users/you/code/tides`. The session of 2026-12-31 had `/Users/you/work/code`, a Git repository with one commit (`5ed8ccf`), nothing uncommitted, and only `schema.sql` and `NOTES.txt`. The note says that the importer's code is not part of that folder.
- ASSUMED: the share is mounted at `/Volumes/harbor` on the harbor laptop. Not checked since the laptop was replaced.
