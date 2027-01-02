# rex-proj

rex-proj is a board for the Rex terminal that shows a person's projects and their open Claude Code sessions side by side. That is the name of the product: what keeps files, or is installed, updated or uninstalled (_Avoid_: removed, for that). `proj` is only what somebody types, as in `proj open` and the skill `/rex-proj-checkpoint`, and what the computer has by that name: the executable, its process, folders and other identifiers. These are the words for what it shows, one for each thing, on its screen, in its documents and in its code.

## Language

### Rex

**Rex session**:
Rex's grouping of tabs. Always said with "Rex" in front.
_Avoid_: session

**Tab**:
One tab of the Rex window. It holds panes.
_Avoid_: window (the word of Rex's command line)

**Close the tab**:
To end a tab with every pane in it, and so the programs there. The session that was open there is a closed one after that, and can be resumed.
_Avoid_: kill, delete, end the session

**Close the pane**:
To end the pane of a session, and so the session, in a tab that has other panes. Those stay, and the session can be resumed as after closing the tab.

**Pane**:
The part of a Rex tab that one program runs in. It is Rex's word, and no part of the board is one.
_Avoid_: block (the word of Rex's command line, said only when quoting a Rex command)

### Sessions and projects

**Agent**:
The program that a session runs in, such as Claude Code. A command that uses a model by itself is one too, also where it runs as a worker.
_Avoid_: agent for what a session started (that is a worker), and for Codex, Amp, Copilot and Grok where the header shows them (each is a provider there)

**Session**:
One Claude Code conversation. It has an identity that survives being closed, and it can be opened again.
_Avoid_: pane, tab

**Prompt**:
The place in a session where the user types. Text that is typed or pasted there is a prompt as well, as in a prompt for a fresh session.
_Avoid_: prompt for what a session or a worker asks (say approval, question or answer)

**Open session**:
A session that is on a pane in Rex right now.
_Avoid_: live session, running session

**Closed session**:
A session that is on no pane in Rex right now, and that can be resumed. An open session that does nothing is idle.
_Avoid_: saved session, ended session

**Resume**:
To go on with a session: the same conversation, as it was left.
_Avoid_: reopen, restart, continue

**Checkpoint**:
The notes about where a project's work stands, which `/rex-proj-checkpoint` writes for a fresh session to read. Any text in the project's `README.md` counts as one.
It is up to date until something more is said in the session that saved it.
_Avoid_: summary, handoff, recap (Claude Code's own, of one session)

**Log**:
What got done in a project, by day, in `log.md` in its folder. It is only added to, where a checkpoint is rewritten.
_Avoid_: history, journal, changelog

**Entry**:
One list item of a checkpoint that a rewrite has to keep: every item of `01-decisions-and-dead-ends.md`, and every item under Standing Instructions in the checkpoint's `README.md`, with the lines indented under it.
_Avoid_: decision (an entry can be a dead end, a constraint or an instruction), item, line

**Copy**:
The entries of a checkpoint as they were at `proj checkpoint begin`, which rex-proj keeps in the cache folder and `proj record` compares the checkpoint with.
_Avoid_: snapshot, backup (it cannot put a file back), baseline

**Fresh**:
Said of a session that starts as another conversation for the same project. It reads the checkpoint first if there is one, and the session before it can still be resumed.
_Avoid_: reset (a limit does that), restart, start over, and "new" by itself (that is for a project)

**Workspace**:
The folder that `REXPROJ` names. The projects and the categories lie right in it.
_Avoid_: vault, root (the code has that for its path)

**Project**:
A numbered folder of work whose notes carry its status.
_Avoid_: card

**Project folder**:
The folder of one project, with its notes and its files. It is always in the workspace.
_Avoid_: project directory

**Session directory**:
The directory where the session of a project opens, which is the one it was started in. It can be anywhere, and is often a git repo. It is the one thing that is called a directory: everything else is a folder.
_Avoid_: session folder, working directory, repo (it need not be one)

**Category**:
A folder, named by the user, that projects are filed under. It has project numbers of its own, so a project's full name has both, as in `personal/P-026`. A project that lies beside the categories is in no category. A folder whose name starts with a dot or an underscore is no category, and what lies in it is not looked for.
_Avoid_: group (the list has those), tag, area

**Session of no project**:
An open session that belongs to no project. It has a row and no card.
_Avoid_: loose session

**Linked**:
Said of a session and a project that belong together: the project's notes name the session, and opening the project resumes it. `proj record` makes the link, and takes it away with `--session none`.
_Avoid_: recorded, attached, and "link" by itself for one on the disk where the two can be confused (say symbolic link)

**Archived**:
Said of a project that was put away: its folder is in an `x_Archived`. It is not on the board, and a number or a word still finds it. Its status stays what it was, so an archived project can have the status `active`.
_Avoid_: inactive, hidden, closed

### The board

**Floating board**:
A board in a pane that floats over the tab that is in front, which `proj board --float` shows and hides. There is one for all of Rex, and it is still that board while it is hidden.
_Avoid_: overlay, popup

**View**:
One of the board's two screens: the sessions and the projects.
_Avoid_: tab, mode

**Card**:
A project as it shows on the projects view: with an open session a box that describes it, and else one line.
_Avoid_: row

**All**:
What the projects view shows in place of one category: the projects of every category at once. In each column the cards of a category stand together, under a heading with its name.
_Avoid_: a category (it is none, and a category can have that name), and "All" for the projects with no filter on

**Row**:
An open session as it shows on the sessions view.
_Avoid_: card, line (a row can take several lines)

**Detail**:
The right side of the sessions view, which describes the selected session.
_Avoid_: pane, detail pane

**Look**:
One reading of what is open in Rex and of what each session reports. The board looks again every few seconds.
_Avoid_: refresh, poll, and "look" for how the board appears (say colors)

### What a session says

**Recap**:
Claude Code's own summary of a session, written when the user has been away.
_Avoid_: summary

**Goal**:
What a session's work is: the first sentence of its recap.
_Avoid_: about

**Next**:
The step that a session's recap says comes next.
_Avoid_: step, by itself

**Waits on**:
What a session's recap says the session waits on.
_Avoid_: waiting, by itself

**Worker**:
Something that a session started and that runs apart from the session's own turn: a subagent, a background shell, or a process reported with `proj worker`. It works, waits or is idle.
_Avoid_: agent, rests (it is idle), task, background task, background (as a noun)

**Shell**:
A worker that is a shell command, which no model runs: a command that a session runs in the background, or a monitor that runs one. The detail says "shell" where the model of another worker stands.
_Avoid_: job, script, command (by itself)

### What a session is to the user

**Needs you**:
The group of sessions that cannot go on until the user acts: one that asks, one that has a commit ready, and one that failed.
_Avoid_: blocked, waiting, needing attention, and "needs you" for the one state of a session that asks

**Asks**:
The state of a session that waits for what only the user can give: an answer, an approval or a sign-in. What it asks goes by the same word.
_Avoid_: needs you, blocked, prompt

**Commit ready**:
The state of a session whose last message gives the command for a commit that has not been made. When that message asks something too, the session asks once the commit is made or cleared.
_Avoid_: uncommitted, needs a commit

**Unread**:
A session whose turn is over and that the user has not looked at since, or that they marked as unread. One that they marked as read is idle.
_Avoid_: done, finished

**Cleared**:
A session of which the user has told the board that they have seen what it needs. It is idle, and does not need them, until it says something new.
_Avoid_: set aside

**Alert**:
What the command of `--notify` or `PROJ_NOTIFY` is run for: a session has begun to need the user. The two keep their names, since users have them in their settings. An alert gives the state `needs you` for a session that asks, since users' commands compare that word.
_Avoid_: notice, notification

### What is used

**Provider**:
A service that models are used through, and that reports how much of it the user has used: Claude, Codex, Amp, Copilot or Grok. The header shows what one of them reports.
_Avoid_: plan, account, model, agent

**Limit**:
What a provider lets the user use in one window of time, such as a week, given as the share that is used. A provider can have several. One that reports an amount that is left has a balance, and no limit.
_Avoid_: quota, meter (the bar that a limit is drawn as), window by itself

### Words of the projects alone

**Waiting**:
A project's status, and the column of that name.
_Avoid_: waiting for a session (it needs you) and for a worker (it waits)

**Done**:
A project's status, and the column of that name.
_Avoid_: done for a session whose turn is over (it is unread) and for a worker that has ended (it is over)
