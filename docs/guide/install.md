---
title: Install
weight: 2
description: What you need, and how to install, update and uninstall rex-proj.
---

## Requirements

- **macOS.** No other system is supported.
- **[Rex](https://www.superlogical.com/rex)**, the terminal that rex-proj is made for.
- **[Claude Code](https://code.claude.com/docs/en/setup)**, whose sessions rex-proj lists, opens and resumes. Other agents aren't supported.

These are optional:

- **Codex**, **Amp**, **GitHub Copilot CLI** or **Grok**, signed in, to see their [usage limits](usage-limits.md) beside those of Claude.
- **Git**. When a session has a commit ready, rex-proj runs `git log` to check whether you made it. Your projects don't need to be Git repositories.

## Get the program

These put `proj` in `~/go/bin`, and print its version when it works.

On a Mac with Apple silicon (M1 or later):

```sh
mkdir -p ~/go/bin && curl -fsSL \
  https://github.com/carlisia/rex-proj/releases/latest/download/proj_darwin_arm64.tar.gz \
  | tar -xz -C ~/go/bin proj \
  && ~/go/bin/proj --version
```

On a Mac with Intel:

```sh
mkdir -p ~/go/bin && curl -fsSL \
  https://github.com/carlisia/rex-proj/releases/latest/download/proj_darwin_amd64.tar.gz \
  | tar -xz -C ~/go/bin proj \
  && ~/go/bin/proj --version
```

If you have Go, you can use this instead. It prints nothing. If you set `GOBIN` or `GOPATH`, `proj` is in that folder, so use that folder in the next step.

```sh
go install github.com/carlisia/rex-proj/cmd/proj@latest
```

From a clone of the repository, `go install ./cmd/proj` builds what is checked out.

## Let your shell find it

On a Mac you're in zsh, unless you changed it. The command prints the version again.

In zsh:

```sh
echo 'export PATH="$HOME/go/bin:$PATH"' \
  >> ~/.zshrc && source ~/.zshrc; proj --version
```

In fish:

```sh
fish_add_path ~/go/bin; proj --version
```

In bash:

```sh
echo 'export PATH="$HOME/go/bin:$PATH"' \
  >> ~/.bash_profile && source ~/.bash_profile; proj --version
```

## Choose your workspace

Your **workspace** is the folder that holds your projects. These commands make `~/projects` and print where it is. To use a folder you already have, change `projects` to where that is in your home folder.

Keep it for projects alone, apart from any git repos: any other folder in it becomes a [category](workspace.md#categories), unless its name starts with a dot or an underscore.

In zsh:

```sh
echo 'export REXPROJ="$HOME/projects"' \
  >> ~/.zshrc && source ~/.zshrc; \
  mkdir -p "$REXPROJ" && echo "$REXPROJ"
```

In fish:

```sh
set -Ux REXPROJ "$HOME/projects"; \
  mkdir -p "$REXPROJ" && echo "$REXPROJ"
```

In bash:

```sh
echo 'export REXPROJ="$HOME/projects"' \
  >> ~/.bash_profile && source ~/.bash_profile; \
  mkdir -p "$REXPROJ" && echo "$REXPROJ"
```

## Add the /proj skill

This gives Claude Code the [`/proj` command](skill.md), which saves where your work stands:

```sh
proj skill setup
```

## Your first project

```sh
proj new Website newsletter --open
```

This makes the folder `P-001 Website newsletter` in your workspace and starts a session for it. To see it on the board, run `proj board`.

If the work is already open in a session, type `/proj` there instead, and it becomes a project.

Next, you may want to:

- open the board [with one key](board/floating.md);
- get [alerts on your phone](alerts.md);
- open [the board itself on your phone](board/phone.md);
- group your projects in [categories](workspace.md#categories).

## Keep sessions for longer

You come back to a project after two months, press `enter`, and get a new session instead of the old one. This happens because Claude Code deletes a session's transcript after 30 days, and a session can't be resumed without its transcript. To keep them for a year, add this key to the settings you already have in `~/.claude/settings.json`:

```json
{
  "cleanupPeriodDays": 365
}
```

Transcripts take up disk space, so keep them only as long as you need.

<details>
<summary>When you have this setting in more than one file</summary>

When `proj open` starts a new session because the old session has no transcript on this computer, it prints after how many days Claude Code deletes transcripts, and which file has that setting.

Claude Code uses the first of these that has the key:

1. the settings of your organization;
2. `.claude/settings.local.json` in the main folder of the repository that the session runs in;
3. `.claude/settings.local.json` in the folder the session runs in;
4. `.claude/settings.json` in that folder;
5. `~/.claude/settings.json`.

For the settings of your organization, `proj open` names the file but not your number of days.

</details>

## Complete commands with Tab

Run `proj completion --help` to see the shells that are supported, and `proj completion SHELL --help` for how to set up yours.

## Update

```sh
proj update
```

This installs the latest release, and if you have the `/proj` skill, it updates that too. Add `--dry-run` to see what would change first.

- **From v0.2.0 or older:** there is no `proj update` yet. [Get the program](#get-the-program) again, and use `proj update` from then on.
- **Built from a clone:** pull, and build again.
- **Installed with Homebrew, Nix, MacPorts, mise, asdf or aqua:** update it there.

## Uninstall

1. Quit every board, a hidden one too, and let any `proj update` finish.
2. If you have the `/proj` skill in a second config directory, uninstall it there first: `CLAUDE_CONFIG_DIR=DIRECTORY proj skill uninstall`.
3. Run `proj uninstall`. It lists what it deletes and what it leaves, and asks you first.

**Your projects and your sessions stay as they are.** It deletes the `/proj` skill if rex-proj installed it, the files of rex-proj in your cache folder, and the program itself, unless a package manager installed the program.

To see the list without uninstalling anything, run `proj uninstall --dry-run`. To uninstall without being asked, run `proj uninstall --yes`.

Then delete what you added yourself: the lines with `REXPROJ` and `PROJ_NOTIFY` in your shell's startup file, the completion, and what starts the board in Rex's `init.lua`.

In fish, this clears the two settings:

```sh
set -eU REXPROJ PROJ_NOTIFY
```
