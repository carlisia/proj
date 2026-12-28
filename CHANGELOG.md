# Changelog

What changes for someone who uses `proj`. The section of a version is the text of its GitHub release.

## Unreleased

### Changed

- **Breaking: a folder in `01 Projects` that is not a project is a category:** if you keep any other folder there, move it elsewhere or start its name with a dot. Until then the board says `in no category` over your projects, and `proj new` asks which category a new project goes into. `x_inActive` is no category, and files never count. A vault with no such folder works as before.
- **Breaking: open your boards again after the upgrade:** quit every board that is up, a floating one too, before you move projects into a category. One that was started before the upgrade does not know categories, and loses each project that you move into one.
- **Breaking: `R` starts fresh:** on the board, a fresh session from the checkpoint starts with `R`, which the help line calls `reset`, and `F` does nothing. The command is still `proj open --fresh`.
- **Breaking: `f` goes through the filters:** `tab` and `shift+tab` did. In the projects they go through the categories now, forward and back, and do nothing where there is no other to go to. In the sessions list they go through the groups as before.
- **The help line:** select, `enter`, `R`, `/` and `n` come first, in the same place in both views, and `tab`, `p` and `q` are at the right edge of the board. `/` is labelled `search`, and was `find`. On a board under 19 columns wide, `q quit` is the key that stays.
- **Workers at work stand out:** in the detail of a session, the time and the name of a worker that is at work are in a dim green. Those that wait or rest look as before.
- **How long a worker has rested or waited:** the time before a worker that rests or waits is how long it has done so, and no longer how long ago it began. This goes for workers reported with `proj worker`, from their next change of state on. A board from before the upgrade that stays up can take the new times off the record.

### Added

- **Categories:** file projects under folders of your own in `01 Projects`, such as `personal` and `work`. Each has project numbers and an `x_inActive` of its own. The board shows the projects of one category at a time and names it in the header, `tab` goes to the next one and `shift+tab` to the one before, and the board opens in the one that it showed last. The sessions list still has the sessions of every category. Projects that you have not filed yet stay on the board, `in no category`, and keep their numbers when you drag them into one.
- **The categories in the header:** with two or more, the projects have a line over the filters, apart from them, with every category in the order that `tab` goes through them, each with how many projects it has on the board, and the one that is up as a blue chip. Where the line is too narrow, it keeps that one and counts the others on each side, as in `< 2 more   personal 12   2 more >`.
- **`proj categories`** lists the categories, one on a line, with how many projects each has on the board, how many are inactive, and which one the board showed last.
- **`proj new` asks for the category** with a numbered list that ends with a new one. `--category NAME`, or `-c`, names it instead, which a script or a session has to do.
- **Move a project to another category** with `m` on the board, which asks first, or with `proj move PROJECT CATEGORY`. The project takes the next free number there. Both say first when the project's session is open: close it, since a session that stays open can make the old folder again. A project that is a link to a folder somewhere else is refused when the link would not lead to that folder from its new place: move it by hand.
- **`work/26` names a project in a category,** for every command that takes a project. A number alone is looked for in the category that the board showed last, and among the projects in none. When it matches one project there and others in other categories, the command names those too.
- **Make a project inactive** with `x` on the board, which asks first. It works in a vault with categories, and the project keeps its number. The question says when the project's session is open, as with `m`. A project that is a link to a folder somewhere else is refused: move the link by hand.

### Fixed

- **A project that was moved or renamed:** its session opens again when it was started in the project's own folder. `proj open` stopped, because that folder was gone.
- **Numbers:** `proj new` no longer gives out a number that is in use when a project leaves `x_inActive` at that very moment.
- **A title that is taken:** `proj new` also tells you when the project that has the title has a dash after its number, as in `P-032-Garden shed`.
- **The keys under a long message:** in the detail of a session, an empty line sets the keys (`enter open`) apart from what is above them. They were right under the last line of the message and read as a part of it. Where the workers of the session need every row, the keys are still right under what is above them.

## v0.2.0 - 2026-12-27

### Changed

- **Breaking: `proj worker` in place of `proj task`:** the command that `v0.2.0-rc.1` had as `proj task` is `proj worker`, with the same subcommands and flags. The variables it reads and sets are `PROJ_WORKER_PARENT` and `PROJ_WORKER_ID`, in place of `PROJ_TASK_PARENT` and `PROJ_TASK_ID`. The old names do nothing, so change them in your scripts and hooks. Workers that are on record stay on record.
- **Breaking: open your boards again after the upgrade:** quit every board that is up, a floating one too, and start it again. One that was started before the upgrade keeps the old program, which looks for workers where they no longer are, so it shows none that a command reported. It also still has the old keys.
- **Breaking: `F` starts fresh:** on the board, a fresh session from the checkpoint starts with `F`, and `f` does nothing. The key is a capital, like those that move a card, so that a slip on a small letter starts no session.
- **Breaking: the project is `rex-proj`:** the repository and the Go module are `github.com/carlisia/rex-proj`, and the command is still `proj`. With Go, install it with `go install github.com/carlisia/rex-proj/cmd/proj@latest`: the path that ends in `cmd/proj` is what names the program `proj`. The archives of a release keep their names, such as `proj_darwin_arm64.tar.gz`, under the new address.
- **Order of the cards:** `Active` and `Waiting` are in the order of activity, the latest first: that of a project's open session, or else of the last message of the session on its record, or else of its `README.md`. A card that you just moved to one of them is its first. `J` `K` reorder only `Unsorted` and `Backlog`, which stay in your order, and a card that goes back to `Backlog` is where its rank puts it. Every column used to be in the order of `rank`.
- **Done:** the column has the ten projects that were done last, the latest first, and counts the earlier ones under them. `/` still finds every one of them and `proj open` opens it. It had every done project, in the order of `rank`.
- **Search:** `/` also finds a card by what it says of its open session: the tab's label, the working folder, what Claude asks for or said last, and the names and notes of its workers. It looked only at the project's number and title.
- **Alerts:** a session whose tab is in front in the Rex app sends no alert, since you are looking at it. If you leave the tab while it still waits, the alert is sent then.
- **Filters follow your card:** with a filter on, when the selected card's session changes state, the filter switches to the one the card is now in and keeps it selected, as from `Working` to `unread` when its turn ends. The card used to stay behind under a filter that no longer matched it. Clearing a card with `c` leaves the filter where it is while other cards need you, and goes to `unread` with the card when it was the last.
- **A filter that empties:** when the filter in view runs out of cards, the board steps to the nearest filter on its left that has some (`needs you`, `unread`, `Working`, `Open`, then `All`). It went straight to `All`.
- **What the board opens on:** with a session open, the board opens on the sessions list, on its first row: a session that needs you, or else an unread one, one at work, one at rest. With no session open it opens on the projects. The projects start on `All`, with the filters a `tab` or a click away. The board opened on the cards of what needed you or worked and on `All` otherwise, which passed over what was unread. The floating board is a new board each time it comes up after opening a card, so it landed there often.
- **Only projects among the projects:** the projects have a card for each project and no `SESSIONS` column. A session that belongs to no project is in the sessions list, where `enter` opens it, and the filters of the projects count cards. `n` on the projects goes to the sessions list, on its first session that needs you, since only the list has them all. It narrowed the cards to those that needed you.
- **Asks:** the badge of a session that waits for your answer, an approval or a sign-in reads `! asks`. It read `! needs you`, which is the name of the group that such a session shares with `$ commit ready` and `x failed`. An alert still has `needs you` in `PROJ_NOTIFY_STATE` for it.
- **Unread:** the badge of a session that ended a turn you have not viewed reads `+ unread`, and so do its count and its filter. It read `finished`, which such a session is not: it rests until you look.
- **Still at work after its turn:** a session whose turn is over stays `* working`, and says `in the background`, while a worker that it started is at work. It showed as finished.
- **The count of sessions:** the header counts the open sessions by what they are to you: `! needs you`, `+ unread`, `* working`, `o idle`. It counted `$ commit ready` and `x failed` apart from `! needs you`, so that the header and the `needs you` filter gave two numbers for the same thing.
- **Needs you:** a session counts as one that asks when the last lines of Claude's message ask for something, with or without a question mark: "Tell me which one you want.", "Say the word and I'll build it.", "Still waiting on you: the photo." A question a line or two before the end counts as well. A question mark in code, in brackets, in slanted text or in a one-word sentence does not.

### Added

- **The sessions list:** `p` shows every open session, of a project or of none, in one list under `NEEDS YOU`, `UNREAD`, `WORKING` and `IDLE`, and `p` again shows the projects. A session that needs you has what it asks and what its work is under its name, an unread one has what it said last, and the rest take one line each, a session cleared with `c` among them: its row has the word `cleared` after its name, and what it asked is in the detail, so 25 sessions fit where a column of cards holds four. Within a group, the session that reported last is on top. The list scrolls, and says how many of the rows it hides need you. `j` and `k` select, `tab` goes to the next group, `n` to the next session that needs you, and `enter`, `F`, `c` and `/` do what they do on a card. The workers of a session are a count on its row and never a name: `& 3 in the background`, and `1 waits` for one that waits on a prompt of its own, whatever the session itself does.
- **The detail of a session:** on a board of 118 columns or more, the selected session of the list has its detail on the right. First come its state and for how long (for a session at work, how long ago the session began), its tab, folder, branch and model. Then, in one column of labels: `Goal`, `Next` and `Waiting on` from its recap (the last two after `(may be done)` and `(may be over)` once the session has said or done something since), its latest step under `Doing` (in dim when the session is not in a turn), its `Workers`, and what it asks under `Asks`, in the color of its state. The workers are counted in words, as in `2 running, 1 waits`, and named, each after how long ago it began and the model it runs on, if it was reported with one: first those that wait, with what for, and last those that rest. All of them are named before the message below gets a row. Last comes the end of Claude's latest message, under a heading with its age, in all the rows that are left. Each of its rows is after a bar, in a dimmer ink, so that a heading in it is not taken for a label of the detail. A message that ends with what the session asks has it once, under `Asks`. The keys that act on the session are on the last line, and a click on the button there opens it.
- **A session open in two tabs:** each tab has a row of its own in the sessions list, with its own state, and `enter` goes to that very tab. The board had only one of them, so a tab that waited for you could be missing from it. The project's card leads to the first of the tabs. A question or a commit that both tabs show counts once, gives one alert, and `c` clears the question on both.
- **Workers outside Claude Code:** `proj worker` reports a worker that something other than Claude Code started, such as a script, tmux or an orchestrator of agents. The card of the session it works for lists it with the workers that Claude Code reports, and reads `* working` while a worker is in a turn; such a session showed as `unread` while its workers ran. `proj worker run -- COMMAND` covers one command from start to end. The command runs in the place of `proj`, as the same process, so a Ctrl-C or a kill reaches it once and directly, and its exit code is its own. `start`, `set` and `done` report by hand. `--model 'Opus 5.6'` on `run` and `start` names the model that the worker runs on, for the detail to show. A worker that waits is listed as `& name waits`, and one that is killed leaves the card within seconds.
- **Workers on a card:** a card lists what its session started and still runs, such as a dev server, on lines that start with `&`.
- **A session at rest with workers:** on the sessions list and in the detail, a session that does not work itself while a worker of it does has a faint dot that goes up and down before the count of its workers, as in `. & 2` on its row and `. 2 running` in the detail. Its own mark and its group stay as they are.
- **Goal and next step:** the card of a session whose turn is over leads with the session's goal, the first sentence of its newest recap, however far back in the session that is, and shows the recap's next step as `Next: ...` until Claude says or does something more. The recap is the one that Claude Code writes while you are away, or the one that you ask for with `/recap`, whichever is newer. `/` finds a card by either text. A recap is only shown: it changes no card's state, filter or alert.
- **Clear what a session asks:** `c` clears the selected card that `asks`, which then reads `+ unread`, whatever it waits for, so that it stops hiding the ones you want to deal with now. The card still shows what it asks and `enter` still opens it, but `n`, the filters, the count and the alerts skip it until its session says something new. `c` again takes it back.
- **What is asked:** the button on an `asks` card reads `Approve`, `Sign in` or `Answer`, by what Claude Code waits for.
- **The model on a row:** a row of the sessions list names the session's model in a column of its own, before the folder and branch: in lower case (`fable 5.2`) and in a dim red, so that it takes little of the row. The detail and a project's card name the model the same way; a card had `Fable 5.2` in a full red.
- **Branch:** a session's card names the git branch beside its folder, as in `proj/ @ main`, and `/` finds a card by it.
- **When a project was done:** moving a card to `Done` notes the time in the project's `README.md`, as the property `finished`, and moving it out again blanks the property. A project that never was done gets none. A day that you type there yourself, such as `finished: 2026-03-04`, is read too.
- **Tap the footer:** a click or tap on a key hint in the footer presses that key, so a phone can filter, step through what needs you, clear, open and quit without a keyboard.
- **Filters on a short screen:** a terminal under 24 rows keeps the filters on one line at the top, where a tap reaches them. It had none.

### Fixed

- **One `README.md` that cannot be read:** it stops `proj open` and `proj record` for its own project alone, with an error that names it. It made both fail for every project.
- **Hand-written frontmatter:** a value in quotes ends at its closing quote, so `status: 'active' # it's mine` is read as `active`. A change by `proj` keeps the comment after the value and the byte order mark at the start of the file, and changes a property that is there twice on both lines.
- **A commit title with an apostrophe:** a card shows the title of `git commit -m 'Don\'t crash'` whole, and leaves `commit ready` once that commit is made. It showed `Don\` and waited on. A commit in a folder with a space in its name, as in `git -C 'my notes' commit`, is seen too. A title that only a shell could work out counts as none, so any later commit where the session was clears the card.
- **Several boards:** one board asks Claude Code for new plan limits on behalf of all that are up. Each of them asked, every five minutes.
- **Odd characters:** control characters and marks that reorder text, in the name of a tab, a folder or a worker or in what a session says, no longer reach the terminal, where they could garble the board.
- **The session's own state:** the board reads a session's state from the report of the session itself. It could take that of a worker, when Rex listed the worker first.
- **A session with no report:** the board keeps reading the sessions while Rex has no status report at all for one of them. Every look failed with an error in the footer, and the cards stayed as they were, until that session reported something.
- **Marks that slant words:** a line of Claude's message loses the asterisks or underscores that set words off, as in `*(an aside)*` and `_not_`, wherever the board shows one; they stayed in the text. The detail slants those words. A mark that sets nothing off stays: the `*` of `0*.patch` and of a list, the `_` of `read_file`, and the `**` of `x**2`, which the board dropped.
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
