# Working state

VERIFIED items about the Go code are as the sessions saw them. On 2026-12-31 only `schema.sql` could be read again, see "Where the code is".

## Current Design

- VERIFIED: `cmd/tides/main.go` reads the flags and calls `importFile` for each file.
- VERIFIED: `importFile` strips the byte order mark, reads rows with `encoding/csv` (semicolon, `LazyQuotes` on) and inserts them in batches of 500.
- VERIFIED: the insert is `INSERT ... ON CONFLICT (station_id, at) DO UPDATE`. The conflict target is the primary key of `readings` in `schema.sql`.
- VERIFIED: `schema.sql` still has the table `corrections` and `PRAGMA user_version = 4`.
- ASSUMED: nothing writes to `corrections`.

## Work Completed

- VERIFIED: import of `2026-09.csv`, 43,200 rows, 0 skipped. This was before the rule for duplicates changed.
- VERIFIED: import of `2019-03.csv` sent twice, 44,640 rows, 0 skipped, 2 updated (2026-12-31). Under the old rule one import of it gave 2 skipped as duplicates.
- VERIFIED: `skipped.log` is gone, and `--dry-run` prints `rows N updated M`.

## Reference & Gotchas

- Dry run: `tides import --db tides.db --dry-run archive/2019-03.csv`. It exits 3 when M is not 0. The old output, `rows 44640 skipped 2`, is no longer printed.
- ASSUMED: when an original file is imported after its correction, the old readings come back, since the last one wins. Import the files in the order the office sent them.
- ASSUMED: the share is mounted at `/Volumes/harbor` on the harbor laptop. That was written for the old laptop, and is not checked on the new one.

### Where the code is

- The session of 2026-12-31 had it in `/Users/you/work/code`, a Git repository on `main` with one commit, `5ed8ccf`, and a clean tree. It holds only `schema.sql` and `NOTES.txt`, which says that the importer's code is not part of that folder. So today's change to the import is not in a commit there.
- The session of 2026-12-20 ran in `/Users/you/code/tides`. Whether the Go code is there is unknown: this session could not read it.
