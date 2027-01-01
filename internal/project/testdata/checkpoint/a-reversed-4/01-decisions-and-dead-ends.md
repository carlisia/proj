# Decisions and dead ends

"I" is the user, "you" is the agent.

## Constraints & Invariants

- Station IDs have 7 digits with leading zeros. They are stored as TEXT and never as INTEGER: station 0432170 lost its zero in the first import.
- Every timestamp in the source files is UTC, and every height is in centimeters, not meters.
- One file is imported in one transaction, in batches of 500 rows. A row that fails aborts the whole file.
- The source files use semicolons and start with a byte order mark (EF BB BF). The files of 2019 have CRLF line ends.
- The harbor office sends corrections as whole files sent again, not as single rows. The office answered this on 2026-12-31.
- No row is ever deleted from `readings`. A correction overwrites the height of the existing row.
- Since the last reading wins, the order of import matters: a file that was sent again must be imported after the original.

## Settled Decisions

- Duplicate readings: the last one wins, with `INSERT ... ON CONFLICT (station_id, at) DO UPDATE`. There is no `skipped.log`. I decided it on 2026-12-31, because corrections come as whole files. The tradeoff: the earlier height is overwritten.
- The driver is modernc.org/sqlite, and not mattn/go-sqlite3. I decided on 2026-12-31 to stay on it, since it works. The new harbor laptop has a compiler, so cgo is possible there; that is no reason to switch.
- `--dry-run` prints `rows N updated M` and exits 3 when M is not 0. I decided the exit code, the monthly cron job tests for it.
- Heights are stored as INTEGER centimeters. I decided it, so that no two floats are ever compared.
- There is one index, on (station_id, at), and none on height. You assumed it from the measurement: 58,000 rows per second without an index on height, 41,000 with one.
- The schema version is in `PRAGMA user_version`, and is 4 now.
- The moon phase column is out of scope. I decided it on 2026-11-02: the planning tool computes it.
- On SQLITE_BUSY the importer tries 5 times, 200 ms apart, and then fails the file. You assumed the numbers.

## Dead Ends

- Keeping the first of two duplicate readings and logging the later ones to `skipped.log`: it ignores corrections, which come as whole files sent again.
- Parsing with `time.Parse("2006-01-02 15:04", s)` in the local zone shifted every reading by an hour across the change of clocks. The failure: a duplicate key at 2026-10-25 02:30.
- `encoding/csv` with `LazyQuotes` off fails on line 8812 of `2019-03.csv`: `bare " in non-quoted field`.
- WAL mode on the network share ends in `database is locked (5)` after about 90 seconds. On the share the journal mode is DELETE.
- One INSERT statement for 5,000 rows fails with `too many SQL variables`: the limit is 32,766.
- Taking the station from the file name: three files of 2021 are misnamed (`st0432170_2021-04.csv` holds station 0432180). The station comes from the first column.
