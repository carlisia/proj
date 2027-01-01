# Working state

## Current Design

- VERIFIED: `cmd/tides/main.go` reads the flags and calls `importFile` for each file.
- VERIFIED: `importFile` strips the byte order mark, reads rows with `encoding/csv` (semicolon, `LazyQuotes` on) and inserts them in batches of 500.
- UNTESTED: the corrections table exists in `schema.sql` and nothing writes to it.

## Work Completed

- VERIFIED: import of `2026-09.csv`, 43,200 rows, 0 skipped.
- VERIFIED: import of `2019-03.csv`, 44,640 rows, 2 skipped as duplicates.

## Reference & Gotchas

- `tides import --db tides.db --dry-run archive/2019-03.csv` prints `rows 44640 skipped 2` and exits 3.
- ASSUMED: the share is mounted at `/Volumes/harbor` on the harbor laptop.
