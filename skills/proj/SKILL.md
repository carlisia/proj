---
name: proj
description: "Checkpoint this session into a proj project, so a fresh session can continue the work. PROJECT is a number, title words or a path."
disable-model-invocation: true
argument-hint: "[PROJECT] [focus]"
---

Write a **checkpoint** of this session: a `README.md` with the current state of the work, for a **cold reader** who has that file and the project's files, and nothing from this conversation.

Arguments: $ARGUMENTS

They can open with a PROJECT: a number such as `26`, a number in a category such as `work/26`, words from a project's title, or a path. Everything else is the focus. Without a focus, checkpoint the session's main line of work.

## 1. Check the setup

- **No `proj` command:** stop and tell me to run `go install github.com/carlisia/rex-proj/cmd/proj@latest`.
- **`REXPROJ` is unset, or not an absolute path:** stop, even when PROJECT is a path. Ask me to set it in my shell's startup file to the folder that will hold my projects, and to tell you the path. Then go on with `REXPROJ="<path>"` in front of every `proj` command, since this session still has the old value.
- **`$REXPROJ/01 Projects` is missing:** run `mkdir -p "$REXPROJ/01 Projects"`, which makes the vault too.

Done when `$REXPROJ/01 Projects` exists.

## 2. Settle the folder

Projects are the folders named `P-<number> <title>` in `$REXPROJ/01 Projects` and its `x_inActive` subfolder. Any other folder there is a **category**, unless its name starts with a dot: it has projects and an `x_inActive` of its own, and numbers of its own, so `personal/P-026` and `work/P-026` are two projects. A bare number is one of the category that the board showed last, which `proj open` and `proj record` know: when several categories have the number, ask me which one.

- **PROJECT is a number or title words:** that project, when its title and `README.md` fit this work. When no project has the number, stop and tell me.
- **PROJECT is a path:** that folder. Create it if it is missing.
- **No PROJECT, but one covers this work:** that project.
- **None does:** run `proj new "<short title>"` and use the folder it prints. `proj` picks the number, since other sessions may be making projects too. Where there are categories, which `proj categories` lists, run `proj new --category <name> "<short title>"`, and ask me which one unless I said it or the work leaves no doubt. Make a category only when I ask for one, with `mkdir`.

**Ask me first when the project is ambiguous**, before you make or write anything: the opening words fit several titles, the project I named is about other work, or several projects could cover this work. Name the candidates, with a new project as one of them.

A project can keep its checkpoint in a subfolder, which `checkpoint` in the frontmatter of its `README.md` names. Then that subfolder is the folder, unless PROJECT is a path.

Name this session's terminal tab after the project's folder:

- **In Rex, where `REX_BLOCK` is set:** run `rex block inspect "$REX_BLOCK" >/dev/null && rex window rename "<folder name>"`. It worked when it exits 0 and prints nothing. Keep the `inspect`: when `REX_BLOCK` is stale, `rename` alone takes the active tab, which may belong to other work.
- **Anywhere else:** there is no tab to rename.

Done when the folder exists, you have read any `README.md` in it, and the tab is renamed or you know why not.

## 3. Write `README.md`

Check each status against the files themselves before you write it down, and mark what you could not check as unchecked. Point to what is on disk by path instead of copying it. For a credential, write where it is stored, never its value.

Update an existing `README.md` in place: keep what is still true and whatever I wrote. Its frontmatter belongs to `proj`, so leave that exactly as it is.

- **Why:** the problem that started this, and what counts as done.
- **Status:** what works, what is in progress, what is untested.
- **Next:** the remaining steps in order, with exact commands, and the open questions.
- **Decisions and dead ends:** each choice with its reason, and each failed attempt with its exact error.
- **Instructions:** the constraints I gave for this work that still hold, in my words.

Done when a cold reader could take the first step under Next without asking me anything, and every decision, failed attempt and constraint in this conversation is in the file or on your list of what you left out.

## 4. Record the session

Run `proj record "<folder>"` with the folder's full path. Done when it prints `recorded session`.

## 5. Reply

- The path of the `README.md`.
- Why the tab was not renamed, if it was not.
- Each folder you made for the vault.
- For a folder outside the projects: the board does not show it, and only `proj open <path>` finds it.
- What you left out of the file, one line for each topic.
