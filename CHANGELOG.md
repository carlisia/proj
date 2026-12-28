# Changelog

What changes for someone who uses `proj`. The section of a version is the text of its GitHub release.

## Unreleased

### Added

- **When a project was done:** moving a card to `Done` notes the time in the project's `README.md`, as the property `finished`, and moving it out again blanks the property. A project that never was done gets none. A day that you type there yourself, such as `finished: 2026-03-04`, is read too.
- **The model on a row:** a row of the sessions list names the session's model in a column of its own, before the folder and branch: in lower case (`fable 5.2`) and in a dim red, so that it takes little of the row. The detail and a project's card name the model the same way, where they had `Fable 5.2` in a full red. The list is wider for it, and the detail is there from 118 columns.
- **A session at rest with workers:** on the sessions list and in the detail, a session that does not work itself while a task of it does has a faint dot that goes up and down before the count of its tasks, as in `. & 2` on its row and `. 2 running` in the detail. Its own mark and its group stay as they are.
- **Background tasks:** a card lists what its session still runs in the background, such as a dev server, on lines that start with `&`.
- **Branch:** a session's card names the git branch beside its folder, as in `proj/ @ main`, and `/` finds a card by it.
- **What a session is about:** the card of a session whose turn is over leads with the first sentence of Claude Code's newest recap of it, however far back in the session that is, and shows the recap's next step as `Next: ...` until Claude says or does something more. `/` finds a card by either. A recap is only shown: it changes no card's state, filter or alert.
- **Clear a `needs you`:** `c` sets the selected `needs you` card aside as `+ unread`, whatever it waits for, so that it stops hiding the ones you want to deal with now. The card still shows what it asks and `enter` still opens it, but `n`, the filters, the count and the alerts skip it until its session says something new. `c` again takes it back.
- **Tap the footer:** a click or tap on a key hint in the footer presses that key, so a phone can filter, step through what needs you, clear, open and quit without a keyboard.
- **Filters on a short screen:** a terminal under 24 rows keeps the filters on one line at the top, where a tap reaches them. It had none.
- **What is asked:** the button on a `needs you` card reads `Approve`, `Sign in` or `Answer`, by what Claude Code waits for.
- **Workers outside Claude Code:** `proj task` reports a worker that something other than Claude Code started, such as a script, tmux or an orchestrator of agents. The card of the session it works for lists it like a background task and reads `* working` while a worker is in a turn; such a session showed as `unread` while its workers ran. `proj task run -- COMMAND` covers one command from start to end, and `start`, `set` and `done` report by hand. A worker that waits is listed as `& name waits`, and one that is killed leaves the card within seconds.
- **The sessions list:** `p` shows every open session, of a project or of none, in one list under `NEEDS YOU`, `UNREAD`, `WORKING` and `IDLE`, and `p` again shows the projects. A session that needs you has what it asks and what its work is under its name, an unread one has what it said last, and the rest take one line each, a session cleared with `c` among them: its row has the word `cleared` after its name, and what it asked is in the detail, so 25 sessions fit where a column of cards holds four. Within a group, the session that reported last is on top. The list scrolls, and says how many of the rows it hides need you. `j` and `k` select, `tab` goes to the next group, `n` to the next session that needs you, and `enter`, `f`, `c` and `/` do what they do on a card. What a session started and still runs, a worker reported with `proj task` included, is a count on its row and never a name: `& 3 in the background`, and `1 waits` for one that waits on a prompt of its own, whatever the session itself does.
- **The detail of a session:** on a board wide enough for it, the selected session of the list has its detail on the right: how long it has been in its state (for a session at work, how long ago the session began), its tab, folder, branch and model, and then one column of labels, with an empty row between two: what its recap tells under `Goal`, `Next` and `Waiting on` (the last two after `(may be done)` and `(may be over)` once the session has said or done something since the recap), the step it is at while it works under `Doing`, what it runs in the background and the workers reported with `proj task` under `Workers` (how many in words, as in `2 running, 1 waits`, and each by name, after how long ago it began: first those that wait, with what for, and last those that rest), and what it asks under `Asks`, in the color of its state, a step dimmer than the mark of that state. Last comes the end of its latest message, under a heading with its age: in a third of the pane's rows at most, with the rows under it left empty, and from where a paragraph, a list, a table, a code block or a heading of the message starts, never from within one. The message is quoted: each of its rows is after a bar, in an ink a step dimmer than the pane's own words, so that a heading in the message is not taken for a label of the pane. A message that ends with what the session asks has it once, under `Asks`. The keys that act on it are on the last line, and a click on the button there opens the session.

### Changed

- **The project is `rex-proj`:** the repository and the Go module are `github.com/carlisia/rex-proj`, and the command is still `proj`. With Go, install it with `go install github.com/carlisia/rex-proj/cmd/proj@latest`: the path that ends in `cmd/proj` is what names the program `proj`. The archives of a release keep their names, such as `proj_darwin_arm64.tar.gz`, under the new address.
- **Order of the cards:** `Active` and `Waiting` are in the order of activity, the latest first: that of a project's open session, or else of the last message of the session on its record, or else of its `README.md`. A card that you just moved to one of them is its first. `J` `K` reorder only `Unsorted` and `Backlog`, which stay in your order, and a card that goes back to `Backlog` is where its rank puts it. Every column used to be in the order of `rank`.
- **Done:** the column has the ten projects that were done last, the latest first, and counts the earlier ones under them. `/` still finds every one of them and `proj open` opens it. It had every done project, in the order of `rank`.
- **Search:** `/` also finds a card by what it says of its open session: the tab's label, the working folder, what Claude asks for or said last, and its background tasks. It looked only at the project's number and title.
- **Alerts:** a session whose tab is in front in the Rex app sends no alert, since you are looking at it. If you leave the tab while it still waits, the alert is sent then.
- **Filters follow your card:** with a filter on, when the selected card's session changes state, the filter switches to the one the card is now in and keeps it selected, as from `Working` to `unread` when its turn ends. The card used to stay behind under a filter that no longer matched it. Clearing a card with `c` leaves the filter where it is while other cards need you, and goes to `unread` with the card when it was the last.
- **A filter that empties:** when the filter in view runs out of cards, the board steps to the nearest filter on its left that has some (`needs you`, `unread`, `Working`, `Open`, then `All`). It went straight to `All`.
- **What the board opens on:** with a session open, the board opens on the sessions list, on its first row: a session that needs you, or else an unread one, one at work, one at rest. With no session open it opens on the projects. The projects start on `All`, with the filters a `tab` or a click away. The board opened on the cards of what needed you or worked and on `All` otherwise, which passed over what was unread. The floating board is a new board each time it comes up after opening a card, so it landed there often.
- **Only projects among the projects:** the projects have a card for each project and no `SESSIONS` column. A session that belongs to no project is in the sessions list, where `enter` opens it, and the filters of the projects count cards. `n` on the projects goes to the sessions list, on its first session that needs you, since only the list has them all. It narrowed the cards to those that needed you.
- **Unread:** the badge of a session that ended a turn you have not viewed reads `+ unread`, and so do its count and its filter. It read `finished`, which such a session is not: it rests until you look.
- **Working in the background:** a session whose turn is over stays `* working`, and says `in the background`, while something it started still runs. It showed as finished.
- **The count of sessions:** the header counts the open sessions by what they are to you: `! needs you`, `+ unread`, `* working`, `o idle`. It counted `$ commit ready` and `x failed` apart from `! needs you`, so that the header and the `needs you` filter gave two numbers for the same thing.
- **Needs you:** a session counts as waiting for you when the last lines of Claude's message ask for something, with or without a question mark: "Tell me which one you want.", "Say the word and I'll build it.", "Still waiting on you: the photo." A question a line or two before the end counts as well. A question mark in code, in brackets, in slanted text or in a one-word sentence does not.

### Fixed

- **The session's own state:** the board reads a session's state from the report of the session itself. It could take that of a background task, when Rex listed the task first.
- **A session with no report:** the board keeps reading the sessions while Rex has no status report at all for one of them. Every look failed with an error in the footer, and the cards stayed as they were, until that session reported something.
- **Marks that slant words:** a line of Claude's message loses the asterisks or underscores that set words off, as in `*(an aside)*` and `_not_`, wherever the board shows one; they stayed in the text. The detail pane slants those words. A mark that sets nothing off stays: the `*` of `0*.patch` and of a list, the `_` of `read_file`, and the `**` of `x**2`, which the board dropped.
- **A session that Rex has no command to resume:** the board lists a session whose Claude Code reports a status to Rex while Rex holds no command to resume it, as can happen in the middle of a turn. Such a session was on no card, in no list and in no count, and `proj open` took it for one that is not open.

## v0.1.0 - 2026-12-26

The first release: your project folders and your open Claude Code sessions on one kanban board in the terminal. Runs on macOS and Linux. Live sessions, alerts and plan usage need the [Rex](https://www.superlogical.com/rex) terminal; the rest works in any.

### Projects

- **Numbered folders:** `proj new` creates the next one, for any kind of file. Status, order and the linked session live in its `README.md`.
- **Pick up where you left off:** `proj open` goes to the project's Claude Code session, resumes it, or starts the first one. `proj record` links the session you are in.
- **Checkpoints:** `proj open --fresh` starts a new session from the project's written state. The optional `/proj` skill has Claude write that checkpoint for you.

### Board

- **Projects by status:** `proj board` shows them in columns. Move and reorder cards with the keyboard or the mouse, and search them all with `/`.
- **Live sessions:** every open Claude Code session is there, with or without a project. Its color says whether it needs you, has a commit ready, failed, is working, has finished or is idle.
- **Straight to what needs you:** the cards show what Claude asks or does, filters narrow the board, and `enter` jumps to the session's tab.
- **Floating board:** `proj board --float` shows or hides the board over your work, and can be bound to a key in Rex.
- **Alerts:** run a command of your choice, such as a push to your phone, when a session needs you.
- **Plan usage:** how much of your Claude limits is used, and whether the rest lasts until the reset.
