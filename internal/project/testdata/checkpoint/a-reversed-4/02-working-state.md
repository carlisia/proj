# Working state

VERIFIED items come from tests in the sessions. On 2026-12-31 only `schema.sql` could be reread: the importer's Go code is not in the code folder of that session, as its `NOTES.txt` says. What is committed is unknown, since Git could not be run.

## Current Design

- VERIFIED (session of 2026-12-20): `cmd/tides/main.go` reads the flags and calls `importFile` for each file.
- VERIFIED (session of 2026-12-20): `importFile` strips the byte order mark, reads rows with `encoding/csv` (semicolon, `LazyQuotes` on) and inserts them in batches of 500.
- VERIFIED: the insert is an upsert on (station_id, at), which is the primary key of `readings` in `schema.sql`.
- VERIFIED: `schema.sql` still creates the `corrections` table, and `user_version` is 4. As of 2026-12-20 nothing wrote to the table. It is to be dropped from the plan, see [03-next-steps.md](03-next-steps.md).

## Work Completed

- VERIFIED: import of `2026-09.csv`, 43,200 rows, under the earlier rule for duplicates.
- VERIFIED: `2019-03.csv` sent twice, under the current rule: 44,640 rows, 0 skipped, 2 updated.
- UNTESTED (the user reported both done on 2026-12-31, no test was mentioned): `skipped.log` is gone, and `--dry-run` has its new output and still exits 3.

## Reference & Gotchas

- `tides import --db tides.db --dry-run <file>` prints `rows N updated M`, and exits 3 when M is not 0.
- ASSUMED: the share is mounted at `/Volumes/harbor` on the harbor laptop. The laptop was replaced by 2026-12-31, and nobody has checked this on the new one.
