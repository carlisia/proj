# Working with Rex

What Rex's own help leaves out, found by running Rex 1.0.1. `rex help`, `rex api describe METHOD` and `rex skill show` have the rest.

## The server and the app are apart

The server has an active tab, and the app has a tab on its screen. They can differ, and keys then act on a tab nobody sees.

- `rex focus` and `rex window new` change the server's active tab. The app can stay where it was.
- `rex do session.select session_id=... window_id=...` moves the app. It exits 3 when no app is connected, and when several are, the default client is ambiguous.

So whatever brings a tab forward does both, as `Focus` and `Show` in `internal/rex` do. In `cmd/proj/main_test.go` the fake Rex keeps the two apart, and `world.open` fails a test that leaves them different.

## Who is looking

Rex reports neither which app is in front on the Mac nor when a key or the mouse was used: no method and no event has it. `LastUse` in `internal/rex` asks macOS.

- The app attaches to every Rex session that it has open, a quick terminal too. The active tab of each of them counts as in front, though the screen may show one alone.
- The layers of a tab in `session.view` go from the back to the front. A floating layer that is hidden has the state `minimized`, and one that shows has no state.
- A pane has the folder of Rex's own `rex` command on its `PATH` before what the server was given, so a stand-in for `rex` on the server's `PATH` is not found there.

## Names of tabs

`rex window new LABEL` refuses a label over 128 characters or with a control character, and reads a leading dash as an option: `--help` prints help, exits 0 and makes no tab. `tabLabel` handles all three.

A pane has a label of its own beside that of its tab, and the board reads the pane's. In Rex 1.0.1 a pane that nobody named has the label `shell`, also when it runs a command and when its tab has a name, and one whose label was taken away has `Block` and the last eight digits of its ID (`Block 89abcdef`). `rex.OpenSession.Label` is empty for both, and the board then names the session by itself. A pane that somebody names `shell` looks the same as one that nobody named.

## Answers

- `rex window new --json` names the window and its panes, but not the Rex session. `rex block inspect PANE --json` gives both, and exits 3 once the pane has closed.
- Exit code 3 means that something was not found.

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
- Each `proj board --float` leaves one short connection. It reads the view, asks each floating pane with the board's label what runs in it, and shows, hides or creates the board. Before it shows or creates one it leaves its `REX_BLOCK`, the pane that the key was pressed in, for the board to read; the program of a board that was hidden gets a SIGWINCH, by the process ID that `process` has for the pane, so that it reads that at once. Typed in a shell, the command leaves the pane of the shell. A new pane has the size 80 by 24 until its owner gives it another, and its owner is the connection that made it, which so gives the pane up at once for the app to size it. It also closes a board of another tab. Then it lists the Rex sessions, attaches to each other one, since Rex answers for a session only to a client that is attached to it, and closes a board that floats there, shown or hidden; a session that has ended or gives an error is passed over. Last it asks a new pane what runs in it until that is the board. A Rex server has 64 sessions at most, and with that many a press that finds no board elsewhere took 0.05 to 0.3 seconds, and one that closes a board 0.6: Rex waits half a second for a program that it closes, and then ends it. A board that hides is a second run of the command, most often a second press of the key. `esc` on the board leaves one connection too, which reads the view and hides the board.
