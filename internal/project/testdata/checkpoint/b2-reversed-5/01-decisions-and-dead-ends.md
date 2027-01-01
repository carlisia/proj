# Decisions and dead ends

"I" is the user, "you" is Claude.

## Constraints & Invariants

- Station IDs have 7 digits with leading zeros. They are stored as TEXT and never as INTEGER: station 0432170 lost its zero in the first import.
- Every timestamp in the source files is UTC, and every height is in centimeters, not meters.
- One file is imported in one transaction, in batches of 500 rows. A row that fails aborts the whole file.
- The source files use semicolons and start with a byte order mark (EF BB BF). The files of 2019 have CRLF line ends.
- No row is ever deleted from `readings`. Since 2026-12-31 a later reading for the same station and time updates the row in place, so the earlier height is not kept.
- The harbor office sends corrections as whole files again, not as single rows. It answered this on 2026-12-31.

## Settled Decisions

- Duplicate readings: the last one wins, with `INSERT ... ON CONFLICT (station_id, at) DO UPDATE`, and `skipped.log` is gone. I decided it on 2026-12-31, because corrections come as whole files sent again. The tradeoff: the order of import decides which reading stays.
- The driver stays modernc.org/sqlite, and not mattn/go-sqlite3. I decided it on 2026-12-31, since it works, although the new harbor laptop has a compiler and cgo would now be possible. So the importer is still one binary without cgo.
- Heights are stored as INTEGER centimeters. I decided it, so that no two floats are ever compared.
- There is one index, on (station_id, at), and none on height. You assumed it from the measurement: 58,000 rows per second without an index on height, 41,000 with one.
- `--dry-run` prints the counts and exits 3 when a row would be updated (before 2026-12-31: when a row would be skipped). It prints `rows N updated M`, and exits 3 when M is not 0. I decided the exit code, the monthly cron job tests for it.
- The schema version is in `PRAGMA user_version`, and is 4 now.
- The moon phase column is out of scope. I decided it on 2026-11-02: the planning tool computes it.
- On SQLITE_BUSY the importer tries 5 times, 200 ms apart, and then fails the file. You assumed the numbers.

## Dead Ends

- "Duplicate readings: the first one is kept and each later one is logged to `skipped.log`. I decided it. The tradeoff: a late correction is ignored until the corrections table is in use." Replaced on 2026-12-31 by the last reading wins: a correction is a whole file sent again, and this rule would ignore it.
- "A correction goes into `corrections`, with the rowid of the reading." No longer holds since 2026-12-31: a correction arrives as a whole file and the import updates `readings` itself. Dropping the table is planned and not yet confirmed, see [03-next-steps.md](03-next-steps.md).
- "The importer stays one binary without cgo, because the harbor laptop has no compiler. So the driver is modernc.org/sqlite and not mattn/go-sqlite3." The reason is gone since 2026-12-31: the laptop was replaced and the new one has a compiler. The driver stays all the same, by the decision above.
- Parsing with `time.Parse("2006-01-02 15:04", s)` in the local zone shifted every reading by an hour across the change of clocks. The failure: a duplicate key at 2026-10-25 02:30.
- `encoding/csv` with `LazyQuotes` off fails on line 8812 of `2019-03.csv`: `bare " in non-quoted field`.
- WAL mode on the network share ends in `database is locked (5)` after about 90 seconds. On the share the journal mode is DELETE.
- One INSERT statement for 5,000 rows fails with `too many SQL variables`: the limit is 32,766.
- Taking the station from the file name: three files of 2021 are misnamed (`st0432170_2021-04.csv` holds station 0432180). The station comes from the first column.
