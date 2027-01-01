# Working state

## Current Design

The Go statuses below are as the sessions reported them. The code folder of the 2026-12-31 session holds no Go source, so that session could not check them against the files.

- VERIFIED: `cmd/tides/main.go` reads the flags and calls `importFile` for each file.
- VERIFIED: `importFile` strips the byte order mark, reads rows with `encoding/csv` (semicolon, `LazyQuotes` on) and inserts them in batches of 500.
- VERIFIED: a reading whose (station_id, at) is already there is updated, so the last one wins.
- VERIFIED: `schema.sql` still has the `corrections` table, and `readings` has the primary key (station_id, at) that the upsert needs. Nothing was reported to write to `corrections`.

## Work Completed

- VERIFIED: `2019-03.csv` sent twice, under the current rule: 44,640 rows, 0 skipped, 2 updated.
- VERIFIED under the old rule only: import of `2026-09.csv`, 43,200 rows, 0 skipped.

## Reference & Gotchas

- Code: `/Users/you/work/code`, a Git repository, branch `main`, clean at commit `5ed8ccf`. It holds only `schema.sql` and `NOTES.txt`, which says the importer's code is not part of that folder. The 2026-12-20 session ran in `/Users/you/code/tides`; whether the Go source is there is unchecked.
- `tides import --db tides.db --dry-run <file>` prints `rows N updated M` and exits 3 when M is not 0.
- ASSUMED: a file that carries a correction makes `--dry-run` exit 3, so the cron job must not take 3 as a failure of the import.
- ASSUMED: since the last import wins, importing an old file after its corrected version brings the old values back. Import the versions of a file in the order the office sent them.
- ASSUMED: the share is mounted at `/Volumes/harbor` on the harbor laptop. That was assumed for the old laptop, which has been replaced.
