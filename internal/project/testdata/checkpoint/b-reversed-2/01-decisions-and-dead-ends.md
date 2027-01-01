# Decisions and dead ends

"I" is the owner of the project, "you" is the agent.

## Constraints & Invariants

- Station IDs have 7 digits with leading zeros. They are stored as TEXT and never as INTEGER: station 0432170 lost its zero in the first import.
- Every timestamp in the source files is UTC, and every height is in centimeters, not meters.
- One file is imported in one transaction, in batches of 500 rows. A row that fails aborts the whole file.
- The source files use semicolons and start with a byte order mark (EF BB BF). The files of 2019 have CRLF line ends.
- No row is ever deleted from `readings`.
- The harbor office sends corrections as whole files sent again, not as single rows. The office answered this on 2026-12-31.

## Settled Decisions

- Duplicate readings: the last one wins, with `INSERT ... ON CONFLICT (station_id, at) DO UPDATE`. There is no `skipped.log` any more. I decided it on 2026-12-31, because corrections come as whole files sent again. The tradeoff: the earlier height is overwritten, and the order in which files are imported now matters.
- The driver stays modernc.org/sqlite, not mattn/go-sqlite3, so the importer stays one binary without cgo. I decided it again on 2026-12-31, because it works. The new harbor laptop has a compiler, so this is now a choice and no longer forced.
- Heights are stored as INTEGER centimeters. I decided it, so that no two floats are ever compared.
- There is one index, on (station_id, at), and none on height. You assumed it from the measurement: 58,000 rows per second without an index on height, 41,000 with one.
- `--dry-run` prints the counts and exits 3 when a row would be skipped. I decided the exit code, the monthly cron job tests for it. Changed on 2026-12-31: it prints `rows N updated M`, and exits 3 when M is not 0.
- The schema version is in `PRAGMA user_version`, and is 4 now.
- The moon phase column is out of scope. I decided it on 2026-11-02: the planning tool computes it.
- On SQLITE_BUSY the importer tries 5 times, 200 ms apart, and then fails the file. You assumed the numbers.

## Dead Ends

- Parsing with `time.Parse("2006-01-02 15:04", s)` in the local zone shifted every reading by an hour across the change of clocks. The failure: a duplicate key at 2026-10-25 02:30.
- `encoding/csv` with `LazyQuotes` off fails on line 8812 of `2019-03.csv`: `bare " in non-quoted field`.
- WAL mode on the network share ends in `database is locked (5)` after about 90 seconds. On the share the journal mode is DELETE.
- One INSERT statement for 5,000 rows fails with `too many SQL variables`: the limit is 32,766.
- Taking the station from the file name: three files of 2021 are misnamed (`st0432170_2021-04.csv` holds station 0432180). The station comes from the first column.
- Former decision: "Duplicate readings: the first one is kept and each later one is logged to `skipped.log`. I decided it. The tradeoff: a late correction is ignored until the corrections table is in use." Replaced on 2026-12-31 by the last reading wins: corrections are whole files sent again, so this rule would ignore every one of them.
- Former constraint: "The importer stays one binary without cgo, because the harbor laptop has no compiler. So the driver is modernc.org/sqlite and not mattn/go-sqlite3." The reason ended on 2026-12-31, when the laptop was replaced by one with a compiler. The driver did not change, see Settled Decisions.
- Former constraint: "A correction goes into `corrections`, with the rowid of the reading." Replaced on 2026-12-31: a correction overwrites the reading when its file is imported again. Dropping the table itself is not confirmed yet, see [03-next-steps.md](03-next-steps.md).
