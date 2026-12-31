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
			label: "A1 - postgres queue", state: "done", model: opus, dir: "pgqueue", branch: "main", ago: 90 * s,
			you: "Which one can lose a job, Postgres or Kafka? Our orders are in Postgres already, so that is where I would put the queue.",
			steps: []any{`Kafka can, and so can a separate Postgres. I killed the service 1,000 times during checkout: a queue outside the orders database left 7 orders without their job, and one inside it none.

| Queue lives in | Order and job | What it commits you to |
|---|---|---|
| The orders database | saved together | the queue moves when orders move |
| A separate Postgres | job can be lost | a relay, see below |
| Kafka | job can be lost | the same relay, and running Kafka |

The loss can be prevented: save the job beside the order, and have a relay copy it out. That is a queue in the orders database again, plus the relay.

I recommend the first. The part that is hard to undo is Enqueue(tx, job): every caller passes its transaction, and no outside queue can honor that.

May an order exist without its job? If not, the queue has to live in the orders database, and it moves when orders move.`},
			recap:   "Deciding if Postgres can be your job queue, before you add Kafka. Next: decide who counts the attempts of a job that keeps failing.",
			settled: "SKIP LOCKED gives each job to one worker. LISTEN/NOTIFY is out as the only signal: a worker that is not connected never hears about the job.",
			workers: []sessions.Worker{
				w.runs("List the callers that have no transaction to pass", 180),
			},
		}},
		{"research", "WASM plugins", "active", talk{
			label: "A2 - wasm plugins", state: "done", model: fable, dir: "plugins", branch: "main", ago: 200 * s,
			you: "I was leaning to processes, because WASM starts slowly. But we can compile at upload, and not at the first call. Does the start time still decide it?",
			steps: []any{`No. Compiled at upload, WASM starts in 0.3 ms, and a process in 11 ms:

| A plugin runs as | Starts in | Can reach |
|---|---|---|
| WASM, compiled at first call | 84 ms | only the functions you hand it |
| WASM, compiled at upload | 0.3 ms | only the functions you hand it |
| A process of its own | 11 ms | whatever the system lets it |

What decides is the last column. With WASM the list of functions is the whole contract with the people who write plugins. You can add to it, but never take away.

` + "```sh\ngit commit -m 'Add cold start numbers'\n```"},
			recap:   "Choosing how to run plugins that customers write: as WASM inside your process, or as processes. Next: commit, then draft the first five functions that a plugin gets.",
			settled: "A plugin reaches only the functions that you hand it. The start time no longer decides.",
		}},
		orderHistory(w),
		{"research", "Vector search", "active", talk{
			label: "A3 - vector search", state: "error", model: opus, dir: "vectors", branch: "access", ago: 900 * s,
			you: "Postgres can search by meaning, so a search service has to earn its place. I expected it to find better articles. Does it?",
			steps: []any{`No. For 100 real questions, both designs return the same first article 94 times.

What differs is what a copy costs:

- **Vectors in Postgres, beside the articles.** A deleted article is gone from search in the same moment. Search shares the database with everything else.
- **A search service.** It scales on its own. A deleted article can still be found until the copy catches up, and so can one that a reader may no longer see.

I am writing the second case as a test: take a reader's access away, and search at once.`},
			asks:    "API Error: 529 Overloaded",
			recap:   "Deciding where search by meaning lives: in the database that has the articles, or in a service with a copy. Next: test what a reader finds right after losing access.",
			settled: "Both designs find the same first article 94 times in 100. What differs is how old a copy may be.",
		}},
		{"research", "Webhooks", "active", talk{
			label: "A4 - webhooks", state: "idle", model: sonnet, dir: "webhooks", branch: "main", ago: 3700 * s,
			you: "How do we stop depending on a customer's server? We push every event and try again for a day, and after that it is gone.",
			steps: []any{step{"go test ./events -run Resume", "Stop a reader and let it resume"}, `Keep a list of events, and let them read it from where they stopped. Nobody misses one, and you store no state for anyone. Today you keep a queue for every customer, and "delivered" depends on their server.

They still want to hear of an event at once. Both together give them that: the push says only "there is something new", and the list is what counts.`},
			recap:   "Deciding who is responsible for an event that a customer missed. Next: decide how long the list goes back.",
			settled: "The list of events is what counts. The push only says that there is something new.",
		}},
		{"research", "Too many requests", "active", talk{
			label: "B6 - too many requests", state: "working", model: sonnet, dir: "overload", branch: "main", ago: 310 * s,
			you: "A limit for each client is no use here: the overload is many clients at once, not one greedy one. So who refuses, the front door or each service?",
			steps: []any{`The front door, once callers mark what can wait. Without the mark, neither can do it well:

- **The front door** can refuse cheaply, but does not know a checkout from a page view.
- **Each service** knows what matters, but by then the work has started.`, step{"go run ./replay -load 2", "Replay the busiest hour at twice the load"}},
			then: `I replayed the busiest hour of last month at twice the load. Half of the requests have to be refused, whoever decides.

| Who refuses | Checkouts refused | Page views refused |
|---|---|---|
| Nobody: first come, first served | 1 in 2 | 1 in 2 |
| Each service for itself | 1 in 8 | 5 in 8 |
| The front door, by the mark | none | 2 in 3 |

The last one saves every order. It does so by showing an error page to people who only look around.

May visitors be turned away so that every checkout gets through? If not, half of the orders fail along with the page views.`,
			recap:   "Deciding which part of the system refuses work when there is too much. Next: write the rule for who may call a request urgent.",
			settled: "Callers mark what can wait, and the front door refuses that first. A limit for each client is out.",
		}},
		{"research", "Passkey recovery", "waiting", talk{
			label: "B1 - passkeys", state: "done", model: opus, dir: "passkeys", branch: "main", ago: 2700 * s,
			you: "Synced passkeys survive a lost phone, so that case is covered. The one that worries me is the only device, gone. Can support be the way back in?",
			steps: []any{`Not as the only way. Whoever can recover an account owns it, and a support desk can be talked into it.

| Way back | Works without support | Who else gets in |
|---|---|---|
| A second passkey | if they made one | nobody without that device |
| A printed code | if they kept it | whoever finds the paper |
| The support desk | no | whoever talks the desk into it |

I wrote up the first two as a proposal: ask for a second passkey at the third sign-in, and offer the code to whoever skips it.`},
			recap:   "Choosing how people get back in after they lose a passkey. Next: write what support may do when both are lost.",
			settled: "The support desk is out as the only way back in.",
		}},
		{"research", "eBPF tracing", "waiting", talk{
			label: "B2 - ebpf tracing", state: "idle", model: sonnet, dir: "tracing", branch: "main", ago: 4100 * s,
			you: "What does the kernel miss? It already sees every call between our services, and I don't want a tracing library in all 14.",
			steps: []any{`Whose order a call was for. It also loses the thread once a queue is in between. The rest you get from a small program in the kernel, and none of the services had to change.

So it is not either one or the other:

1. The kernel draws the map: who calls whom, how often, how long.
2. One ID that every service passes on ties a request together. That is 2 lines in the shared client, not a library in each service.`},
			recap:   "Finding out how much you can see from the kernel, without changing the services. Next: pass the ID through the queue.",
			settled: "The kernel draws the map, and one ID that every service passes on ties a request together.",
		}},
		{"research", "Shared library", "waiting", talk{
			label: "B3 - shared library", state: "idle", model: fable, dir: "sharedlib", branch: "main", ago: 5400 * s,
			you: "One team changes the address library and six services upgrade, so that isn't sharing. How much of it do all six really need?",
			steps: []any{`Little: the shape of an address, and how to check a postal code. The rest is six opinions in one package. Of its last 40 changes, 31 were for one service, and the other five had to upgrade anyway.

I drafted a split: 90 lines would stay shared, and each service would get its own copy of the rest. The copies would drift apart, and here that is the point.`},
			recap:   "Deciding what the services should share as code, and what each should own. Next: move one service first, and see what it misses.",
			settled: "90 lines stay shared, and each service gets its own copy of the rest.",
		}},
		{"research", "API versions", "waiting", talk{
			label: "C1 - api versions", state: "idle", model: opus, dir: "versions", branch: "main", ago: 3 * hour,
			you: "I'd rather not run two versions, even if a second one would let us fix our bad names. What can we still change in one?",
			steps: []any{`You can add a field at any time. None is removed, and none changes its meaning.

A second version looked cleaner, until I counted: each one that is live needs all the tests again, and nobody ever moves off the old one on their own.

The price of additions: a mistake in a name stays. You have two already, and both are documented as what they are.`},
			recap:   "Deciding how the public API changes without breaking anyone. Next: a check in review that fails when a field goes away.",
			settled: "One version, and only additions.",
		}},
		{"research", "Workflow engine", "backlog", talk{
			label: "C3 - workflow engine", state: "idle", model: sonnet, dir: "workflows", branch: "main", ago: 26 * hour,
			you: "A status column and a job that looks for stuck rows. That smells like a workflow engine we wrote by accident. Time for a real one?",
			steps: []any{`Not yet. You did write one, with 11 places that move an order on. Naming those 11 steps in one file gets you most of what a real one would.

An engine would keep the order of the steps in one place, and it would own them: a workflow that is half done still follows the old steps, so the old code has to stay until the last one ends.`},
			recap:   "Deciding whether to adopt a workflow engine or keep the status column. Next: come back when a second process needs the same.",
			settled: "Not yet: naming the 11 steps in one file gets you most of it.",
		}},
		{"research", "Model evals", "backlog", talk{}},
		{"research", "Time zones", "backlog", talk{}},
		{"research", "Data exports", "backlog", talk{}},
		{"research", "Streaming replies", "backlog", closed("streaming", "One stream for each reply is the simple design, and I want to keep it. What breaks it?", "A client that reconnects. Then somebody has to remember what it already got.", 6)},
		{"research", "Plugin permissions", "backlog", closed("pluginperms", "Asking for everything at install is one dialog and done. It also teaches people to click yes. Is first use better?", "Yes, it shows what the access is for. Asking at install is a promise about everything that a plugin might do later.", 8)},
		{"research", "GraphQL or REST", "done", closed("graphql", "Talk me out of GraphQL. The home screen could ask for exactly what it needs, but we only have one client.", "GraphQL pays off when many clients need different fields, and you have one. Take REST, with one endpoint for the home screen.", 9)},
		{"research", "IDs for new tables", "done", closed("ids", "Random IDs scatter new rows all over the table. IDs that start with the time keep them together. What do they give away?", "When a row was made. That matters for invites, so they keep random ones. The other new tables get IDs that start with the time.", 12)},
		{"research", "SQLite in the app", "done", closed("sqlite", "Why do our customers share a database, when none of them ever needs another one's data?", "No good reason. With one file for each customer, it can be moved, deleted and restored alone, and no query can cross two customers.", 14)},

		// Work.
		{"work", "Orders service", "active", talk{
			label: "A5 - orders service", state: "done", model: opus, dir: "orders", branch: "seam", ago: 300 * s,
			you: "I want orders out of the shop in steps, not in a rewrite. That only works if most of the shop just reads them. Does it?",
			steps: []any{`Yes. 43 places in the shop touch the order tables directly, and 31 of them only read:

| Part of the shop | Read | Write |
|---|---|---|
| Checkout | 6 | 5 |
| Customer pages | 9 | 3 |
| Shipping | 7 | 4 |
| Reports | 9 | 0 |

The steps:

1. **One door.** All 43 go through one interface, still inside the shop.
2. **Reads move.** The new service answers them from the same tables, and its answers are compared with the old ones for two weeks.
3. **Writes move.** The service owns the tables, and nobody else touches them.
4. **The old path goes.**

| Step | Way back |
|---|---|
| 1 and 2 | one deploy |
| 3 | none: from then on, new orders exist only in the service |

Payments can stay where they are for now: they share 6 tables with orders.

Shall I go ahead with steps 1 and 2? Both can be undone. Step 3 cannot, so I come back before it with two weeks of compared answers.`},
			recap:   "Moving orders out of the shop into a service, step by step. Next: put the 12 places that write behind the door first.",
			settled: "Payments stay in the shop: they share 6 tables with orders.",
			workers: []sessions.Worker{
				w.runs("Draft the interface for the one door", 120),
				w.runs("Write the check that compares the answers", 240),
			},
		}},
		{"work", "Event format", "active", talk{
			label: "A6 - event format", state: "working", model: fable, dir: "eventlog", branch: "contract", ago: 130 * s,
			you: "One repo writes this log and another one reads it. The version number is supposed to keep them honest. Why didn't it?",
			steps: []any{`Nothing made anyone raise it. Three fields changed, the format stayed at version 1, and the reader skipped them. The weekly report was wrong for 5 weeks.

| Contract | Two languages | Costs |
|---|---|---|
| A shared package | no | a release for each change |
| A sample log in both | yes | a check that the copy is not stale |
| An endpoint | yes | a new public route |

I recommend the sample, and am trying it now. The repo that writes the log would own it: it knows first when something changes, and its tests can fail before the reader does.`, step{"go test ./eventlog -run Sample", "Check that the sample is not stale"}},
			recap:   "Keeping two repos in step on one log format. Next: change a field on purpose, and see which test fails.",
			settled: "The repo that writes the log owns the format, and a sample of the log is in both.",
			workers: []sessions.Worker{
				w.runs("Make the sample log in the writer's tests", 140),
				w.runs("Read the sample in the reader's tests", 150),
			},
		}},
		{"work", "Customer records", "active", talk{
			label: "D3 - customer records", state: "idle", model: sonnet, dir: "customers", branch: "main", ago: 5100 * s,
			you: "Sales, the shop and shipping each keep their own customer, and people keep asking for one record. I think they mean three different things. Do they?",
			steps: []any{step{"go test ./customers/match", "Match 5,000 records by ID"}, `Yes: who pays, who signs in, and who gets the parcel. Each of the three tables is right.

One record for all three does not hold up: it would have 70 fields, of which each team fills 20, and nobody could say when it is complete.

What works is three records that share only an ID, with one owner for each.`},
			recap:   "Deciding whether three teams can share one customer record. Next: find out who may change the shared ID.",
			settled: "Three records that share only an ID. One record for all three is out.",
		}},
		{"work", "Feature flags", "waiting", talk{
			label: "D4 - feature flags", state: "idle", model: sonnet, dir: "flags", branch: "main", ago: 3300 * s,
			you: "If the flag service goes down and takes us with it, we built it wrong. Give me the rules that make sure nothing waits for it.",
			steps: []any{`Three rules, and each has a test:

1. A service starts while the flag service is down, with the flags that were built into it.
2. The code that reads a flag never goes over the network.
3. A flag that nobody has changed for 90 days shows up in review, to be removed.

I recommend leaving one feature out: flags that depend on other flags. Nobody could say what a customer would then see.`},
			recap:   "Designing flags so that the service that sets them can fail. Next: move the two oldest flags over.",
			settled: "Nothing may wait for the flag service. Flags that depend on other flags are out.",
		}},
		{"work", "Service boundaries", "backlog", talk{
			label: "E3 - service boundaries", state: "idle", model: sonnet, dir: "boundaries", branch: "main", ago: 30 * hour,
			you: "Two services that always change together have the line between them in the wrong place. Go through our history and tell me which ones.",
			steps: []any{`Cart and prices. 61 of the last 200 changes touched both.

Search changed alone in 38 of 40. That one is right.`},
			recap:   "Finding out where the lines between the services should be. Next: draw cart and prices as one, and see what gets simpler.",
			settled: "Cart and prices belong together, and search stands alone.",
		}},
		{"work", "Search service", "backlog", closed("searchsvc", "Search asks the shop for its products every time. With its own copy it could stop. What do I have to decide first?", "How old that copy may be. Search would own it.", 5)},
		{"work", "Price rules", "backlog", talk{}},
		{"work", "Audit log", "done", closed("audit", "Is an audit log with a gap worth anything? If not, we can't write it after the change, however fast that makes a save.", "No, it proves nothing. Write the entry in the same transaction as the change.", 10)},
		{"work", "Session store", "done", closed("sessionstore", "Everybody reaches for a second system to keep sessions, and I would rather not run one. Can the database we have take it?", "Yes, it is one read for each request. A second system would be one more that can be down.", 27)},

		// Personal.
		{"personal", "Renewal times", "active", talk{
			label: "C4 - renewal times", state: "working", model: fable, dir: "renewals", branch: "main", ago: 280 * s,
			you: "A center that hands out slots keeps the nodes apart. It is also one more thing they all depend on. Can they do it among themselves?",
			steps: []any{`Not by waiting a random time. If it helps them to ask their neighbors, I am still measuring. These are 200 nodes that each renew a certificate once an hour, simulated:

| Who decides when a node acts | Busiest minute | Needs |
|---|---|---|
| Each node waits a random time | 2.5 x average | nothing |
| A center hands out the slots | 1.2 x average | every node reports to it |
| The nodes, with their neighbors | being measured | each hears a few others |

- **Observed:** the center is as even as 200 nodes in 60 minutes can be.
- **Observed:** random waiting evens out over 15 minutes, to 1.15 x average.
- **Inferred:** where something hears from every node, the peers cannot win.

So a center wins wherever there can be one. What is left for the peers is the one without: nodes that cannot all reach one place, or must not depend on it.`, step{"go run ./simulate -lost 0.33", "Simulate the peers with a third of the nodes cut off"}},
			recap:   "Deciding if peers or a center pick the times. Next: compare the three runs of the peers.",
			settled: "Where something hears from every node, a center wins. What is left for the peers is the case without one.",
			workers: []sessions.Worker{
				w.runs("Let each node hear 4 others, then 8", 90),
				w.runs("Let 50 nodes join halfway", 160),
				w.runs("Take the center away halfway", 230),
			},
		}},
		{"personal", "MCP fact checker", "active", talk{
			label: "A8 - mcp fact checker", state: "idle", model: opus, dir: "factcheck", branch: "main", ago: 2300 * s,
			you: "I abstracted the vendor instead of the capability. That's why Anthropic doesn't fit. Where are judging and embeddings actually coupled?",
			steps: []any{`In the interface, the config, and both validation handlers: they embed the claim to search the spec, then judge it, all through one client. Ingest and search only embed.

| Interface for | Is a second one real? | So |
|---|---|---|
| Judging a claim | yes, two are started | one of its own |
| Text to vectors | yes, on the roadmap | one of its own |
| The store of the vectors | no | none, plain code |

An interface with one implementation is a guess about the second. So the design is two small ones for the providers, and none for the store. Then a provider that can only judge claims fits, which today's interface rules out.`},
			recap: "Making the fact checker work with more than one model provider. Next: split the interface, then finish one of the two stubs.",
		}},
		{"personal", "Incident tools", "active", talk{
			label: "A9 - incident tools", state: "idle", model: fable, dir: "incidents", branch: "main", ago: 2900 * s,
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
		{"personal", "Go posts", "waiting", talk{
			label: "F4 - go posts", state: "idle", model: fable, dir: "posts", branch: "main", ago: 7400 * s,
			you: "Middleware, adapters and the router share one shape. That's its own post on composition. If I split there, does Post 1 still stand alone?",
			steps: []any{`Yes, if it stops where ServeMux calls the handler. How a plain function becomes a handler belongs in Post 2.

Post 2 then shows how an endpoint gets there, in four moves:

1. **Plug in:** anything with one method can be a handler.
2. **Adapt:** a plain function becomes one.
3. **Wrap:** a handler around a handler adds logging or a check.
4. **Dispatch:** the router picks one by its path, and is a handler itself.`},
			recap: "Explaining how a Go endpoint reaches the server. Next: compare the output in the second post with what its program prints.",
		}},
		{"personal", "Backup tools", "waiting", talk{
			label: "F5 - backups", state: "idle", model: sonnet, dir: "backups", branch: "main", ago: 10800 * s,
			you: "They all brag about how fast they save, and I don't care. Show me the kind that gets one file back, from any day.",
			steps: []any{`Snapshots that share what did not change. Any day, any file. I compared them by how they restore, and two kinds are not enough:

- **A mirror** copies a deletion as faithfully as a photo.
- **The fastest tool** can bring back everything, but not one file.

Your laptop can add snapshots and cannot delete any. Whoever gets into the laptop does not get the backups as well.`},
			recap:   "Choosing a backup by how well it restores. Next: restore on a machine that has never seen the backup.",
			settled: "Snapshots that share what did not change. A mirror is out: it copies a deletion as faithfully as a photo.",
		}},
		{"personal", "Homelab", "backlog", talk{
			label: "G2 - homelab", state: "idle", model: sonnet, dir: "homelab", branch: "main", ago: 28 * hour,
			you:     "What would a cluster even protect, if all my data is on one disk box? Three machines would be more fun, I know.",
			steps:   []any{`The part that is easy to replace. It survives the loss of a machine, and your data is on that one box either way. One machine is enough.`},
			recap:   "Deciding whether the homelab needs to be a cluster. Next: write down how to rebuild the one machine from nothing.",
			settled: "One machine. All the data was on one disk box anyway.",
		}},
		{"personal", "Go for C programmers", "backlog", talk{
			label: "G3 - go for c programmers", state: "idle", model: fable, dir: "gospec", branch: "main", ago: 50 * hour,
			you: "C programmers know 'it worked when I ran it' proves nothing. Every card needs the Go spec line and runnable proof. Which ones fail that bar?",
			steps: []any{`Slice growth, loop variables and escape analysis. Growth can be counted but not predicted, the loop variable's proof showed nothing, and escape analysis isn't in the spec.

The build runs every program. A claim that its program does not show is cut, however sure I am of it. One has been reworded for that already.`},
			recap: "Writing down which habits from C are wrong in Go, with a proof for each. Next: the chapter on concurrency.",
		}},
		{"personal", "Recipe format", "backlog", closed("recipes", "Apps come and go, and my recipes should not go with them. So plain text?", "Text with a few marks. It is still a recipe when the app is gone.", 11)},
		{"personal", "Photo library", "done", closed("photos", "A folder puts a photo in one place, and I want it in several. Do I have to give up folders?", "No. Folders by date, and albums as lists of names. A photo is in one place, and in as many albums as you like.", 7)},
		{"personal", "NAS filesystems", "done", closed("nas", "Which filesystem notices a disk that quietly changes my photos? One that dies is easy, I just replace it.", "The one that checks what it reads. It found a disk that was changing photos without an error.", 13)},
		{"personal", "Dotfiles", "done", closed("dotfiles", "I have a branch for each machine, and every fix has to go into all of them. The differences are small. Where else could they go?", "Into a file for each machine, with one branch for all. Three branches never met again.", 18)},
		{"personal", "Static site", "done", closed("site", "My site only has a server because of the comments. Can I get rid of it?", "Yes. Build the site on push, and make the comments links to email. Then there is no server to look after.", 25)},
	}
}
