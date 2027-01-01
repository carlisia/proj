//go:build js && wasm

package main

import (
	"time"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// ofProjects is the world of the board that starts on its projects. All of it is made up.
func ofProjects(w *world) []entry {
	const s, hour = time.Second, time.Hour
	return []entry{
		// Research.
		{"research", "Postgres as a queue", "active", talk{
			label: "A1 - postgres queue", state: "done", model: opus, dir: "till", branch: "main", ago: 90 * s,
			you: "Before we add Kafka for the order jobs: orders already live in Postgres, so I'd rather put the queue there. Kill the service mid-checkout a bunch of times and show me which setups can drop a job.",
			steps: []any{step{"go test ./checkout -run TestCrash -count 1000", "Kill the service mid-checkout 1,000 times per setup"}, `I did that 1,000 times to each setup. A queue outside the orders database dropped the job for 7 orders. One inside it dropped none.

| Queue lives in | Order and job | What it commits you to |
|---|---|---|
| The orders database | one transaction | the queue moves when orders move |
| A separate Postgres | job can be lost | an outbox relay |
| Kafka | job can be lost | the same relay, plus running Kafka |

The loss is fixable with an outbox: write the job next to the order, and have a relay copy it out. But that is a queue in the orders database again, plus a relay.

I'd go with the first. The part that's hard to undo is Enqueue(tx, job): every caller passes its transaction, and no outside queue can honor that.

Can an order ever exist without its job? If not, the queue has to live in the orders database, and it moves when orders move.`},
			recap:   "Deciding if Postgres can be the job queue before we add Kafka. Next: decide who counts the attempts of a job that keeps failing.",
			settled: "SKIP LOCKED gives each job to one worker. LISTEN/NOTIFY is out as the only signal: a worker that isn't connected never hears about the job.",
			workers: []sessions.Worker{
				w.runs("Haiku 5.5", "List the callers that have no transaction to pass", 180),
			},
		}},
		{"research", "WASM sandbox", "active", talk{
			label: "A2 - wasm sandbox", state: "done", model: fable, dir: "burrow", branch: "main", ago: 200 * s,
			you: "I was leaning toward subprocesses because WASM cold starts are slow. But we could compile at upload instead of at the first call. Does start time still decide it?",
			steps: []any{step{"go test -bench ColdStart ./runtime", "Benchmark the cold start of each runtime"}, `No. Compiled at upload, a module starts in 0.3 ms. A subprocess takes 11 ms:

| A plugin runs as | Cold start | Can reach |
|---|---|---|
| WASM, compiled at first call | 84 ms | only the host functions we export |
| WASM, compiled at upload | 0.3 ms | only the host functions we export |
| A subprocess | 11 ms | whatever the sandbox profile allows |

What decides it is the last column. With WASM, the list of host functions is the whole contract with plugin authors. We can add to it, but never take away.

` + "```sh\ngit commit -m 'Add cold start benchmarks'\n```"},
			recap:   "Choosing how to run plugins that customers write: WASM in our process, or subprocesses. Next: commit, then draft the first five host functions.",
			settled: "A plugin reaches only the host functions we export. Start time no longer decides.",
		}},
		orderHistory(w),
		{"research", "pgvector for search", "active", talk{
			label: "A3 - pgvector", state: "error", model: opus, dir: "magpie", branch: "acl", ago: 900 * s,
			you: "pgvector is right there, so an OpenSearch cluster has to earn its place. I assumed it would rank better. Does it?",
			steps: []any{`No. On 100 real support queries, both return the same top document 94 times.

What differs is what the second copy costs:

- **pgvector, next to the documents.** A deleted document is gone from search in the same transaction. Search shares the database's CPU with everything else.
- **OpenSearch.** It scales on its own. A deleted document stays findable until the indexer catches up, and so does one that the reader just lost access to.

I'm writing that second case as a test: revoke a reader's access, then search right away.`},
			asks:    "API Error: 529 Overloaded",
			recap:   "Deciding where semantic search lives: pgvector next to the documents, or an OpenSearch cluster with a copy. Next: test what a reader finds right after losing access.",
			settled: "Both find the same top document 94 times in 100. What differs is how stale the copy can be.",
		}},
		{"research", "Webhook delivery v2", "active", talk{
			label: "A4 - webhooks", state: "idle", model: sonnet, dir: "pigeon", branch: "main", ago: 3700 * s,
			you: "We push every event to the customer's endpoint and retry for 24 hours, then drop it. I'm tired of our delivery SLO depending on their uptime. What's the alternative?",
			steps: []any{step{"go test ./events -run TestResumeFromCursor", "Stop a consumer and resume it from its cursor"}, `Keep an event log, and let them read it from a cursor. Nobody misses an event, and we store no state per customer. Today we keep a retry queue for each of them, and "delivered" depends on their server.

They'll still want to hear about an event right away. Both together cover that: the webhook only says "there's something new", and the log is the source of truth.`},
			recap:   "Deciding who is responsible for an event that a customer missed. Next: decide how far back the log goes.",
			settled: "The event log is the source of truth. The webhook only says that there's something new.",
		}},
		{"research", "Edge load shedding", "active", talk{
			label: "B6 - load shedding", state: "working", model: sonnet, dir: "sluice", branch: "main", ago: 310 * s,
			you: "Per-client rate limits don't help here: the overload is everyone at once, not one noisy client. So who sheds the load, the gateway or each service?",
			steps: []any{`The gateway, once callers tag what can wait. Without the tag, neither can do it well:

- **The gateway** can reject cheaply, but can't tell a checkout from a page view.
- **Each service** knows what matters, but by then the work has started.`, step{"go run ./cmd/replay -rate 2x", "Replay the peak hour at twice the load"}},
			then: `I replayed last month's peak hour at twice the load. Half of the requests have to be rejected, whoever decides.

| Who sheds | Checkouts rejected | Page views rejected |
|---|---|---|
| Nobody: first come, first served | 1 in 2 | 1 in 2 |
| Each service on its own | 1 in 8 | 5 in 8 |
| The gateway, by priority tag | none | 2 in 3 |

The last one saves every order. It does that by serving a 503 to people who are only browsing.

Is it OK to turn browsers away so that every checkout gets through? If not, half of the orders fail along with the page views.`,
			recap:   "Deciding which layer sheds load during an overload. Next: write the rule for who may tag a request as critical.",
			settled: "Callers tag what can wait, and the gateway sheds that first. Per-client limits are out.",
		}},
		{"research", "Passkey recovery", "waiting", talk{
			label: "B1 - passkeys", state: "done", model: opus, dir: "latchkey", branch: "main", ago: 2700 * s,
			you: "Synced passkeys survive a lost phone, so that case is covered. What worries me is the only device, gone. Can support be the way back in?",
			steps: []any{`Not as the only way. Whoever can recover an account owns it, and a support desk can be talked into it.

| Way back | Works without support | Who else gets in |
|---|---|---|
| A second passkey | if they enrolled one | nobody without that device |
| A printed recovery code | if they kept it | whoever finds the paper |
| The support desk | no | whoever talks the desk into it |

I wrote up the first two in docs/recovery.md: prompt for a second passkey at the third sign-in, and offer the code to whoever skips it.`},
			recap:   "Choosing how people get back in after they lose a passkey. Next: write what support may do when both are lost.",
			settled: "The support desk is out as the only way back in.",
		}},
		{"research", "eBPF request tracing", "waiting", talk{
			label: "B2 - ebpf tracing", state: "idle", model: sonnet, dir: "breadcrumb", branch: "main", ago: 4100 * s,
			you: "What would we miss with eBPF alone? It already sees every call between our services, and I don't want a tracing SDK in all 14.",
			steps: []any{`Which order a call was for. It also loses the thread as soon as a queue sits in between. Everything else comes from the kernel, without changing a service.

So it isn't either/or:

1. eBPF draws the map: who calls whom, how often, how long.
2. One trace ID that every service passes on ties a request together. That's 2 lines in the shared client, not an SDK in each service.`},
			recap:   "Finding out how much tracing we get from the kernel, without touching the services. Next: carry the trace ID through the queue.",
			settled: "eBPF draws the map, and one trace ID that every service passes on ties a request together.",
		}},
		{"research", "Slim the platform SDK", "waiting", talk{
			label: "B3 - platform sdk", state: "idle", model: fable, dir: "toolbelt", branch: "main", ago: 5400 * s,
			you: "One team changes the platform SDK and six services have to upgrade. That isn't sharing. How much of it do all six actually need?",
			steps: []any{`Not much: the retry policy and the auth interceptor. The rest is six opinions in one module. Of its last 40 changes, 31 were for one service, and the other five had to bump anyway.

I drafted a split: 90 lines stay shared, and each service vendors the rest. The copies will drift apart, and here that's the point.`},
			recap:   "Deciding what the services should share as code, and what each should own. Next: move one service first, and see what it misses.",
			settled: "90 lines stay shared, and each service vendors the rest.",
		}},
		{"research", "API versioning policy", "waiting", talk{
			label: "C1 - api versioning", state: "idle", model: opus, dir: "frontdoor", branch: "main", ago: 3 * hour,
			you: "I'd rather not run a v2 next to v1, even if it would let us fix the bad field names. What can we still change within one version?",
			steps: []any{`You can add a field at any time. None is removed, and none changes its meaning.

A v2 looked cleaner until I counted: every live version needs the whole contract suite again, and nobody moves off the old one on their own.

The price of additive-only: a naming mistake stays. You have two already, and both are now documented as what they are.`},
			recap:   "Deciding how the public API changes without breaking anyone. Next: a CI check that fails when a field disappears.",
			settled: "One version, and additive changes only.",
		}},
		{"research", "Workflow engine eval", "backlog", talk{
			label: "C3 - workflow engine", state: "idle", model: sonnet, dir: "engine-eval", ago: 26 * hour,
			you: "A status column, plus a cron job that looks for stuck rows. That smells like a workflow engine we wrote by accident. Time for a real one?",
			steps: []any{`Not yet. You did write one, with 11 places that advance an order. Naming those 11 steps in one file gets you most of what a real one would.

An engine would keep the order of the steps in one place, and it would own them: a workflow that is half done still runs the old steps, so the old code has to stay until the last one finishes.`},
			recap:   "Deciding whether to adopt a workflow engine or keep the status column. Next: come back when a second process needs the same.",
			settled: "Not yet: naming the 11 steps in one file gets most of it.",
		}},
		{"research", "LLM eval harness", "backlog", talk{}},
		{"research", "Clock skew alerts", "backlog", talk{}},
		{"research", "Per-tenant exports", "backlog", talk{}},
		{"research", "SSE reconnects", "backlog", closed("chatterbox", "One SSE stream per reply is the simple design, and I want to keep it. What breaks it?", "A client that reconnects. Then something has to remember what it already got, which is what Last-Event-ID is for.", 6)},
		{"research", "Plugin permissions", "backlog", closed("burrow", "Asking for every permission at install is one dialog and done. It also trains people to click yes. Is asking at first use better?", "Yes: it shows what the access is for. Asking at install is a promise about everything that a plugin might do later.", 8)},
		{"research", "GraphQL gateway", "done", closed("frontdoor", "Talk me out of a GraphQL gateway. The home screen could ask for exactly what it needs, but we only have one client.", "It pays off when many clients need different fields, and you have one. Keep REST, with one endpoint shaped for the home screen.", 9)},
		{"research", "UUIDv7 keys", "done", closed("till", "Random UUIDs scatter inserts across the whole index, and UUIDv7 keeps them together. What does v7 leak?", "When the row was created. That matters for invite links, so those keep v4. Every other new table gets v7.", 12)},
		{"research", "SQLite per tenant", "done", closed("till", "Why do our tenants share one database, when none of them ever reads another one's data?", "No good reason. With one file per tenant, each can be moved, deleted and restored alone, and no query can cross tenants.", 14)},
		{"research", "Idempotency keys", "done", closed("till", "A phone that loses its signal sends the payment again. Who should make the idempotency key, the app or us?", "The app, before its first attempt. A key that we make on arrival is new for every retry, so it can't tell that they are one payment.", 20)},
		{"research", "Read your writes", "done", closed("frontdoor", "Someone edits their profile, and the next page still shows the old one, because it reads from a replica. Does every read have to go to the primary?", "No. Send a user's reads there for a few seconds after that user writes. Everyone else stays on the replicas.", 21)},
		{"research", "Cache stampedes", "done", closed("frontdoor", "When the home page falls out of the cache, 400 requests rebuild it at once. A longer TTL only makes that rarer. What stops it?", "Let one request rebuild it, and serve the old copy to the others until it's there. A page that is a second old beats a database that is down.", 22)},
		{"research", "Tail sampling", "done", closed("breadcrumb", "We keep 1% of our traces, and the one I need is never in it. Do we have to keep them all?", "No. Decide once a request is over: keep every error and every slow one, and 1% of the rest. The price is memory for the requests in flight.", 23)},
		{"research", "gRPC or REST", "done", closed("toolbelt", "Two teams want gRPC between our services. I think we'd trade one set of problems for another. What would we really gain?", "A contract that is checked at build time. REST can have that too, with clients generated from the spec. Keep REST, and generate them.", 24)},
		{"research", "Soft deletes", "done", closed("daybook", "Every query has to remember to leave out the deleted rows, and last month one didn't. Is there another delete that we can undo?", "Move the row to an archive table in the same transaction. Undoing it is an insert, and no query has a filter to forget.", 25)},
		{"research", "Backpressure", "done", closed("pigeon", "When a consumer falls behind, the queue just grows. Is that a buffer doing its job, or an outage that we notice later?", "An outage that you notice later. Watch the age of the oldest job, and turn new work away once that is longer than anyone would wait.", 26)},
		{"research", "Direct uploads", "done", closed("frontdoor", "Every upload goes through our API, and one 4 GB video can take a pod down. Can the browser send it straight to storage?", "Yes, with a signed URL that is good for one object and 15 minutes. The API hands it out, and checks the file once it is there.", 27)},
		{"research", "Renaming a column", "done", closed("till", "We take the site down for a minute to rename a column, and I'm tired of it. How do we do it live?", "Add the new column and write both, backfill, read the new one, then drop the old one. Every step but the last can be rolled back.", 28)},
		{"research", "Lost updates", "done", closed("till", "Two people edit the same order, and the second save wipes out the first. Do we lock the row while someone has it open?", "No, people go to lunch. Keep a version on the row, and refuse a save that was made from an older one.", 29)},
		{"research", "Retry budgets", "done", closed("toolbelt", "Each service tries a call 3 times, and 4 of them call each other in a row. How often does a slow database get hit?", "Up to 81 times. Retry in one place only, and stop once the retries are more than 10% of the calls.", 29)},
		{"research", "Readiness checks", "done", closed("slipway", "Our readiness check asks the database too. When that was slow, every pod went out at once. Should the check leave it out?", "Yes. All pods share that database, so taking them out helps nobody. Check what a single pod can get wrong by itself.", 29)},
		{"research", "Cursor pagination", "done", closed("frontdoor", "Page 900 of the orders list takes 4 seconds, and page 1 takes none. Is that the index?", "No, it's OFFSET: the database reads the 899 pages before it and throws them away. Page by a cursor, from the last ID that was seen.", 29)},
		{"research", "Money as integers", "done", closed("till", "Our totals are off by a cent now and then. Is a float really that bad for money?", "Yes: 0.1 has no exact float. Keep the smallest unit as an integer, with the currency next to it, since not all of them have two decimals.", 29)},
		{"research", "Advisory locks", "done", closed("till", "Only one pod may run the nightly job. Do we need etcd for that?", "No. A Postgres advisory lock does it: whoever holds it runs the job, and it's gone when the connection is. Make the job safe to run twice anyway.", 29)},
		{"research", "Bloom filters", "done", closed("magpie", "Most lookups in the archive are for keys that aren't there, and each one costs a disk read. Can we skip those?", "Yes, with a Bloom filter in memory. It can say maybe for a key that isn't there, and never no for one that is.", 29)},
		{"research", "Meetings in UTC", "done", closed("daybook", "We store every time in UTC, and a meeting that was booked for 9 AM moved by an hour in March. What did we get wrong?", "A meeting to come is a local time. Store 9 AM and the time zone, and work out UTC from them. UTC is right for what already happened.", 29)},
		{"research", "Flag cleanup", "done", closed("switchboard", "We have 140 feature flags, and nobody dares to delete one. How do we get out of that?", "Give each one an owner and an end date when it's made, and fail the build after that date. Start with those that have been on for everyone for 90 days.", 29)},
		{"research", "Fan-out on write", "done", closed("chatterbox", "Should a new post be copied into every follower's feed, or should each feed be put together when it's opened?", "Copy it, except for accounts with a huge following. Those are few, so merge their posts in when a feed is opened.", 29)},

		// Work.
		{"work", "Orders extraction", "active", talk{
			label: "A5 - orders service", state: "done", model: opus, dir: "till-orders", branch: "orders", ago: 300 * s,
			you: "I want orders out of the monolith in steps, not in a rewrite. That only works if most of the monolith just reads them. Does it?",
			steps: []any{step{"rg -c 'orders\\.(Query|Exec)' --type go", "Count the call sites that touch the order tables"}, `Yes. 43 call sites touch the order tables directly, and 31 of them only read:

| Part of the monolith | Read | Write |
|---|---|---|
| Checkout | 6 | 5 |
| Account pages | 9 | 3 |
| Shipping | 7 | 4 |
| Reports | 9 | 0 |

The steps:

1. **One seam.** All 43 go through one interface, still inside the monolith.
2. **Reads move.** The new service answers them from the same tables, and its answers are diffed against the old ones for two weeks.
3. **Writes move.** The service owns the tables, and nothing else touches them.
4. **The old path goes.**

| Step | Rollback |
|---|---|
| 1 and 2 | one deploy |
| 3 | none: from then on, new orders exist only in the service |

Payments can stay where they are for now: they share 6 tables with orders.

The interface for the seam is drafted, and nothing uses it yet.

Should I go ahead with steps 1 and 2? Both can be rolled back. Step 3 can't, so I'll come back before it with two weeks of diffed answers.`},
			recap:   "Moving orders out of the monolith into a service, step by step. Next: put the 12 call sites that write behind the seam first.",
			settled: "Payments stay in the monolith: they share 6 tables with orders.",
			workers: []sessions.Worker{
				w.rests("Opus 5.6", "Draft the interface for the seam", 420, 310),
				w.runs("Haiku 5.5", "List what the 12 writing call sites change", 330),
			},
		}},
		{"work", "Event log contract", "active", talk{
			label: "A6 - event schema", state: "working", model: fable, dir: "daybook", branch: "contract", ago: 130 * s,
			you: "One repo writes this event log and another one reads it. The schema version was supposed to keep them honest. Why didn't it?",
			steps: []any{`Nothing forced anyone to bump it. Three fields changed, the schema stayed at version 1, and the reader skipped them without an error. The weekly report was wrong for 5 weeks.

| Contract | Works across Go and Python | Costs |
|---|---|---|
| A shared package | no | a release per change |
| A golden file in both repos | yes | a check that the copy isn't stale |
| A schema registry | yes | one more service to run |

I'd go with the golden file, and I'm trying it now: the writer's tests generate it, and the reader's tests come next. The repo that writes the log owns it: it knows first when something changes, and its tests can fail before the reader does.`, step{"go test ./eventlog -run TestGolden", "Check that the golden file isn't stale"}},
			recap:   "Keeping two repos in step on one event schema. Next: change a field on purpose, and see which test fails.",
			settled: "The writer's repo owns the schema, and a golden file of the log is in both.",
			workers: []sessions.Worker{
				w.rests("Sonnet 5.6", "Generate the golden file in the writer's tests", 340, 200),
				w.runs("Haiku 5.5", "Read the golden file in the reader's tests", 180),
			},
		}},
		{"work", "Terraform state split", "active", talk{
			label: "D3 - terraform state", state: "idle", model: sonnet, dir: "infra", branch: "main", ago: 5100 * s,
			you: "Everything is in one Terraform state. A plan takes 9 minutes and holds the lock for everyone. Where do I cut it?",
			steps: []any{step{"terraform graph | ./tools/cuts", "Count the references between the modules"}, `Along what changes together. The 1,840 resources fall into three groups that almost never reference each other:

- **Network:** changes about twice a year, and everything depends on it.
- **Clusters:** change about once a month.
- **Services:** change daily, and are 80% of the plans.

That's three states, with the network's outputs read through remote state. A plan for the services drops to 50 seconds.

What a split can't give you is one apply across all three. A change that needs two states becomes two pull requests, in order.`},
			recap:   "Splitting one Terraform state so that a plan stops blocking everyone. Next: move the network first, since it depends on nothing else.",
			settled: "Three states: network, clusters and services. A state per service is out: that's 60 states to keep in step.",
		}},
		{"work", "Flag service failover", "waiting", talk{
			label: "D4 - feature flags", state: "idle", model: sonnet, dir: "bunting", branch: "main", ago: 3300 * s,
			you: "If the flag service goes down and takes us with it, we built it wrong. Give me the rules that make sure nothing waits on it.",
			steps: []any{`Three rules, and each has a test:

1. A service starts while the flag service is down, with the flags that were compiled into it.
2. Reading a flag never makes a network call.
3. A flag that nobody has changed in 90 days shows up in review, to be removed.

I'd leave one feature out: flags that depend on other flags. Nobody could say what a customer would then see.`},
			recap:   "Designing flags so that the flag service can fail. Next: move the two oldest flags over.",
			settled: "Nothing may wait on the flag service. Flags that depend on other flags are out.",
		}},
		{"work", "Service boundary audit", "backlog", talk{
			label: "E3 - service boundaries", state: "idle", model: sonnet, dir: "blueprint", branch: "main", ago: 30 * hour,
			you: "Two services that always change together have the boundary in the wrong place. Go through the git history and tell me which ones.",
			steps: []any{step{"./tools/co-changes --last 200", "Count the changes that touch two services"}, `Cart and pricing. 61 of the last 200 changes touched both.

Search changed alone in 38 of 40. That boundary is right.`},
			recap:   "Finding out where the boundaries between the services should be. Next: draw cart and pricing as one, and see what gets simpler.",
			settled: "Cart and pricing belong together, and search stands alone.",
		}},
		{"work", "Search index owner", "backlog", closed("magpie", "Search calls the catalog for products on every query. With its own copy it could stop. What do I have to decide first?", "How stale that copy may be. Search would own it.", 5)},
		{"work", "Canary analysis", "backlog", talk{}},
		{"work", "Atomic audit log", "done", closed("daybook", "Is an audit log with gaps worth anything? If not, we can't write it async, however much faster that makes a save.", "No, it proves nothing. Write the entry in the same transaction as the change.", 10)},
		{"work", "Postgres sessions", "done", closed("latchkey", "Everyone reaches for Redis to keep sessions, and I'd rather not run one more thing. Can the database we have take it?", "Yes: it's one indexed read per request. Redis would be one more system that can be down.", 27)},

		// Personal.
		{"personal", "Cert renewal jitter", "active", talk{
			label: "C4 - cert renewal", state: "working", model: fable, dir: "evergreen", branch: "main", ago: 280 * s,
			you: "A coordinator that hands out renewal slots keeps the nodes from stampeding. It's also one more thing they all depend on. Can they spread out on their own?",
			steps: []any{`Not with random jitter alone. Whether gossip with their neighbors helps, I'm still measuring. This is 200 nodes that each renew a certificate once an hour, simulated:

| Who picks the time | Busiest minute | Needs |
|---|---|---|
| Each node, with random jitter | 2.5 x average | nothing |
| A coordinator hands out slots | 1.2 x average | every node reports to it |
| The nodes, by gossip | still measuring | each hears a few others |

- **Observed:** the coordinator is as even as 200 nodes in 60 minutes can be.
- **Observed:** random jitter evens out over 15 minutes, to 1.15 x average.
- **Inferred:** wherever something hears from every node, gossip can't win.

So a coordinator wins wherever there can be one. What's left for gossip is the case without: nodes that can't all reach one place, or must not depend on it.`, step{"go run ./cmd/simulate -partition 0.33", "Simulate gossip with a third of the nodes cut off"}},
			recap:   "Deciding whether the nodes or a coordinator pick the renewal times. Next: compare the three gossip runs.",
			settled: "Wherever something hears from every node, a coordinator wins. What's left for gossip is the case without one.",
			workers: []sessions.Worker{
				w.runs("Sonnet 5.6", "Let each node hear 4 others, then 8", 90),
				w.runs("Sonnet 5.6", "Let 50 nodes join halfway", 160),
				w.runs("Opus 5.6", "Take the coordinator away halfway", 230),
			},
		}},
		{"personal", "MCP fact checker", "active", talk{
			label: "A8 - mcp fact checker", state: "idle", model: opus, dir: "truthy", branch: "main", ago: 2300 * s,
			you: "I abstracted the vendor instead of the capability. That's why Anthropic doesn't fit. Where are judging and embeddings actually coupled?",
			steps: []any{step{"rg -n 'provider\\.' --type go", "Find every use of the provider interface"}, `In the interface, the config, and both validation handlers: they embed the claim to search the spec, then judge it, all through one client. Ingest and search only embed.

| Interface for | Is a second one real? | So |
|---|---|---|
| Judging a claim | yes, two are started | one of its own |
| Text to vectors | yes, on the roadmap | one of its own |
| The vector store | no | none, plain code |

An interface with one implementation is a guess about the second. So the design is two small ones for the providers, and none for the store. Then a provider that can only judge claims fits, which today's interface rules out.`},
			recap: "Making the fact checker work with more than one model provider. Next: split the interface, then finish one of the two stubs.",
		}},
		{"personal", "Incident MCP tools", "active", talk{
			label: "A9 - incident tools", state: "idle", model: fable, dir: "firewatch", branch: "main", ago: 2900 * s,
			you: "Small tools let an agent improvise. That's fine for reading logs, and not for touching production. Where does the line go?",
			steps: []any{`Right there. Reading is safe in any order, so it can stay in small steps, and the agent combines them as it likes. These are the two shapes that I sketched:

| | Small steps | One goal, in phases |
|---|---|---|
| Who keeps the order | the agent | the server |
| A new kind of incident | combine the steps | change the server |
| Check before a risky step | each agent remembers | in one place |

What changes production belongs in the phases. There the server keeps the order, and the check is in one place that no agent can forget.`},
			recap:   "Designing tools with which an agent can handle an incident. Next: write the phases, and what each has to show before the next starts.",
			settled: "Reading stays in small steps. What changes production goes through the phases.",
		}},
		{"personal", "Go HTTP blog series", "waiting", talk{
			label: "F4 - go posts", state: "idle", model: fable, dir: "blog-drafts", ago: 7400 * s,
			you: "Middleware, adapters and the router share one shape. That's its own post on composition. If I split there, does Post 1 still stand alone?",
			steps: []any{`Yes, if it stops where ServeMux calls the handler. How a plain function becomes a handler belongs in Post 2.

Post 2 then shows how an endpoint gets there, in four moves:

1. **Plug in:** anything with one method can be a handler.
2. **Adapt:** a plain function becomes one.
3. **Wrap:** a handler around a handler adds logging or a check.
4. **Dispatch:** the router picks one by its path, and is a handler itself.`},
			recap: "Explaining how a Go endpoint reaches the server. Next: compare the output in the second post with what its program prints.",
		}},
		{"personal", "Restore-first backups", "waiting", talk{
			label: "F5 - backups", state: "idle", model: sonnet, dir: "backup-notes", ago: 10800 * s,
			you: "Every backup tool brags about how fast it backs up, and I don't care. Show me the kind that gets a single file back, from any day.",
			steps: []any{`Deduplicated snapshots: any day, any file. I compared the tools by how they restore, and two kinds don't make it:

- **A mirror** replicates a deletion just as faithfully.
- **A disk image** brings back everything, but not one file.

I made the laptop's key append-only: it can add snapshots and can't delete any. Whoever gets into the laptop doesn't get the backups too.`},
			recap:   "Choosing a backup by how well it restores. Next: restore on a machine that has never seen the backup.",
			settled: "Deduplicated snapshots. A mirror is out: it replicates a deletion just as faithfully.",
		}},
		{"personal", "Homelab: k3s or not", "backlog", talk{
			label: "G2 - homelab", state: "idle", model: sonnet, dir: "homelab", branch: "main", ago: 28 * hour,
			you:     "What would a k3s cluster even protect, if all my data sits on one NAS? Three nodes would be more fun, I know.",
			steps:   []any{`The part that's easy to replace. A cluster survives losing a node, and your data is on that one NAS either way. One box is enough.`},
			recap:   "Deciding whether the homelab needs to be a cluster. Next: write down how to rebuild the one box from nothing.",
			settled: "One box. All the data was on one NAS anyway.",
		}},
		{"personal", "Go for C programmers", "backlog", talk{
			label: "G3 - go for c programmers", state: "idle", model: fable, dir: "from-c-to-go", branch: "main", ago: 50 * hour,
			you: "C programmers know 'it worked when I ran it' proves nothing. Every card needs the Go spec line and runnable proof. Which ones fail that bar?",
			steps: []any{`Slice growth, loop variables and escape analysis. Growth can be counted but not predicted, the loop variable's proof showed nothing, and escape analysis isn't in the spec.

The build runs every program. A claim that its program does not show is cut, however sure I am of it. One has been reworded for that already.`},
			recap: "Writing down which habits from C are wrong in Go, with a proof for each. Next: the chapter on concurrency.",
		}},
		{"personal", "QMK split layout", "backlog", closed("keymaps", "I keep three keymaps for one split keyboard, one per OS. Can one layout do it?", "Yes: one layer for the modifiers that differ, switched by a key. Everything else was the same already.", 11)},
		{"personal", "Photo restore test", "done", closed("homelab", "The photo server has the only organized copy of my photos. What do I back up so that a restore isn't a re-import?", "The library folder and the database dump, together. The dump alone restores albums that point at nothing.", 7)},
		{"personal", "ZFS on the NAS", "done", closed("homelab", "Which filesystem notices a disk that silently corrupts my photos? One that dies is easy, I just replace it.", "One that checksums what it reads. A scrub found a disk that was flipping bits without a single I/O error.", 13)},
		{"personal", "Dotfiles per host", "done", closed("dotfiles", "I have a branch per machine, and every fix has to be cherry-picked into all of them. The differences are small. Where else could they live?", "In a file per machine, on one branch. The three branches never have to meet again.", 18)},
		{"personal", "Static blog deploy", "done", closed("inkwell", "My blog only has a server because of the comments. Can I get rid of it?", "Yes. Build on push, and make the comments links to a mail thread. Then there's no server to patch.", 25)},

		// Sessions of no project.
		{"", "", "", talk{
			label: "A7 - arm64 runner flakes", state: "idle", model: sonnet, dir: "boiler-room", branch: "main", ago: 2600 * s,
			you: "The integration suite fails about one run in ten, and only on the arm64 runners. Is it the tests or the runners?",
			steps: []any{step{"gh run list -w integration -s failure -L 150", "List the failed integration runs"}, `The runners. All 14 failures in the last 150 runs were on the same two hosts, and both had a full disk from the Docker layer cache when it happened. On a clean arm64 box the suite passes 200 times out of 200.

I added a prune step before the suite. It costs 20 seconds a run.`},
			recap: "Finding out why the integration suite flakes on arm64. Next: watch the next 50 runs.",
		}},
		{"", "", "", talk{
			label: "D5 - golangci-lint bump", state: "idle", model: haiku, dir: "till-lint", branch: "lint", ago: 6100 * s,
			you: "Bump golangci-lint to the latest and tell me what it newly complains about. Don't fix anything yet.",
			steps: []any{step{"golangci-lint run ./... | ./tools/by-linter", "Count the new findings by linter"}, `Bumped. 212 new findings, and 190 of them are one linter: it now flags a copy of the loop variable that Go no longer needs. Those are safe to autofix.

The other 22 are real: 9 errors that nobody checks, and 13 contexts that are never cancelled.`},
			recap: "Upgrading the linter without a week of noise. Next: autofix the 190, then go through the 22 by hand.",
		}},
		{"", "", "", talk{
			label: "E4 - staging p99", state: "idle", model: sonnet, dir: "slipway", branch: "main", ago: 9000 * s,
			you: "p99 on staging doubled since Tuesday, and prod is fine. Same build. What's different?",
			steps: []any{step{"kubectl top pods -n api --containers", "Compare the CPU of the API pods with their limits"}, `The node pool. Staging moved to the smaller instance type on Tuesday, and the API pods now land 3 to a node instead of 2. CPU throttling on those pods went from 2% to 31%. Nothing in the build changed.

Either raise the CPU limit, or drop the limit and keep the request.`},
			recap: "Explaining why staging got slow on the same build. Next: decide whether staging should match prod's instance type.",
		}},
		{"", "", "", talk{
			label: "F6 - pgbouncer pool size", state: "idle", model: opus, dir: "pgbouncer", branch: "pools", ago: 14000 * s,
			you: "We hit max_connections again last night. Before I just raise it: what should the PgBouncer pool sizes actually be?",
			steps: []any{`Smaller than they are. 40 pods with a pool of 25 each is 1,000 server connections, against a limit of 500.

In transaction mode a pod needs about 4: the busiest one held 3 at once over the last week. A pool of 6 per pod leaves headroom, and adds up to 240.

Raising max_connections would only move the cliff.`},
			recap: "Sizing the connection pools so that the database stops running out. Next: roll the new pool size out to one deployment first.",
		}},
	}
}
