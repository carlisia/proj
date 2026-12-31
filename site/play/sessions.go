//go:build js && wasm

package main

import (
	"time"

	"github.com/carlisia/rex-proj/internal/sessions"
)

// ofSessions is the world of the board that starts on its sessions, of which one belongs to a
// project. All of it is made up.
func ofSessions(w *world) []entry {
	const s, hour = time.Second, time.Hour
	return []entry{
		{"", "", "", talk{
			label: "A1 - Refund API", state: "done", model: opus, dir: "refunds", branch: "retries", ago: 100 * s,
			you: "Some customers get paid twice, because we send a refund again when it times out. Can we fix that on our side?",
			steps: []any{`No, I tried. After a timeout you cannot know if the refund went through. The payments API has no way to ask, and its docs say:

> Every POST creates a new refund.

| After a timeout, you | The customer gets |
|---|---|
| send it again | sometimes twice the money, as today |
| do not send it again | sometimes nothing, and nobody notices |
| wait for the bank file | the right amount, a day late |

What solves it is one field in their API: a key that you make up for each refund. When the same key comes twice, they answer with the first refund. That is written up for their team, with 3 cases for their tests.

May a refund come a day late? If not, some customers are paid twice, as today, until the payments API changes.`},
			recap: "Stopping refunds that are paid twice. Next: send the proposal to the payments team.",
			workers: []sessions.Worker{
				w.runs("List the refunds that were paid twice this year", 150),
			},
		}},
		{"", "", "", talk{
			label: "A2 - Money type", state: "done", model: fable, dir: "money", branch: "main", ago: 210 * s,
			you: "An amount without its currency is just a number, and our code happily adds those. I want the two to be one type. What breaks?",
			steps: []any{`They are one type now, and the compiler stopped at 64 places. 8 of them added euros to dollars, and no test had noticed:

- **5 in reports**, where only your team saw the wrong sum.
- **3 in refunds**, where a customer got the wrong amount.

Converting is not in it yet. A rate belongs to a day, so whoever converts has to name the day.

` + "```sh\ngit commit -m 'Give every amount its currency'\n```"},
			recap: "Making it impossible to add euros to dollars. Next: commit, then find the refunds that were wrong.",
		}},
		{"", "", "", talk{
			label: "A3 - Permissions", state: "done", model: opus, dir: "permissions", branch: "rules", ago: 330 * s,
			you: "We have 34 roles because every exception became one. What we need is four rules about the data. Does anyone lose access if we switch?",
			steps: []any{`Yes, 5 of 212 people. For the other 207 nothing changes, even though 19 of the 34 roles exist for one person each.

| Who | Can no longer |
|---|---|
| 3 in support | open the orders of teams that they have left |
| 2 in finance | edit orders, which they have not done this year |

May 5 people lose access that they have today? If not, each gets a rule of their own, and four rules become nine.`},
			recap: "Replacing roles that nobody understands any more. Next: run the rules beside the roles for a week, and log where they differ.",
		}},
		{"", "", "", talk{
			label: "A4 - Report queries", state: "error", model: opus, dir: "reports", branch: "views", ago: 840 * s,
			you: "Finance reads our tables directly, so I can't rename a column without breaking a report. Views could stand in between. How many do we need?",
			steps: []any{`4, and 21 of their 23 queries fit them. The views promise what the reports need, and nothing more.

The other two read a column that you want to remove. They need a talk with finance, not a view.

I am now running each report both ways, to compare the sums.`},
			asks:  "API Error: 529 Overloaded",
			recap: "Making the tables yours to change again, without breaking the reports. Next: compare the sums, then agree on the views with finance.",
		}},
		{"", "", "", talk{
			label: "B1 - Schema drift", state: "done", model: opus, dir: "drift", branch: "main", ago: 1500 * s,
			you: "Staging has a column that none of our migrations adds. So the migrations are not the whole truth. Is it in production too, and who fills it?",
			steps: []any{step{"rg -n gift_note services/ jobs/ tools/", "Look for whatever writes the column"}, `Yes, gift_note is in the orders table in production too. None of your services fills it.

- **Verified:** 14% of the orders since 4 November have a value in it.
- **Inferred:** a person or a tool with direct access writes it.
- **Speculative:** it is the gift wrap trial, which started that week.

If that is right, the drift is not the problem. A team needed a field and had no way to ask for one.`},
			recap: "Finding out how a table got a column that no migration adds. Next: decide who may add a column, and how they ask.",
		}},
		{"", "", "", talk{
			label: "B2 - Flaky tests", state: "working", model: fable, dir: "storefront", branch: "clock", ago: 70 * s,
			you: "We run failed tests again until they pass, and that hides something. Is it lots of bad tests, or one thing we keep doing wrong?",
			steps: []any{`Mostly one thing: the code asks for the time wherever it needs it, so a test can only sleep and hope. That is 22 of the 31 tests that fail now and then.

The fix is to pass the clock in from outside, so that a test moves it on by itself.

Running failed tests again is no way out: it hid two real bugs for a month.

Four subagents now change a package each. A fifth looks at the other 9.`, step{"go test -count=200 ./cart", "Run the cart tests 200 times"}},
			recap: "Getting the tests to pass without running them twice. Next: make the build fail when new code asks for the time directly.",
			workers: []sessions.Worker{
				w.runs("Pass the clock into checkout", 40),
				w.runs("Pass the clock into payments", 100),
				w.runs("Pass the clock into email", 190),
				w.runs("Pass the clock into shipping", 220),
				w.runs("Find what the other 9 have in common", 260),
			},
		}},
		{"", "", "", talk{
			label: "B3 - Notifications", state: "working", model: sonnet, dir: "notify", branch: "main", ago: 130 * s,
			you: "Five services send email, and none knows what the others sent. A shared library would only make them look alike. What could hold an email back?",
			steps: []any{`A service. The five would say what happened, "order shipped", and not "send this email". Today each decides alone, and one customer got 9 emails about one order.

The five would lose control over the wording. Before I propose that, I replay last month through it, to see which emails it would have held back.`, step{"go run ./replay -since 30d", "Replay the emails of last month"}},
			recap: "Deciding who decides what a customer hears from you. Next: show the two teams who will not like it what changes for them.",
			workers: []sessions.Worker{
				w.runs("List what each of the five sends", 90),
				w.runs("Find the emails that must never be held back", 170),
			},
		}},
		{"", "", "", talk{
			label: "B4 - Offline edits", state: "working", model: haiku, dir: "offline", branch: "main", ago: 330 * s,
			you:   "Two people edit the same note offline, and both devices must end up the same. The simple rule is that the last change wins. What does it cost?",
			steps: []any{`The other person's edit. How often, I am finding out: 400 real conflicts go through that rule now. Both devices do end up with the same text already.`, step{"go test -run Replay ./merge", "Replay 400 conflicts"}},
			then: `31 edits in 400 real conflicts, and nobody hears about it. I ran two other rules as well, and all three leave both devices with the same text:

| Rule | Edits lost | What people see |
|---|---|---|
| The last change wins | 31 | nothing |
| Keep both, side by side | 0 | two versions, in 1 of 13 conflicts |
| Merge word by word | 0 | sometimes a sentence nobody wrote |

The first is the simplest by far. That choice is yours.

May the app drop an edit without telling anyone? If not, it keeps both versions and asks the person: that is 1 conflict in 13.`,
			recap: "Choosing what happens when two people change the same note offline. Next: count the edits that each rule loses.",
		}},
		{"", "", "", talk{
			label: "C1 - Image upload", state: "idle", model: haiku, dir: "images", branch: "main", ago: 1980 * s,
			you:   "We guess every photo size at upload, and the new home page needs one we never guessed. Should we resize on request instead?",
			steps: []any{`Yes, if the first visitor may wait 0.4 s for each new size. You keep the original, and every other size can be thrown away and made again. The 2 million old photos get the new size the same way.`},
			recap: "Deciding when a photo is resized. Next: limit the sizes that a visitor can ask for.",
		}},
		{"", "", "", talk{
			label: "C2 - Reading list", state: "idle", model: haiku, dir: "reading", branch: "main", ago: 2500 * s,
			you:   "Any reason not to keep my reading list in one file? My devices sync a folder anyway, so it needs no server.",
			steps: []any{step{"go test ./sync", "Add from two devices at once"}, `One: it lost an article the first time that your phone and your laptop both added one. With one file for each article, two devices rarely touch the same one.`},
			recap: "Deciding where a reading list lives when there is no server. Next: mark an article as read on two devices at once.",
		}},
		{"", "", "", talk{
			label: "C3 - One repo or many", state: "idle", model: haiku, dir: "monorepo", branch: "main", ago: 3100 * s,
			you:   "The teams want their own repos so that nobody else can break their part. Find me a way to give them that without the split.",
			steps: []any{`Owners for each folder. A change to a shared type then stays one pull request. With six repos it would be seven, in the right order.`},
			recap: "Deciding whether to split the repo by team. Next: give each folder an owner.",
		}},
		{"", "", "", talk{
			label: "D2 - Cache or index", state: "idle", model: sonnet, dir: "cacheindex", branch: "main", ago: 4400 * s,
			you: "The product list is slow. A cache is the obvious fix, and then we have to remember to empty it everywhere. Is an index fast enough?",
			steps: []any{`Yes: 9 ms, and 2 ms with the cache. The products change in 9 places, and each one that forgets the cache shows an old price. An index is kept right by the database itself.

A cache is worth another look when a page needs more than the database can give. This one takes 3% of its time.`},
			recap: "Speeding up the product list without a second copy to keep right. Next: see what the index costs when products are saved.",
		}},
		{"", "", "", talk{
			label: "D3 - Home sensors", state: "idle", model: sonnet, dir: "sensors", branch: "main", ago: 5900 * s,
			you: "With everything on one hub, a new lamp is one change. And when the hub is down I'm standing in the dark. What should not go through it?",
			steps: []any{step{"go run ./cmd/hub -drop", "Take the hub away and try the switches"}, `The light switches. Keep those direct, and send everything else through the hub.

Sensors that talk to the lights directly work without a hub, and every new lamp means changing every sensor.

With a hub in the middle, a sensor only says "dark in the hall".`},
			recap: "Deciding what in the house may depend on the hub. Next: decide what the heating does without it.",
		}},
		{"", "", "", talk{
			label: "D1 - HTTP caching", state: "idle", model: sonnet, dir: "caching", branch: "main", ago: 3700 * s,
			you:   "The price is good for a minute, the text for days. The browser fetches all of it again anyway. How do I get it to keep the text?",
			steps: []any{step{"curl -sI localhost:8080/items/42", "Check what the browser may keep"}, `Send the price on its own. As one answer, the whole page can only be as fresh as its price. Without it, the page can be kept.`},
			recap: "Deciding what a browser may keep, and for how long. Next: find other parts that age at their own speed.",
		}},
		{"", "", "", talk{
			label: "D4 - Budget app", state: "idle", model: opus, dir: "budget", branch: "main", ago: 6700 * s,
			you: "A transfer was one row, from and to. Now there is one with a fee, and it has three sides. Another column, or is the model wrong?",
			steps: []any{step{"go test ./ledger", "Check that every transfer adds up to zero"}, `The model. Now each transfer is a set of lines that add up to zero. The fee is one more line, and a balance is a sum. A set that does not add up cannot be saved.

It makes the simple case longer: buying a coffee is two lines.`},
			recap: "Finding a data model that survives the second kind of transfer. Next: two currencies in one transfer.",
		}},
		{"", "", "", talk{
			label: "E1 - Notes search", state: "idle", model: haiku, dir: "notes", branch: "main", ago: 2 * hour,
			you:   "The index is only a copy of my notes, so I should be able to delete it. Is anything in there that isn't in the notes?",
			steps: []any{`There was: tags and stars lived in the index alone. Both are in your notes now, as text. So the index can be deleted at any time, and is built again from the notes.`},
			recap: "Searching your notes without a second place that knows things. Next: update the index for one note, and not for all.",
		}},
		{"", "", "", talk{
			label: "E3 - Cron or queue", state: "idle", model: sonnet, dir: "cron", branch: "main", ago: 4 * hour,
			you: "Which of our 12 jobs does a missed run matter for? Those get a queue, and the rest can stay on cron.",
			steps: []any{`One, the export: somebody has to know which day is absent. The other 11 only need cron.

Cron will start the export, and the export puts one job for each missing day in the queue.`},
			recap: "Deciding which jobs have outgrown cron. Next: move the export.",
		}},
		{"", "", "", talk{
			label: "E2 - Test data", state: "idle", model: haiku, dir: "testdata", branch: "main", ago: 3 * hour,
			you: "What does it cost us if each test says what it needs? Today they share one set, and nobody dares to touch it.",
			steps: []any{`Longer tests. In return each can be read alone, and changing one breaks no other. The shared set had grown to 300 rows, and 140 tests read it.

Now each test builds what it needs, and says only what matters to it: "an order that is paid and not shipped". The rest is filled in for it.`},
			recap: "Deciding where tests get their data from. Next: move the checkout tests over, then delete the shared set.",
		}},
		{"", "", "", talk{
			label: "E4 - Undo", state: "idle", model: haiku, dir: "undo", branch: "main", ago: 7 * hour,
			you: "Putting the old state back takes back the other person's change too, so that is no undo for a shared page. What do we store instead?",
			steps: []any{`For every change, the one that reverses it. "Delete" stores what it deleted.

Sending an email has no reverse. Those wait for 10 seconds before they happen, and undo cancels them.`},
			recap: "Finding a way to undo that works with several people on one page. Next: list the actions that have no reverse.",
		}},
		{"", "", "", talk{
			label: "E5 - Family calendar", state: "idle", model: opus, dir: "calendar", branch: "main", ago: 8 * hour,
			you: "I could store \"every Tuesday\" as 52 entries or as one rule. I want the rule, but people skip single days. Does it survive that?",
			steps: []any{`Yes. "Every Tuesday, but not this one" is the rule and an exception to it.

What the rule cannot do alone is "from now on at 5". That ends the old rule and starts a new one, or the past changes too.`},
			recap: "Storing events that repeat, in a way that survives exceptions. Next: move one event of a series to another day.",
		}},
		{"", "", "", talk{
			label: "E6 - Links", state: "idle", model: haiku, dir: "links", branch: "main", ago: 20 * hour,
			you:   "If I send you a link, you should see what I see, but not my column widths. Where's the line?",
			steps: []any{`Between what you see and how you like to see it. The filter, the page and the open order go into the URL. How wide a column is stays in the browser.`},
			recap: "Deciding which state of a page belongs in its URL. Next: move the filters over.",
		}},
		{"", "", "", talk{
			label: "F1 - Error codes", state: "idle", model: opus, dir: "errors", branch: "main", ago: 26 * hour,
			you: "A caller only wants to know what to do next, and we give it 212 codes for what went wrong. How many would do?",
			steps: []any{`14, such as "try again later", "correct this field" and "sign in again". Of the 212, the callers handled three.

What went wrong in detail is in the text beside the code. That is for people, and no program may depend on it.`},
			recap: "Choosing error codes that a caller can act on. Next: map the 212 old codes to the 14.",
		}},

		// Its neighbors, which have no session open.
		{"research", "Read receipts", "backlog", talk{}},
		{"research", "Search in two languages", "backlog", closed("languages", "People here search in one language and read in the other. Two indexes would keep the two apart. Does one index for both work?", "Yes, with the words of both in it.", 5)},
		orderHistory(w),
		{"research", "Rules engine", "waiting", closed("rules", "I'd love to hand support the rules, so that they stop asking us for every change. How much can I give away?", "The numbers in the rules, and not the rules. A rule that needs a test stays in the code.", 4)},
		{"research", "Long requests", "done", closed("tickets", "What do we answer when a request runs for minutes? A longer timeout only hides the problem.", "A ticket, at once. The caller comes back with it for the result.", 8)},
		{"work", "Gift cards", "backlog", closed("giftcards", "A gift card looks like a discount at checkout, but somebody has already paid for it. So where does it belong?", "With the payments, and not with the prices. It is money that you owe.", 6)},
		{"work", "Invoice numbers", "done", closed("invoices", "When does an invoice get its number? We throw drafts away all the time, and the numbers can't have gaps.", "When it is sent, and not when it is drafted. A draft that is thrown away then leaves no gap.", 15)},
		{"personal", "Music library", "done", closed("music", "Where do playlists live if they should outlast the player? I change players more often than I change music.", "As text beside the files. The player can change, and the lists stay.", 19)},
	}
}

// orderHistory is the project that both worlds have, with its session at work.
func orderHistory(w *world) entry {
	const s = time.Second
	return entry{"research", "Order history", "active", talk{
		label: "B5 - order history", state: "working", model: opus, dir: "history", branch: "events", ago: 240 * s,
		you: "The tables say how an order stands, never how it got there. I need both. Can a history sit beside them, or does it have to replace them?",
		steps: []any{`It can sit beside them, and I am trying that now: the tables stay the truth, and the history is written in the same transaction. It answers what you cannot answer today: who changed the address, and what the price was before.

It costs you in one place, and for good: an event that is stored keeps its shape. After three versions of "order placed", every reader has to understand all three.`, step{"go test ./history", "Rebuild 1,000 orders from their history"}},
		recap:   "Deciding whether orders are stored as a list of events or as rows with a history. Next: see which questions the history cannot answer.",
		settled: "The tables stay the truth while a history beside them is tried.",
		workers: []sessions.Worker{
			w.runs("Collect the questions support asks about orders", 200),
			w.runs("Write the same feature on events alone", 340),
		},
	}}
}
