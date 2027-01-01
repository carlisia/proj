# Decisions and dead ends

## Constraints & Invariants

- Station IDs have 7 digits with leading zeros. They are stored as TEXT and never as INTEGER: station 0432170 lost its zero in the first import.
- Every timestamp in the source files is UTC, and every height is in centimeters, not meters.
- The harbor office sends a correction as the whole file again, never as single rows. The office answered this on 2026-12-31.
- One file is imported in one transaction, in batches of 500 rows. A row that fails aborts the whole file.
- The source files use semicolons and start with a byte order mark (EF BB BF). The files of 2019 have CRLF line ends.
- No row is ever deleted from `readings`. A correction overwrites the reading in place.

## Settled Decisions

- Duplicate readings: the last one wins, with `INSERT ... ON CONFLICT (station_id, at) DO UPDATE`. The user decided it on 2026-12-31, because corrections are whole files sent again. The tradeoff: the old value is overwritten, and nothing logs it, since `skipped.log` is gone.
- The driver is modernc.org/sqlite, not mattn/go-sqlite3, so the importer is one binary without cgo. The user decided to stay with it on 2026-12-31 because it works. The new harbor laptop has a compiler, so cgo would be possible there; that is no reason to switch.
- Heights are stored as INTEGER centimeters. The user decided it, so that no two floats are ever compared.
- There is one index, on (station_id, at), and none on height. The agent assumed it from the measurement: 58,000 rows per second without an index on height, 41,000 with one.
- `--dry-run` prints `rows N updated M` and exits 3 when M is not 0. The user decided the exit code, the monthly cron job tests for it.
- The schema version is in `PRAGMA user_version`, and is 4 now.
- The moon phase column is out of scope. The user decided it on 2026-11-02: the planning tool computes it.
- On SQLITE_BUSY the importer tries 5 times, 200 ms apart, and then fails the file. The agent assumed the numbers.

Not settled yet: dropping the `corrections` table, see [03-next-steps.md](03-next-steps.md).

## Dead Ends

- Keeping the first of two duplicate readings and logging the later ones to `skipped.log`: it would ignore every correction, since those come as whole files sent again.
- Parsing with `time.Parse("2006-01-02 15:04", s)` in the local zone shifted every reading by an hour across the change of clocks. The failure: a duplicate key at 2026-10-25 02:30.
- `encoding/csv` with `LazyQuotes` off fails on line 8812 of `2019-03.csv`: `bare " in non-quoted field`.
- WAL mode on the network share ends in `database is locked (5)` after about 90 seconds. On the share the journal mode is DELETE.
- One INSERT statement for 5,000 rows fails with `too many SQL variables`: the limit is 32,766.
- Taking the station from the file name: three files of 2021 are misnamed (`st0432170_2021-04.csv` holds station 0432180). The station comes from the first column.
