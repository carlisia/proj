# proj

Manages numbered project folders in an Obsidian vault, and the Claude Code sessions that work on them.

Projects live in `$VAULT_MAIN/01 Projects`, one folder each, named `P-<number> <title>`. Folders in its `x_inActive` subfolder count too.

## Install

```sh
go install .
```

## Commands

| Command | What it does |
|---|---|
| `proj new TITLE` | Creates the next numbered folder and prints its path. Concurrent calls get different numbers. |
| `proj record DIR` | Records the current Claude Code session as the one that wrote the checkpoint in `DIR`. |
| `proj open 26` | Resumes the recorded session in a new Rex tab, or switches to its tab when it is already open. |
| `proj open 26 --fresh` | Starts a new session that reads the checkpoint. |

`proj open` also takes words from the title (`proj open 21 nvim`) or a path. When several projects match, it asks which one. Outside Rex it runs Claude Code in the current terminal.

## Frontmatter

The state of a project is in its `README.md` frontmatter. `proj` changes only its own properties and keeps the rest of the file as it is.

| Property | Meaning |
|---|---|
| `status` | Where the project stands. `proj record` sets `active` when there is none. |
| `claude_session` | The session that `proj open` resumes. |
| `claude_cwd` | The directory that session was started in. |
| `checkpoint` | The folder, relative to the project, whose `README.md` a new session reads. |

A `README.md` without `claude_session` falls back to the last dated entry under `## Sessions`.

Claude Code deletes old transcripts (`cleanupPeriodDays` in its settings, 30 days by default). A session without a transcript cannot be resumed, and `proj open` then points to `--fresh`.
