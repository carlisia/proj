---
name: rex-proj-checkpoint
description: "Checkpoint this session into a rex-proj project, so a fresh session can continue the work. Name it by number, title words or path; a category can go before, as in work/26, or alone, as in work/. The word minimal asks for a small checkpoint."
disable-model-invocation: true
argument-hint: "[CATEGORY/][NUMBER|WORDS|PATH] [focus]"
---

Write a **checkpoint** of this session: Markdown files that hold the current, true state of the work, organized by topic and filtered through the focus.

## What this skill does on your computer

Read this before you install it. Here "you" are the person who runs the skill; in the steps below, "you" are Claude and "I" am that person.

**Commands it runs**, and no others:

| Command                 | Step | Reads or writes                                                                                                                                                                                                    |
| ----------------------- | ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `mkdir`                 | 2    | **Writes:** makes a category that you ask for, or a folder for the checkpoint                                                                                                                                      |
| `proj list`             | 1-2  | Reads: lists your projects, with their status or their folder                                                                                                                                                      |
| `proj categories`       | 2    | Reads: lists your categories                                                                                                                                                                                       |
| `proj new`              | 2    | **Writes:** makes the folder of a new project                                                                                                                                                                      |
| `proj checkpoint begin` | 2    | **Writes:** a copy of the checkpoint as it is before this session rewrites it, in rex-proj's own folder and not among your projects                                                                                |
| `rex block inspect`     | 2    | Reads: asks Rex, when you use it, whether your pane is still there                                                                                                                                                 |
| `rex window rename`     | 2    | **Writes:** the name of your Rex tab, and no file                                                                                                                                                                  |
| `git status`            | 3    | Reads: what is not committed; Git may refresh its own index file                                                                                                                                                   |
| `git log`               | 3    | Reads: the commits                                                                                                                                                                                                 |
| `git diff`              | 3    | Reads: what has changed; Git may refresh its own index file                                                                                                                                                        |
| `git show`              | 3    | Reads: what a commit has                                                                                                                                                                                           |
| `grep`                  | 3    | Reads: searches all transcripts for a phrase, only when you paste a status from another session                                                                                                                    |
| `echo`                  | 1, 3 | Reads: the folder that `REXPROJ` names, and the ID of this session                                                                                                                                                 |
| `ls`                    | 1-2  | Reads: whether a path is there, and what the folder for the checkpoint holds                                                                                                                                       |
| `proj record`           | 4    | **Writes:** the session, its folder, a status and the place of the checkpoint, at the top of the project's `README.md`, and that copy anew. Reads the copy, to name what the checkpoint had before and has no more |

**Commands it names and never runs:** `go install` and `proj open`. They are for you.

**What it reads:** this conversation, the folders of your projects, the files that the work is about, their Git history, and Claude Code's transcripts, which are in `projects` under `~/.claude` or the folder that `CLAUDE_CONFIG_DIR` names. `proj record` looks up there where this session was started, and the one that it replaces on the project. It searches and opens those of other sessions only when you paste a status from one.

**Where it writes:** in the folder of the project, under the folder that `REXPROJ` names, which has to be there, and nowhere else. It writes text files, with Claude Code's own file tools. `proj record` writes the project's `README.md`, which is outside the folder that `REXPROJ` names when that file is a link to a note elsewhere. It writes through such a link only to a file whose name ends in `.md`, and refuses any other. `proj checkpoint begin` and `proj record` keep one copy of the checkpoint's files for each project, in `Library/Caches/proj` under your home folder.

**What it never does:** it makes no network request, installs nothing, deletes no file, runs no script that it writes, and never writes the value of a credential. It does rewrite an earlier checkpoint of the same work. It takes no entry out of `01-decisions-and-dead-ends.md` and none of your standing instructions out of the checkpoint: one that no longer holds moves, as step 4 says. It changes nothing that `log.md` has already. The two Rex commands talk to the Rex server that your terminal belongs to, and can start a local Rex server when none runs. What Claude reads becomes part of the conversation, as in any session.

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

Done when `proj list` exits 0. It lists all my projects. When there are none yet, `proj new` makes the first one.

## 2. Settle the folder

Each category has numbers of its own, so `personal/P-026` and `work/P-026` are two projects.

- **PROJECT is a number or title words:** `proj list "<number or word>"` finds it, in a category as `proj list "side projects/26"`. While several match, add the next word as an argument of its own; a whole name, such as `work/P-026 Gaps skill`, is one argument. It looks in every category. When one project is left, take it when its title and notes fit this work. When several are left, also in different categories, ask me. When no project has the number, stop and tell me.
- **PROJECT is a path:** that folder, when it is in the folder that `REXPROJ` names. When it is missing there, make it with `mkdir -p "<path>"`. When it is anywhere else, such as in a Git repository, write nothing there: a project lies in my workspace, and remembers by itself the directory that this session was started in. Say so, and ask me whether to make a project for this work.
- **PROJECT is a category alone:** the project in it that covers this work, from `proj list "<category>/"`, or else a new one there. The category is settled: look in no other, and do not ask.
- **No PROJECT, but one covers this work:** that project, from the list of step 1.
- **None does:** run `proj new "<short title>"` and use the folder it prints. The command claims the number under a lock, because several sessions can checkpoint at once. Where `proj categories` lists any, run `proj new --category "<name>" "<short title>"`, and ask me which one unless I said it or the work leaves no doubt: without `--category` the command stops, since a session has no terminal to answer in. Make a category only when I ask for one, with `mkdir "<folder that REXPROJ names>/<name>"`.

`proj list --paths "<whole name>"` prints the folder of a listed project.

**Ask me first when the project is ambiguous**, before you make, write or rename anything: several projects are left under `PROJECT`, the project I named is about other work, or several projects could cover this work. Name the candidates, each with its category (`personal/P-026`), with a new project as one of them.

Then look with `ls` at what the folder already holds, including subfolders:

- **An earlier checkpoint of this work:** update it in place. A `README.md` is one only when it has a section headed **Sessions** that lists session IDs, as step 4 writes it, or when `checkpoint` in the frontmatter of the project's `README.md` names its subfolder. A `.` there names none: rex-proj writes that above notes of mine too. Carry forward what is still true, even when this conversation never mentions it, and keep any section I added. A section headed **Resume Prompt** is none of mine: it is the old name of **Fresh Session Prompt**. Move what it holds under the new heading, bring it up to date like the rest, and drop the old heading, so that the checkpoint never has both. When there are several checkpoints, the current one is in the subfolder that `checkpoint` in the frontmatter of the project's `README.md` names.
- **An earlier checkpoint of other work:** a project has one checkpoint, so this work gets a project of its own. Make it as for "None does" above, write there, and say so in your reply. Only when I said that this work belongs in this project does it become part of that checkpoint: then update it in place, and keep all that it says of the other work.
- **Only other files, also a `README.md` with any other text:** they are mine. Read them, leave them as they are, but for the frontmatter that `proj record` writes, and write to a new subfolder named `checkpoint`. Make it with `mkdir "<folder>/checkpoint"`. When something of mine has that name already, ask me. A `log.md` as step 4 writes it is not mine but the project's: a folder with that alone counts as empty.
- **Nothing, or a `README.md` with frontmatter alone:** write in the folder itself.

If the project's `README.md` has the lines of a git conflict (`<<<<<<<`, `=======`, `>>>>>>>`) in its frontmatter, write nothing and tell me to resolve it first.

Before you change a file there, run `proj checkpoint begin "<folder that holds the checkpoint, or will>"` with the folder's full path. It keeps a copy of the checkpoint as it is now, for `proj record` to compare with in step 4, and prints what the folder holds.

- **It says that another session began a checkpoint there and did not record it:** tell me, and wait for my word.
- **It names entries that the last `proj record` named and that are still not back:** put each one back in step 4, as it says. It names them this once.
- **It says that `README.md` gave no entry:** no standing instruction there is a list item under `## Standing Instructions`, so none is watched. Write them as step 4 says, and lose none.
- **`proj` answers that it does not know the command:** it is an older one. Go on without the copy, and say in your reply that nothing was compared.
- **It fails in any other way,** also when it says that the folder is not in my workspace: stop, and tell me what it printed. Rewrite nothing.

Name this session's terminal tab after the project's folder:

- **In Rex, where `REX_BLOCK` is set:** run `rex block inspect "$REX_BLOCK" >/dev/null && rex window rename "<folder name>"`. It worked when it exits 0 and prints nothing. Keep the `inspect`: when `REX_BLOCK` is stale, `rename` alone takes the active tab, which may belong to other work.
- **Anywhere else:** there is no tab to rename.

Done when the folder exists, you have read every checkpoint file already in it, `proj checkpoint begin` has kept its copy or `proj` does not know that command, and the tab is renamed or you know why not.

## 3. Establish what is true now

Go through the whole conversation, then check each status you are about to record against the project itself, read-only: read its files, and ask Git with `git status`, `git log`, `git diff` and `git show`. Run nothing else for it: what only another command could check, such as a test, stays as this conversation last saw it, or is untested. A status from earlier in the session is a lead, not a fact. Where my instructions changed, the latest one wins; earlier ones that nothing replaced are still active.

When the arguments paste a status that this conversation did not produce, the work belongs to another session. Find its transcript with an exact phrase from the paste, one of letters, digits and spaces alone: `grep -lF -e "<phrase>" "${CLAUDE_CONFIG_DIR:-$HOME/.claude}"/projects/*/*.jsonl`, ignoring this session's own file. Read only the passages the pasted items need, and list that session under Sessions as the source of the work. When nothing matches, work from the paste and say so in `README.md`.

Get this session's ID from `echo "$CLAUDE_CODE_SESSION_ID"`. When that gives you none, `proj record` prints it in step 4.

Done when every status is one you checked, or one you will tag as unchecked.

## 4. Write the files

**Keep exact:** file paths, symbol names, commands, flags and environment variables that worked; error signatures, numbers and benchmarks; caveats and invariants; agreed schemas, interfaces and key text that the project does not already hold; my standing instructions, in my own words.

**Cut:** the order things happened in, which `log.md` has by day; superseded drafts, whose failures get one line each under Dead Ends; anything on disk, which you point to by path and symbol name, since line numbers drift; tangents outside the focus.

**Never take out:** an entry that an earlier checkpoint has in `01-decisions-and-dead-ends.md`, or one of its Standing Instructions. Keep each one in its own words, and add to it what has changed. A decision or a constraint that no longer holds moves to Dead Ends, with what replaced it and why. A standing instruction that I withdrew moves to Settled Decisions, with what I said. Only I take one out, by hand.

When unsure whether a specific value, path or instruction matters, keep it and cut narrative instead. Label what you could not establish as unknown. For a credential, record where it is stored, never its value, also where it is part of a command, an error or something I said.

Each fact goes in one file, and the others link to it; `log.md` alone may repeat one. Omit a section that has nothing to say, except Why.

**Minimal** writes `log.md`, and a `README.md` with Why, Done When, the items as checklists grouped by who acts next (each with any command or open question it needs), Standing Instructions, Fresh Session Prompt and Sessions. Otherwise write all five files, plus `artifacts/` for standalone scripts, reproducers, payloads or drafts that exist only in this chat.

Once `README.md` is written, run `proj record "<folder that holds it>"` with the folder's full path. It stores this session in the project's frontmatter, so that `proj open` can resume it later. The frontmatter belongs to rex-proj: when you update a `README.md`, keep its frontmatter exactly as it is. Run it also when you could not read the session ID: it knows the session by itself, and prints the ID after `recorded session`, for your line under Sessions. When it says instead that the session is as it was, this session has no ID: record it as unknown.

`proj record` also compares the files with the copy from step 2, and prints each entry that the checkpoint had before and has no more. Put each one back, as **Never take out** says, and run `proj record` again, until it names none.

### `README.md`, the entry point, under ~60 lines

Open with the project's name and one line stating the focus you used.

- **Why:** the problem or question that started the work, what surfaced it (a bug, a measurement, a request, a side effect of other work), and what goes wrong or stays blocked if nobody does it. Concrete facts with their source. Someone who knows nothing of the project can finish this section and say whether the work is still worth doing.
- **Objective & Done Criteria:** the goal, the scope, and what counts as finished.
- **Current Status:** what is working, settled, in progress, or not started.
- **Do Next:** the top 2-3 steps, with a link to the full list.
- **Standing Instructions:** every constraint and preference I gave for this work that is still active (style, tools, scope limits, things to avoid), quoted. Write each one as a list item under the heading `## Standing Instructions`: `proj record` watches them there, and a paragraph is none to it. Rules from my global or project `CLAUDE.md` load in every session, so leave them there.
- **File Map:** one line per file written.
- **Sessions:** one line per session that wrote this checkpoint, newest last: the date and the session ID in full. What got done goes in `log.md`. Add your line below the earlier ones. An earlier line keeps its date and its session ID, and loses the transcript path and the command that it may still have: `proj open` reopens a session.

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

### `log.md`, what got done by day

It is in the project's folder, beside the project's own `README.md`, also when the checkpoint is in a subfolder. Only add to it: what it has already stays as it is.

The file starts with the title "# Log", with a heading for each year, month and day below it: "## 2027", "### January", "#### 2027-01-01". Each entry is a list item, such as "- **Got the first worker running.** It takes one job at a time from the jobs table (4e1c9a2). Retries are still open."

- **One entry for each result of this session:** what was made, launched, fixed, decided, ruled out, or finished with other people. Small steps towards one result are one entry together, and upkeep, such as a setting or a cleanup, has none. A session that reached no result adds nothing.
- **The result comes first,** in one bold sentence that can be read alone. After it comes what helps me months later, in two or three sentences: why, the exact commit, file, command or number, and what is still open.
- **The day is the one the work was done on.** Years, months and days all go newest first, and a session of several days has entries under each. Add a year, a month or a day only where it is missing. Under a day that is there already, add yours below the others, and leave out what one of them says already.

Done when every file is written, and `proj record` ran and named no entry that is gone. It printed `recorded session`, or this session has no ID.

## 5. Read it cold

Reread the files from disk as the cold reader. List every question you would have to ask me before you could continue. Done when each one is answered in the files or listed under Open Questions (in the checklists, for minimal), every decision, failed attempt and instruction in this conversation is in a file or on the Omission Receipt, and every entry of the earlier checkpoint's decisions and standing instructions is still in a file.

## 6. Reply

Reply in chat with only:

1. The exact path of each file written, why the tab was not renamed, if it was not, and that nothing was compared, if `proj` did not know `proj checkpoint begin`.
2. Each folder you made besides that of the project. For a folder outside the projects, also that the board does not show it, and that only `proj open <path>` finds it.
3. **Omission Receipt:** one line for every substantive subtopic, tangent or draft you left out, and one, with its text, for every entry that `proj record` or `proj checkpoint begin` named and that is still not back, so I can rescue anything important before closing the session. This stays in chat, out of the files.
4. The two lines of `proj record` that say how to go back to the session before, when it printed them.
