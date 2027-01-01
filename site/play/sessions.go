//go:build js && wasm

package main

import (
	"time"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// ofSessions is the world of the board that starts on its sessions. Some belong to a project, and
// most to none. All of it is made up.
func ofSessions(w *world) []entry {
	const s, hour = time.Second, time.Hour
	return []entry{
		{"", "", "", talk{
			label: "A1 - Double rollouts", state: "done", model: opus, dir: "slipway-poll", branch: "poll", ago: 100 * s,
			you: "Some services get rolled out twice, because the pipeline retries the deploy call when it times out. Can we fix that on our side?",
			steps: []any{`Not by retrying smarter, I tried. After a timeout you can't know whether the rollout started. The deploy API has no way to ask, and its docs say:

> Every POST to /deployments starts a new rollout.

| After a timeout, the pipeline | The service gets |
|---|---|
| retries | sometimes two rollouts, as today |
| doesn't retry | sometimes none, and nobody notices |
| polls the rollout status | one rollout, up to 2 minutes later |

The real fix is one field in their API: an idempotency key that the pipeline makes up for each deploy. When the same key arrives twice, they answer with the first rollout. I wrote that up for the platform team, with 3 cases for their tests.

Is it OK if a deploy step takes up to 2 minutes longer? If not, some services keep rolling out twice until the deploy API takes a key.`},
			recap: "Stopping deploys that roll out twice. Next: send the proposal to the platform team.",
			workers: []sessions.Worker{
				w.runs("Haiku 5.5", "List the double rollouts of the last 90 days", 150),
			},
		}},
		{"work", "Typed timeouts", "active", talk{
			label: "A2 - typed timeouts", state: "done", model: fable, dir: "dialtone", branch: "main", ago: 210 * s,
			you: "A timeout without its unit is just a number, and our config happily mixes seconds and milliseconds. I want one duration type end to end. What breaks?",
			steps: []any{step{"go build ./... 2>&1 | ./tools/by-package", "Count the compile errors by package"}, `It's one type now, and the compiler stopped at 64 places. 8 of them mixed seconds and milliseconds, and no test had noticed:

- **5 in dashboards**, where only we saw the wrong number.
- **3 in client timeouts**, where a call gave up after 30 ms instead of 30 s.

Parsing isn't in it yet. A bare number in a config file still needs a unit, and I'd rather reject it than guess.

` + "```sh\ngit commit -m 'Give every timeout its unit'\n```"},
			recap: "Making it impossible to mix seconds and milliseconds. Next: commit, then find the calls that gave up early.",
		}},
		{"", "", "", talk{
			label: "A3 - Trim IAM roles", state: "done", model: opus, dir: "infra-iam", branch: "iam", ago: 330 * s,
			you: "We have 34 IAM roles because every exception became one. What we need is four policies about the data. Does anyone lose access if we switch?",
			steps: []any{step{"./tools/access-diff roles/ policies/", "Compare what each person can reach before and after"}, `Yes, 5 of 212 people. For the other 207 nothing changes, even though 19 of the 34 roles exist for one person each.

| Who | Can no longer |
|---|---|
| 3 in support | read the buckets of teams that they have left |
| 2 in finance | write to the billing tables, which they haven't done this year |

Is it OK for 5 people to lose access that they have today? If not, each gets a policy of their own, and four policies become nine.`},
			recap: "Replacing roles that nobody understands any more. Next: run the policies beside the roles for a week, and log where they differ.",
		}},
		{"work", "Stable views for BI", "active", talk{
			label: "A4 - bi views", state: "error", model: opus, dir: "silo", branch: "views", ago: 840 * s,
			you: "The BI tool reads our tables directly, so I can't rename a column without breaking a dashboard. Views could sit in between. How many do we need?",
			steps: []any{`4, and 21 of their 23 queries fit them. The views promise what the dashboards need, and nothing more.

The other two read a column that you want to drop. Those need a conversation with the data team, not a view.

I'm now running each dashboard query both ways, to compare the results.`},
			asks:  "API Error: 529 Overloaded",
			recap: "Making the tables ours to change again, without breaking the dashboards. Next: compare the results, then agree on the views with the data team.",
		}},
		{"", "", "", talk{
			label: "B1 - Schema drift in staging", state: "done", model: opus, dir: "till", branch: "main", ago: 1500 * s,
			you: "Staging has a column that none of our migrations adds. So the migrations aren't the whole truth. Is it in prod too, and what writes it?",
			steps: []any{step{"rg -n gift_note services/ jobs/ tools/", "Look for whatever writes the column"}, `Yes, gift_note is on the orders table in prod too. None of the services writes it.

- **Verified:** 14% of the orders of the last six weeks have a value in it.
- **Inferred:** a person or a tool with direct access writes it.
- **Speculative:** it's the gift wrap trial, which started that week.

If that's right, the drift isn't the problem. A team needed a field and had no way to ask for one.`},
			recap: "Finding out how a table got a column that no migration adds. Next: decide who may add a column, and how they ask.",
		}},
		{"", "", "", talk{
			label: "B2 - Flaky clock tests", state: "working", model: fable, dir: "till-clock", branch: "clock", ago: 70 * s,
			you: "CI retries failed tests until they pass, and that hides something. Is it lots of bad tests, or one thing we keep doing wrong?",
			steps: []any{`Mostly one thing: the code calls time.Now() wherever it needs the time, so a test can only sleep and hope. That's 22 of the 31 tests that fail now and then.

The fix is to pass a clock in, so that a test moves it forward itself.

Retrying is no way out: it hid two real bugs for a month.

Four subagents have a package each. Email and shipping are done, and checkout and payments are still being changed. A fifth looks at the other 9.`, step{"go test -count=200 ./cart", "Run the cart tests 200 times"}},
			recap: "Getting the tests to pass without retries. Next: make the build fail when new code calls time.Now() directly.",
			workers: []sessions.Worker{
				w.runs("Sonnet 5.6", "Pass the clock into checkout", 280),
				w.runs("Sonnet 5.6", "Pass the clock into payments", 290),
				w.rests("Haiku 5.5", "Pass the clock into email", 300, 150),
				w.rests("Haiku 5.5", "Pass the clock into shipping", 310, 190),
				w.runs("Opus 5.6", "Find what the other 9 have in common", 270),
			},
		}},
		{"research", "One alert router", "active", talk{
			label: "B3 - alert routing", state: "working", model: sonnet, dir: "foghorn", branch: "main", ago: 130 * s,
			you: "Five services page on-call directly, and none knows what the others sent. A shared library would only make the pages look alike. What could actually hold a page back?",
			steps: []any{`A router. The five would report what happened, "replica lag over 30 s", and not "page someone". Today each decides alone, and one incident last month paged 9 times.

The five teams would lose control over who gets woken up. Before I propose that, I'm replaying last month's pages through it, to see which ones it would have held back.`, step{"go run ./cmd/replay -since 30d", "Replay last month's pages"}},
			recap:   "Deciding what decides who gets paged. Next: show the two teams who won't like it what changes for them.",
			settled: "The services report what happened, and one router decides who is paged.",
			workers: []sessions.Worker{
				w.runs("Haiku 5.5", "List what each of the five sends", 90),
				w.runs("Opus 5.6", "Find the pages that must never be held back", 170),
			},
		}},
		{"", "", "", talk{
			label: "B4 - Lost config edits", state: "working", model: haiku, dir: "switchboard", branch: "main", ago: 330 * s,
			you:   "Two people edit the same routing config in the admin UI, and the last save wins. It's simple. What does it cost us?",
			steps: []any{`Somebody's edit. How often, I'm finding out: 400 real concurrent saves from the audit log are going through that rule now.`, step{"go test ./config -run TestReplayConflicts", "Replay 400 concurrent saves"}},
			then: `31 edits in 400 concurrent saves, and nobody hears about it. I ran two other rules as well:

| Rule | Edits lost | What people see |
|---|---|---|
| The last save wins | 31 | nothing |
| Reject the stale save | 0 | a diff to resolve, in 1 of 13 saves |
| Merge field by field | 0 | sometimes a config that nobody wrote |

The first is the simplest by far. That choice is yours.

Is it OK for the admin UI to drop an edit without telling anyone? If not, it rejects the stale save and shows the diff: that's 1 save in 13.`,
			recap: "Choosing what happens when two people save the same config. Next: count the edits that each rule loses.",
		}},
		{"", "", "", talk{
			label: "C1 - Artifact bucket cleanup", state: "idle", model: haiku, dir: "infra-s3", branch: "s3", ago: 1980 * s,
			you: "We keep every build artifact forever, and the bucket bill doubled. What's safe to expire?",
			steps: []any{step{"./tools/bucket-usage --by-prefix", "Break the bucket down by prefix and last read"}, `Everything but the release builds, after 30 days. 96% of the bucket is CI artifacts that nobody has fetched since the day they were built. Releases are 2%, and get fetched for years.

One lifecycle rule on the ci/ prefix does it. The releases prefix gets none.`},
			recap: "Deciding which build artifacts may expire. Next: apply the rule to a copy of the bucket first.",
		}},
		{"", "", "", talk{
			label: "C2 - Renovate PR noise", state: "idle", model: haiku, dir: "housekeeper", branch: "main", ago: 2500 * s,
			you: "Renovate opens 40 PRs a week and nobody reviews them. How do I get that down without falling behind?",
			steps: []any{`Group them, and schedule them. One PR a week for the patch and minor bumps of anything whose tests pass, merged automatically. Majors stay separate, one at a time.

That leaves about 3 PRs a week that need a person.`},
			recap: "Getting dependency updates down to what a person has to read. Next: turn automerge on for one repo, and watch a week.",
		}},
		{"work", "Monorepo ownership", "waiting", talk{
			label: "C3 - monorepo ownership", state: "idle", model: haiku, dir: "mainland", branch: "main", ago: 3100 * s,
			you:     "The teams want their own repos so that nobody else can break their part. Find me a way to give them that without the split.",
			steps:   []any{`CODEOWNERS for each directory, with required reviews. A change to a shared type then stays one pull request. With six repos it would be seven, merged in the right order.`},
			recap:   "Deciding whether to split the repo by team. Next: give each directory an owner.",
			settled: "One repo, with an owner for each directory.",
		}},
		{"research", "Redis or an index", "waiting", talk{
			label: "D2 - redis or index", state: "idle", model: sonnet, dir: "almanac", branch: "main", ago: 4400 * s,
			you: "The catalog list endpoint is slow. Redis is the obvious fix, and then we have to invalidate it everywhere. Is an index fast enough?",
			steps: []any{step{"go test -bench ListProducts ./catalog", "Benchmark the list with an index, and with a cache"}, `Yes: 9 ms with the index, and 2 ms with Redis. Products change in 9 code paths, and each one that forgets to invalidate serves a stale price. An index is kept right by the database itself.

Redis is worth another look when a page needs more than the database can give. Today this query is 3% of the request.`},
			recap:   "Speeding up the catalog list without a second copy to keep right. Next: see what the index costs when products are saved.",
			settled: "An index, and no cache: the query is 3% of the request.",
		}},
		{"", "", "", talk{
			label: "D3 - Log bill by service", state: "idle", model: sonnet, dir: "log-exports", ago: 5900 * s,
			you: "Our log bill is up 40% and I don't know who did it. Break the ingest down by service for me.",
			steps: []any{step{"duckdb ingest.db < by-service.sql", "Break the log ingest down by service"}, `One service: since its last release, checkout logs every request body at info. That's 61% of the increase, and the rest is spread evenly.

Moving that one line to debug brings the total back under last month's.`},
			recap: "Finding out which service made the log bill grow. Next: add a budget per service, so that the next one shows up in a day.",
		}},
		{"", "", "", talk{
			label: "D1 - CDN cache headers", state: "idle", model: sonnet, dir: "edgewise", branch: "main", ago: 3700 * s,
			you:   "The price is good for a minute, and the product text for days. The CDN fetches the whole page again anyway. How do I get it to keep the text?",
			steps: []any{step{"curl -sI localhost:8080/items/42", "Check what the CDN may keep"}, `Serve the price on its own. As one response, the whole page can only be as fresh as its price. Without it, the page can stay at the edge for days.`},
			recap: "Deciding what the CDN may keep, and for how long. Next: find other parts that age at their own speed.",
		}},
		{"", "", "", talk{
			label: "D4 - Needless Helm restarts", state: "idle", model: opus, dir: "chartroom", branch: "main", ago: 6700 * s,
			you: "helm upgrade keeps restarting pods whose config didn't change. Why?",
			steps: []any{step{"helm diff upgrade api ./charts/api", "Diff the release against the chart"}, `A timestamp. The chart stamps an annotation with the current time on every render, so every pod template differs on every upgrade.

With a hash of the config map in that annotation, a pod restarts only when its config changed.`},
			recap: "Finding out why an upgrade restarts everything. Next: do the same for the two charts that copied the annotation.",
		}},
		{"", "", "", talk{
			label: "E1 - CI cache restore", state: "idle", model: haiku, dir: "boiler-room", branch: "main", ago: 2 * hour,
			you:   "Restoring the build cache takes longer than building without it. Is the cache worth keeping?",
			steps: []any{`Not as it is. It's 4.1 GB because its key never changes, so every run adds to it. Keyed on go.sum it's 600 MB, restores in 20 seconds, and saves 3 minutes.`},
			recap: "Deciding whether the build cache earns its restore time. Next: key the lint cache the same way.",
		}},
		{"work", "Cron jobs to a queue", "active", talk{
			label: "E3 - cron or queue", state: "idle", model: sonnet, dir: "metronome", branch: "main", ago: 4 * hour,
			you: "For which of our 12 cron jobs does a missed run matter? Those get a queue, and the rest can stay on cron.",
			steps: []any{`One, the export: somebody has to know which day is missing. The other 11 only need cron.

Cron will still start the export, and the export enqueues one job for each missing day.`},
			recap:   "Deciding which jobs have outgrown cron. Next: move the export.",
			settled: "Only the export gets a queue. The other 11 stay on cron.",
		}},
		{"", "", "", talk{
			label: "E2 - Shared test fixtures", state: "idle", model: haiku, dir: "crashmat", branch: "fixtures", ago: 3 * hour,
			you: "What does it cost us if each test declares what it needs? Today they all share one fixture set, and nobody dares to touch it.",
			steps: []any{`Longer tests. In return each one reads on its own, and changing one breaks no other. The shared set had grown to 300 rows, and 140 tests read it.

Now each test builds what it needs, and says only what matters to it: "an order that is paid and not shipped". The rest is filled in for it.`},
			recap: "Deciding where tests get their data from. Next: move the checkout tests over, then delete the shared set.",
		}},
		{"", "", "", talk{
			label: "E4 - Rollback for migrations", state: "idle", model: haiku, dir: "slipway", branch: "main", ago: 7 * hour,
			you: "Our rollback doc says to redeploy the previous version. That doesn't undo a migration. What does a real rollback need?",
			steps: []any{`For every migration, the one that reverses it, written and tested at the same time.

Dropping a column has no reverse. Those ship in two releases: stop writing the column first, and drop it a release later.`},
			recap: "Making a rollback undo the schema too. Next: list the migrations that have no reverse.",
		}},
		{"", "", "", talk{
			label: "E5 - Nightly job ran twice", state: "idle", model: opus, dir: "metronome", branch: "main", ago: 8 * hour,
			you: "The nightly job ran twice when the clocks changed. Do I keep schedules in local time or in UTC?",
			steps: []any{`UTC for anything that machines wait on. Local time only where a person expects it, like "the 9 am report", and those name their time zone.

The nightly job is at 03:00 UTC now, and can't run twice.`},
			recap: "Keeping scheduled jobs right when the clocks change. Next: find the other jobs that are in local time.",
		}},
		{"", "", "", talk{
			label: "E6 - Wrong-cluster guard", state: "idle", model: haiku, dir: "kube-guard", ago: 20 * hour,
			you:   "I keep running kubectl against the wrong cluster. Give me something that makes prod hard to hit by accident.",
			steps: []any{`Two things: the prompt shows the context, in red for prod, and a wrapper asks before any write there. Reads go through untouched.`},
			recap: "Making it hard to change prod by accident. Next: use it for a week, and see what the wrapper gets in the way of.",
		}},
		{"research", "Actionable error codes", "backlog", talk{
			label: "F1 - error codes", state: "idle", model: opus, dir: "frontdoor", branch: "main", ago: 26 * hour,
			you: "A caller only wants to know what to do next, and we give it 212 codes for what went wrong. How many would do?",
			steps: []any{`14, such as "retry later", "fix this field" and "sign in again". Of the 212, callers handled three.

What went wrong in detail is in the message beside the code. That's for people, and no program may depend on it.`},
			recap:   "Choosing error codes that a caller can act on. Next: map the 212 old codes to the 14.",
			settled: "14 codes that say what to do next. The detail is in the message.",
		}},

		// Projects that have no session open.
		{"research", "Request hedging", "backlog", talk{}},
		{"research", "Multi-region reads", "backlog", closed("till", "Reads from the nearest region would halve latency in Asia. What do we give up?", "Read-your-writes, unless a session sticks to the primary for a few seconds after it writes.", 5)},
		orderHistory(w),
		{"research", "Alerts as code", "waiting", closed("foghorn", "I'd love to hand the teams their own alert rules, so that they stop filing tickets with us. How much can I give away?", "The thresholds, and not the routing. A rule that pages someone still goes through review.", 4)},
		{"research", "Async job API", "done", closed("frontdoor", "What do we answer when a request runs for minutes? A longer timeout only hides the problem.", "A 202 with a job ID, right away. The caller polls it for the result.", 8)},
		{"work", "Secrets as files", "backlog", closed("infra", "Our secrets are env vars in the deployment manifests. What's the smallest step that gets them out of git?", "Mount them from the secret store as files. The app reads a path, and rotation stops needing a deploy.", 6)},
		{"work", "Release versioning", "done", closed("slipway", "When does a build get its version? We throw away release candidates all the time, and the numbers shouldn't have gaps.", "When it's promoted, and not when it's built. A candidate that is dropped then leaves no gap.", 15)},
		{"personal", "Laptop bootstrap", "done", closed("dotfiles", "A new laptop takes me a day to set up. What should the bootstrap script not try to do?", "Anything that needs a login. It installs and links, and prints the three sign-ins that are left.", 19)},
	}
}

// orderHistory is the project that both worlds have, with its session at work.
func orderHistory(w *world) entry {
	const s = time.Second
	return entry{"research", "Order history CDC", "active", talk{
		label: "B5 - order history", state: "working", model: opus, dir: "till-orders", branch: "orders", ago: 240 * s,
		you: "The tables only say where an order is now, not how it got there, and support keeps asking who changed what. Can we get a history from CDC without touching the write path?",
		steps: []any{`Most of it, and I'm trying that now: change data capture on the order tables, into a history table. It answers what you can't answer today: what the address was before, and when the price changed.

What it can't see is who. The WAL has the row and not the request, so the actor has to come from the app: one updated_by column, set in the same transaction.

It costs you in one place, and for good: a stored change keeps its shape. After three versions of the orders schema, every reader has to understand all three.`, step{"go test ./history -run TestRebuild", "Rebuild 1,000 orders from their history"}},
		recap:   "Deciding how orders get a change history: from CDC, or from events in the app. Next: see which of support's questions the history can't answer.",
		settled: "CDC writes the history. The app only adds who made the change.",
		workers: []sessions.Worker{
			w.rests("Haiku 5.5", "Collect the questions support asks about orders", 200, 60),
			w.runs("Sonnet 5.6", "Replay last week's WAL into the history table", 340),
		},
	}}
}
