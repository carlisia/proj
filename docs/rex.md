# Working with Rex

What Rex's own help leaves out, found by running Rex 1.0.1. `rex help`, `rex api describe METHOD` and `rex skill show` have the rest.

## The server and the app are apart

The server has an active tab, and the app has a tab on its screen. They can differ, and keys then act on a tab nobody sees.

- `rex focus` and `rex window new` change the server's active tab. The app can stay where it was.
- `rex do session.select session_id=... window_id=...` moves the app. It exits 3 when no app is connected, and when several are, the default client is ambiguous.

So whatever brings a tab forward does both, as `Focus` and `Show` in `internal/integrations/terminal/rex` do. In `cmd/proj/main_test.go` the fake Rex keeps the two apart, and `world.open` fails a test that leaves them different.

## Several calls through one command

Each `rex` command takes over 20 ms to start, and the server answers in under 1 ms. A talk, in `internal/integrations/terminal/rex/talk.go`, makes several calls of methods through one command.

- `session.focus_block` is `rex focus`, and `client.perform` with the action `session.select` is `rex do session.select`.
- `client.list` with `{"kinds": ["app"]}` names the connected apps. With exactly one, `proj` asks that one. In any other case it leaves the choice to `rex do session.select`.
- A call for another Rex session than the talk's own needs `session.attach` first, or it fails with `code=conflict`.

## Who is looking

Rex reports neither which app is in front on the Mac nor when a key or the mouse was used: no method and no event has it. `LastUse` in `internal/integrations/terminal/rex` asks macOS.

- The app attaches to every Rex session that it has open, a quick terminal too. The active tab of each of them counts as in front, though the screen may show one alone.
- The layers of a tab in `session.view` go from the back to the front. A floating layer that is hidden has the state `minimized`, and one that shows has no state.
- A pane has the folder of Rex's own `rex` command on its `PATH` before what the server was given, so a stand-in for `rex` on the server's `PATH` is not found there.

## Names of tabs

`rex window new LABEL` refuses a label over 128 characters or with a control character, and reads a leading dash as an option: `--help` prints help, exits 0 and makes no tab. `tabLabel` handles all three.

A pane has a label of its own beside that of its tab, and the board reads the pane's. In Rex 1.0.1 a pane that nobody named has the label `shell`, also when it runs a command and when its tab has a name, and one whose label was taken away has `Block` and the last eight digits of its ID (`Block 89abcdef`). `rex.Pane.Label` is empty for both, and the board then names the session by itself. A pane that somebody names `shell` looks the same as one that nobody named.

## Marking a tab as read

`rex do client.tab.unread block_id=PANE unread=false` marks the tab of a pane as read, and the count on the Dock icon goes down. With `unread=true` it goes up again. `MarkTab` in `internal/integrations/terminal/rex` rests on these, found with version 1.0.2 of the app and a tab in the background whose program had reported `done`.

- Without `unread` the action toggles the mark, and without `block_id` it takes the tab in front. So a call has both.
- It moves no focus, and exits 0.
- It is an action of the app and not of the server. When no app is connected it exits 3, whatever the pane.
- Whether it clears the count of a tab whose program reports `blocked` is not known.

## Closing a tab

`rex window close` and `session.close_window` ask nothing, whatever runs in the tab, and return once its panes have closed.

- Each program there gets a SIGHUP. One that has not ended a second later is killed, so a call for a tab with such a program takes a second.
- A close goes through once Rex has it, also when the caller ends before the answer: a board can close the tab that it is in.
- The last tab of a Rex session can close. The Rex session stays, without a tab.
- `session.attach` comes first for a tab of another Rex session. A tab that is gone gives `not_found`.
- An undo is only for the client that closed the tab, and so of no use to a command that ends.
- `block.close` with `block_id` closes one pane the same way, and the other panes of its tab stay. The last pane takes its tab along.

## Typing in a pane

`CloseTab`, `Prompt` and `Type` in `internal/integrations/terminal/rex/tab.go` rest on these. Each goes through the Rex session of its tab, and not through the pane that `proj` runs in, which can have closed. A pane that is in another Rex session by now gives `ErrMoved`, and so does one that `CloseTab` finds in another tab.

- The method `write` of a terminal types text as it is, and `"\r"` is the enter key. Rex does not say what became of it, so `Type` reads the screen before it presses enter.
- `format` with `vt` gives the text of a terminal with its colors, from the start of what was scrolled away. What `max_bytes` cuts off is there under an ID for `blob_read`, which takes an offset, so the end of a long one is cheap to read.
- `process` has a `foreground`: the first process of the group that gets the keys. Claude Code that was started by a shell which waits for it is in the group of that shell, so its own process ID is not the one there.
- Rex does not know of the prompt of Claude Code. It is on the screen between two lines of `─`, after a `❯`. Dim text there is a suggestion, and nothing that the user typed. A question to choose from has no such box, and neither has a shell.
- With the keys of vim, a letter is a command unless the line under the box says `-- INSERT --`. A setting of Claude Code can hide that, and the board then types nothing.

## Answers

- `rex window new --json` names the window and its panes, but not the Rex session. `rex block inspect PANE --json` gives both, and exits 3 once the pane has closed.
- Exit code 3 means that something was not found.
- A look misses a pane that goes from one Rex session to another while it runs, so `proj open` looks twice before it resumes a session.
- A report stays with the process ID that was in front when it came. A shell that takes the place of a program with `exec` has that ID, and keeps the program's reports. `OSC 7501 ; state=clear` takes them away, which a tab that `proj` opened sends before it becomes a shell.

## Testing

- `/Applications/Rex.app/Contents/MacOS/Rex` starts a second copy of the app, even with `--help`. The command-line tool is `rex`.
- A new pane runs the login shell's configuration, which can set `REXPROJ` again. A board started in a live pane can so read the real workspace, whatever its parent was given.
- Test on a server of your own: `rex server run --listen SOCKET`, then `REX_SERVER=unix://SOCKET`. The path of a socket has to be short, so put it in `/tmp`.
- No private server shows what the app does. Only the person at the screen can confirm that.

On the maintainer's computer, `~/.claude/harness/proj` has a script for the private server, a fake Rex that can be told to fail, and one that runs every check. The top of each file says how to use it.

## Reading the server's log

`rex server status` names the server, and `rex server logs` prints its log.

- A key press or an action that succeeds is not logged; one that fails is.
- Each app numbers its requests: `rex-app-1138`, `rex-app-1139`. A gap means that this app sent something that was not logged, and no gap means that it sent nothing.
- Times are in whole seconds. For finer ones, record `rex events --json` with a clock while the problem happens.
- Each `proj board --float` leaves one short connection. It takes a turn by a lock in the cache folder, so that two presses make one board, and goes without the turn where the folder cannot be written to. It reads the view, asks each floating pane with the board's label what runs in it, and shows, hides or creates the board. Before it shows or creates one it leaves its `REX_BLOCK`, the pane that the key was pressed in, for the board to read; the program of a board that was hidden gets a SIGWINCH, by the process ID that `process` has for the pane, so that it reads that at once. Typed in a shell, the command leaves the pane of the shell. A new pane has the size 80 by 24 until its owner gives it another, and its owner is the connection that made it, which so gives the pane up at once for the app to size it. It also closes a board of another tab. Then it lists the Rex sessions, attaches to each other one, since Rex answers for a session only to a client that is attached to it, and closes a board that floats there, shown or hidden; a session that has ended or gives an error is passed over. Last it asks a new pane what runs in it until that is the board. A Rex server has 64 sessions at most, and with that many a press that finds no board elsewhere took 0.05 to 0.3 seconds, and one that closes a board 0.6: Rex waits half a second for a program that it closes, and then ends it. A board that hides is a second run of the command, most often a second press of the key. `esc` on the board leaves one connection too, which reads the view and hides the board.
