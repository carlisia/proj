---
name: proj
description: "Checkpoint this session into a rex-proj project, so a fresh session can continue the work. Name it by number, title words or path; a category can go before, as in work/26, or alone, as in work/. The word minimal asks for a small checkpoint."
disable-model-invocation: true
argument-hint: "[CATEGORY/][NUMBER|WORDS|PATH] [focus]"
---

Write a **checkpoint** of this session: Markdown files that hold the current, true state of the work, organized by topic and filtered through the focus.

## What this skill does on your computer

Read this before you install it. Here "you" are the person who runs the skill; in the steps below, "you" are Claude and "I" am that person.

**Commands it runs**, and no others:

| Command             | Step | Reads or writes                                                                                                        |
| ------------------- | ---- | ---------------------------------------------------------------------------------------------------------------------- |
| `mkdir`             | 2    | **Writes:** makes a category that you ask for, or a folder for the checkpoint                                          |
| `proj list`         | 1-2  | Reads: lists your projects, with their status or their folder                                                          |
| `proj categories`   | 2    | Reads: lists your categories                                                                                           |
| `proj new`          | 2    | **Writes:** makes the folder of a new project                                                                          |
| `date`              | 2    | Reads: the time, for the name of a new subfolder                                                                       |
| `rex block inspect` | 2    | Reads: asks Rex, when you use it, whether your pane is still there                                                     |
| `rex window rename` | 2    | **Writes:** the name of your Rex tab, and no file                                                                      |
| `git status`        | 3    | Reads: what is not committed; Git may refresh its own index file                                                       |
| `git log`           | 3    | Reads: the commits                                                                                                     |
| `git diff`          | 3    | Reads: what has changed; Git may refresh its own index file                                                            |
| `git show`          | 3    | Reads: what a commit has                                                                                               |
| `grep`              | 3    | Reads: searches all transcripts for a phrase, only when you paste a status from another session                        |
| `echo`              | 1, 3 | Reads: the folder that `REXPROJ` names, and the ID of this session                                                     |
| `ls`                | 1-3  | Reads: whether a path is there, what the folder for the checkpoint holds, and the path of this session's transcript    |
| `proj record`       | 4    | **Writes:** the session, its folder, a status and the place of the checkpoint, at the top of the project's `README.md` |

**Commands it names and never runs:** `go install`, `proj open`, `cd` and `claude --resume`. They are for you.

**What it reads:** this conversation, the folders of your projects, the files that the work is about, their Git history, and Claude Code's transcripts, which are in `projects` under `~/.claude` or the folder that `CLAUDE_CONFIG_DIR` names. It needs the path of this session's transcript, and `proj record` looks up there where this session was started, and the one that it replaces on the project. It searches and opens those of other sessions only when you paste a status from one.

**Where it writes:** in the folder of the project, under the folder that `REXPROJ` names, which has to be there. Nowhere else, unless you give a path as PROJECT: then it writes there. It writes text files, with Claude Code's own file tools. `proj record` writes the project's `README.md`, which is outside the folder that `REXPROJ` names when that file is a link to a note elsewhere.

**What it never does:** it makes no network request, installs nothing, deletes no file, runs no script that it writes, and never writes the value of a credential. It does rewrite an earlier checkpoint of the same work, and drops what is no longer true. The two Rex commands talk to the Rex server that your terminal belongs to, and can start a local Rex server when none runs. What Claude reads becomes part of the conversation, as in any session.

**What holds it to this:** the steps are instructions to Claude, and no sandbox. The skill gives itself no permissions, so Claude Code asks you before a command whenever your settings say so.

Claude: this list is your limit. When a step seems to need a command, a place or an access that is not in it, stop and ask me.

## The reader

Write the checkpoint for a **cold reader**: a fresh LLM coding agent, and me tomorrow, unless the arguments name someone else. A cold reader has these files and the project, and nothing from this conversation. They can continue without asking me anything already settled here.

## Arguments

Arguments: $ARGUMENTS

- **PROJECT:** what opens the arguments, when that is one of these:
  - **A path:** it starts with `/`, `~`, `./` or `../`, is `.` or `..`, or has a slash and names something that exists. It may contain unquoted spaces: take the longest opening that exists. When none does and you cannot tell where the path ends, or it is still a placeholder, ask me. A path to a file means the folder that holds it.
  - **A category and a slash,** right before a number or title words (`work/26`), or alone (`work/`), as it also is when the words after it match no title there. `proj categories` lists the names, which can have spaces (`side projects/26`); letter case does not matter. When the folder this session works in has one by that path too, ask me which I mean.
  - **A number** (`26`, `P-026`) **or words from a project's title.** Words after a number are part of PROJECT when they are the rest of that project's name, or when several projects have the number and the words match one title. Else they are the focus.
- **No PROJECT:** words that match no title are the focus. A category's name without a slash does not name the category: it is a title word or the focus, like any other word. Ask me when a word could be either and the work leaves doubt. An opening with a slash that is no path and names no category (`and/or`, or a category mistyped) never makes a folder: unless it plainly is the focus, name the categories there are and ask me.
- **Focus:** everything else, e.g. "Checkpoint root-cause findings from this debugging investigation". When absent, the focus is a handoff of the session's main line of work.
- **Minimal:** the words ask for something small ("minimal", "minimum", a tracker, "just a list"). It changes only which files step 4 writes. Unless they do, write all of them.

## 1. Check the setup

- **No `proj` command, or one that does not know `proj list`:** stop, and tell me to install it, which also updates an older one, as https://github.com/carlisia/rex-proj#install says: with Go, `go install github.com/carlisia/rex-proj/cmd/proj@latest`; without Go, the archive for my computer from https://github.com/carlisia/rex-proj/releases/latest. Do not install it yourself, and do not number a folder by hand.
- **`echo "$REXPROJ"` prints nothing, or no absolute path:** stop, even when PROJECT is a path, because `proj record` needs it too. Ask me to set it in my shell's startup file to the folder that will hold my projects, and to tell you the path. Then go on with `REXPROJ="<path>"` in front of every `proj` command, since this session still has the old value.
- **The folder that `REXPROJ` names is not there:** stop, and tell me the path. It can be a typing mistake, or a disk that is not connected, so do not make the folder: ask me to make it, or to name another.

In every command below, quote what you fill in so that the shell takes it as plain text, also when it has a quote, a `$` or a backtick. Write a `~` that opens a path as my home folder, since quotes keep the shell from doing that.

Done when `proj list --inactive` exits 0. It lists all my projects. When there are none yet, `proj new` makes the first one.

## 2. Settle the folder

Each category has numbers of its own, so `personal/P-026` and `work/P-026` are two projects.

- **PROJECT is a number or title words:** `proj list "<number or word>"` finds it, in a category as `proj list "side projects/26"`. While several match, add the next word as an argument of its own; a whole name, such as `work/P-026 Gaps skill`, is one argument. Take the project under the heading `PROJECT` when its title and notes fit this work, whatever else matches under `IN ANOTHER CATEGORY`: that is any category but the one the board showed last. When all matches are there, ask me. When no project has the number, stop and tell me.
- **PROJECT is a path:** that folder. When it is missing, make it with `mkdir -p "<path>"`.
- **PROJECT is a category alone:** the project in it that covers this work, from `proj list --inactive "<category>/"`, or else a new one there. The category is settled: look in no other, and do not ask.
- **No PROJECT, but one covers this work:** that project, from the list of step 1.
- **None does:** run `proj new "<short title>"` and use the folder it prints. The command claims the number under a lock, because several sessions can checkpoint at once. Where `proj categories` lists any, run `proj new --category "<name>" "<short title>"`, and ask me which one unless I said it or the work leaves no doubt: without `--category` the command stops, since a session has no terminal to answer in. Make a category only when I ask for one, with `mkdir "<folder that REXPROJ names>/<name>"`.

`proj list --paths "<whole name>"` prints the folder of a listed project.

**Ask me first when the project is ambiguous**, before you make, write or rename anything: several projects are left under `PROJECT`, the project I named is about other work, or several projects could cover this work. Name the candidates, each with its category (`personal/P-026`), with a new project as one of them.

Then look with `ls` at what the folder already holds, including timestamped subfolders:

- **An earlier checkpoint of this work:** update it in place. A `README.md` is one only when it has a section headed **Sessions** that lists session IDs, as step 4 writes it, or when `checkpoint` in the frontmatter of the project's `README.md` names its subfolder. A `.` there names none: rex-proj writes that above notes of mine too. Carry forward what is still true, even when this conversation never mentions it, and keep any section I added. A section headed **Resume Prompt** is none of mine: it is the old name of **Fresh Session Prompt**. Move what it holds under the new heading, bring it up to date like the rest, and drop the old heading, so that the checkpoint never has both. When there are several checkpoints, the current one is in the subfolder that `checkpoint` in the frontmatter of the project's `README.md` names.
- **Only other files, also a `README.md` with any other text:** they are mine. Read them, leave them as they are, but for the frontmatter that `proj record` writes, and write to a new subfolder named for the time that `date +%Y-%m-%d-%H%M` prints. Make it with `mkdir "<folder>/<time>"`.
- **Nothing, or a `README.md` with frontmatter alone:** write in the folder itself.

Name this session's terminal tab after the project's folder:

- **In Rex, where `REX_BLOCK` is set:** run `rex block inspect "$REX_BLOCK" >/dev/null && rex window rename "<folder name>"`. It worked when it exits 0 and prints nothing. Keep the `inspect`: when `REX_BLOCK` is stale, `rename` alone takes the active tab, which may belong to other work.
- **Anywhere else:** there is no tab to rename.

Done when the folder exists, you have read every checkpoint file already in it, and the tab is renamed or you know why not.

## 3. Establish what is true now

Go through the whole conversation, then check each status you are about to record against the project itself, read-only: read its files, and ask Git with `git status`, `git log`, `git diff` and `git show`. Run nothing else for it: what only another command could check, such as a test, stays as this conversation last saw it, or is untested. A status from earlier in the session is a lead, not a fact. Where my instructions changed, the latest one wins; earlier ones that nothing replaced are still active.

When the arguments paste a status that this conversation did not produce, the work belongs to another session. Find its transcript with an exact phrase from the paste, one of letters, digits and spaces alone: `grep -lF -e "<phrase>" "${CLAUDE_CONFIG_DIR:-$HOME/.claude}"/projects/*/*.jsonl`, ignoring this session's own file. Read only the passages the pasted items need, and list that session under Sessions as the source of the work. When nothing matches, work from the paste and say so in `README.md`.

Get this session's ID from `echo "$CLAUDE_CODE_SESSION_ID"` and its transcript from `ls "${CLAUDE_CONFIG_DIR:-$HOME/.claude}"/projects/*/"$CLAUDE_CODE_SESSION_ID".jsonl`. When the variable is empty, record the session as unknown.

Done when every status is one you checked, or one you will tag as unchecked.

## 4. Write the files

**Keep exact:** file paths, symbol names, commands, flags and environment variables that worked; error signatures, numbers and benchmarks; caveats and invariants; agreed schemas, interfaces and key text that the project does not already hold; my standing instructions, in my own words.

**Cut:** the order things happened in; superseded drafts, whose failures get one line each under Dead Ends; anything on disk, which you point to by path and symbol name, since line numbers drift; tangents outside the focus.

When unsure whether a specific value, path or instruction matters, keep it and cut narrative instead. Label what you could not establish as unknown. For a credential, record where it is stored, never its value, also where it is part of a command, an error or something I said.

Each fact goes in one file, and the others link to it. Omit a section that has nothing to say, except Why.

**Minimal** writes `README.md` alone: Why, Done When, the items as checklists grouped by who acts next (each with any command or open question it needs), Standing Instructions, Fresh Session Prompt, Sessions. Otherwise write all four files, plus `artifacts/` for standalone scripts, reproducers, payloads or drafts that exist only in this chat.

Once `README.md` is written, run `proj record "<folder that holds it>"` with the folder's full path. It stores this session in the project's frontmatter, so that `proj open` can resume it later, and prints the directory the session was started in, which the Sessions line needs. The frontmatter belongs to rex-proj: when you update a `README.md`, keep its frontmatter exactly as it is. Skip this when the session ID is unknown.

### `README.md`, the entry point, under ~60 lines

Open with the project's name and one line stating the focus you used.

- **Why:** the problem or question that started the work, what surfaced it (a bug, a measurement, a request, a side effect of other work), and what goes wrong or stays blocked if nobody does it. Concrete facts with their source. Someone who knows nothing of the project can finish this section and say whether the work is still worth doing.
- **Objective & Done Criteria:** the goal, the scope, and what counts as finished.
- **Current Status:** what is working, settled, in progress, or not started.
- **Do Next:** the top 2-3 steps, with a link to the full list.
- **Standing Instructions:** every constraint and preference I gave for this work that is still active (style, tools, scope limits, things to avoid), quoted. Rules from my global or project `CLAUDE.md` load in every session, so leave them there.
- **File Map:** one line per file written.
- **Sessions:** one line per session that wrote this checkpoint, newest last: the date, the session ID, whether the tab was renamed, the transcript path, and the command that reopens it, `cd "<directory that proj record printed>" && claude --resume <session id>`. Add your line below the earlier ones.

### `01-decisions-and-dead-ends.md`

- **Constraints & Invariants:** hard rules, environment quirks and requirements uncovered during the session.
- **Settled Decisions:** the choice, the tradeoff behind it, and whether I decided it or you assumed it.
- **Dead Ends:** what was tried or considered and ruled out, with the exact failure, so nobody proposes it again.

### `02-working-state.md`

Tag each item VERIFIED (tested or observed), UNTESTED (done but not checked), or ASSUMED (inferred).

- **Current Design:** how the solution, system or draft fits together now.
- **Work Completed:** meaningful changes and where they are.
- **Reference & Gotchas:** exact commands, paths, edge cases, test and repro steps, and minimal canonical snippets.

### `03-next-steps.md`

- **Remaining Actions:** an ordered checklist of concrete tasks, with dependencies.
- **Open Questions & Blockers:** what needs an answer, what is blocking progress, and assumptions still to validate.
- **Fresh Session Prompt:** a self-contained 5-8 line prompt in a fenced block that I can paste into a fresh session. It sends the agent to `README.md` first, then to the other files as needed.

Done when every file is written and `proj record` printed `recorded session`, or the session ID is unknown.

## 5. Read it cold

Reread the files from disk as the cold reader. List every question you would have to ask me before you could continue. Done when each one is answered in the files or listed under Open Questions (in the checklists, for minimal), and every decision, failed attempt and instruction in this conversation is in a file or on the Omission Receipt.

## 6. Reply

Reply in chat with only:

1. The exact path of each file written, and why the tab was not renamed, if it was not.
2. Each folder you made besides that of the project. For a folder outside the projects, also that the board does not show it, and that only `proj open <path>` finds it.
3. **Omission Receipt:** one line for every substantive subtopic, tangent or draft you left out, so I can rescue anything important before closing the session. This stays in chat, out of the files.
