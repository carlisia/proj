---
title: Workers outside the agent
weight: 8
description: Show a worker on the board when Claude Code didn't start it.
---

You ask a session to run your tests in a separate tmux window, so that you can watch them. The session starts the script there, answers you, and its turn ends. The tests are still running, but the board shows that session as `unread`, as if all its work was done.

This happens because the board gets a session's workers from Claude Code, and Claude Code has no record of a script that runs in tmux.

The same goes for any worker that Claude Code didn't start itself, like a script in another terminal or a job on another computer. To show that worker on the board, report it with `proj worker`. The session it works for then says `* working` until the worker ends, unless the session needs you.

For a subagent or a background shell that Claude Code starts, you don't need any of this. The board already shows those workers.

## Report a worker that runs one command

Put `proj worker run` in front of the command:

```sh
proj worker run --title 'api tests' --model 'Opus 5.6' -- ./run-worker.sh
```

The worker is on the board until that command ends, even if it fails or you stop it. `--title` and `--model` are what the board shows for it, and you can leave them out.

**If the command runs in a new tmux window,** you also need to say which session it works for. A new tmux window doesn't get that from the session, so pass it with `--parent`:

```sh
tmux new-window "proj worker run --parent '$(proj worker parent)' -- ./run-worker.sh"
```

Run this from inside the session: ask the agent to run it, or put it in a hook. `proj worker parent` prints the session it runs in.

## Report a worker that something else starts

Sometimes you can't put `proj worker run` in front of the command, because another program starts the worker. Then report when the worker starts, and report when it's done. You choose its ID:

```sh
proj worker start my-launcher/api-tests --title 'api tests' --pid 4242
proj worker done my-launcher/api-tests
```

If that program crashes, nothing runs `done`, so also give the worker another way to end:

- **If the worker is a process on this computer,** add `--pid` with the number of that process. The worker is off the board when the process ends.
- **If the worker runs on another computer,** add a time limit, like `--ttl 30m`. To give it more time later, run `proj worker set ID --ttl 30m`.

**Without `--pid` or `--ttl`, the worker stays on the board until you run `done`.**

## Report a worker that is an agent itself

For a worker that runs one command and ends, like a script that runs your tests, `proj worker run` is all you need. But a worker can also be an agent itself, like a second Claude Code session that gets one task after another. That agent is idle between two tasks, but the board shows it as working the whole time, unless the agent reports its turns.

To have it report them, add two hooks to that agent's settings. This one runs when a turn starts:

```sh
if [ -n "$PROJ_WORKER_ID" ]; then proj worker set "$PROJ_WORKER_ID" --state working; fi
```

And this one runs when a turn ends:

```sh
if [ -n "$PROJ_WORKER_ID" ]; then proj worker set "$PROJ_WORKER_ID" --state idle; fi
```

It's fine to leave these hooks in place for all your sessions with that agent. They do something only if `proj worker run` started the session, because only then is `PROJ_WORKER_ID` set.

If that agent starts workers of its own with `proj worker run`, those workers are on the board too, under the same session.

## The states of a worker

| State     | What it means                          | What the board shows on the session's row         |
| --------- | -------------------------------------- | ------------------------------------------------- |
| `working` | The worker is in a turn.               | `* working`, unless the session needs you         |
| `blocked` | The worker waits for an answer.        | `1 waits`, in yellow                              |
| `idle`    | The worker is between two turns.       | The worker is in the count, and nothing else      |

When a worker is `blocked`, its session isn't under `NEEDS YOU`. You answer that worker in its own window, not in the session.

To say what a worker does or waits for, add `--note 'waits for the database'`. If you report a new state without `--note`, the previous note is deleted.

## All the commands

| Command               | What it does                                                          |
| --------------------- | --------------------------------------------------------------------- |
| `proj worker run`     | Runs a command as a worker                                            |
| `proj worker start ID` | Reports a worker. If the ID is in use, this replaces that worker.    |
| `proj worker set ID`  | Changes the worker's state, note, title or time limit                 |
| `proj worker done ID` | Reports that the worker ended                                         |
| `proj worker parent`  | Prints the session that it runs in, for `--parent`                    |
| `proj worker list`    | Lists the workers of every session that haven't ended                 |

`set` and `done` need only the ID, so they work from any shell.

<details>
<summary>What a worker's ID can be</summary>

- **Use `/` between its parts,** with the name of the program that starts it first. Ex: `my-launcher/api-tests`.
- **An ID can have up to 200 bytes.** It can't have control characters, a space at the start or the end, or two spaces in a row.
- **With `proj worker run`, you don't need to choose an ID.** It makes one, unless you add `--id`, and passes it to the command in `PROJ_WORKER_ID`.
- **If you run `proj worker run` with an ID that another worker is using,** the new worker replaces the old worker on the board, and a message says so. If the new command doesn't start, the old worker is back on the board.
- **You can't use `proj worker set --ttl` on a worker that has `--pid`.** Run `proj worker start` with `--ttl` instead. That counts as a new worker, so its time starts from zero.

</details>

<details>
<summary>Which session a worker belongs to</summary>

It's the first of these that there is:

1. the session in `--parent`;
2. the session in `PROJ_WORKER_PARENT`;
3. the session that the command runs in, if the agent or a hook runs it.

Without any of these, `proj worker start` fails. `proj worker run` still runs your command, but tells you that the worker isn't on the board.

**If you type `/clear` in a session, or close the session and resume it,** its workers are still on the board. There's one exception: you type `/clear` and close the session while no board is open, and no worker reports anything in between. Then those workers are only in `proj worker list`. To put a worker back on the board, report it again.

**While a session is closed,** its workers aren't on the board. When you resume the session, they are again.

</details>

<details>
<summary>How the board keeps track of them</summary>

Each worker has a file in `proj/workers` in your cache folder (`~/Library/Caches` on macOS), which only you can read. The board reads those files every few seconds, so a worker that you killed is off the board a few seconds later.

If the board can't read one of those files, it says so at the bottom. `proj worker list` then lists the other workers, prints the reason, and exits with 1.

These reports go to the board and not to Rex, so what Rex itself shows for the session's tab stays the same.

</details>
