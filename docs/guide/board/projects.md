---
title: Projects
weight: 4
description: Read the cards, and find, move and file your projects.
---

Press `p` to go from the sessions list to your projects, and `p` again to go back.

A project whose session is open has a card, with a stripe in the color of [what the session is doing](_index.md#what-a-session-is-doing). Any other project is one line. What a session is doing never moves its project to another column.

## What a card says

Under the title is what the session says: its question, the title of its commit, or the start of its last message. When its turn is over, you see its `Goal` and `Next` instead, but only if the agent wrote a [recap](detail.md#recaps).

At the bottom is where the session is: its tab, its folder and its git branch, as in `K1  proj/ @ main`.

A project without an open session has one of these at the right of its line, and `enter` does what fits:

| It says      | What `enter` does                                  |
| ------------ | -------------------------------------------------- |
| `closed`     | Resumes the session.                               |
| `checkpoint` | Starts a fresh session, which reads the checkpoint. |
| `-`          | Starts the project's first session.                |

## Find a project

Press `/` and type. Every word has to be in the project's number or title. For a project with an open session, its card's text counts too: the tab, the folder, the branch, the question or message, the workers, the goal and the next step.

This also finds the older projects in `Done`, which shows only the 20 you finished last. To see every project, run `proj list`.

The search covers every column, even if you have a filter on. If you have categories, it searches only the category you're in. To search all of them, go to `All` first.

## Show only some of them

Press `tab` to go through the filters: `needs you`, `working`, `unread`, `idle`, and back to all. You can also click a count at the top of the board.

The filter goes with the card you selected. Say you're on `needs you` and you answer a question: the card is now `working`, so the filter changes to `working` and you don't lose your place.

## Move and order your projects

Use `H` and `L` to move a project to another column, which changes its status. Use `m` to move it to another [category](../workspace.md#categories), and `x` to make it inactive, which takes it off the board.

**`m` and `x` move the project's folder on your disk,** so they ask you first.

- **Close its session first.** A session that is still open keeps using the old folder, and can write files there. The board tells you if the session is open.
- **Links in your notes can break.** A link that spells out the old folder doesn't find the new one.
- **`m` gives the project a new number:** the next free one in that category.
- **`x` keeps its number.** The folder goes to `x_inActive/` in the same category. To bring it back, run `proj activate PROJECT`.

In `Unsorted` and `Backlog`, you choose the order with `J` and `K`. `Active` and `Waiting` have the latest activity at the top. `Done` has the 20 projects you finished last. To find an older one, press `/`.

<details>
<summary>Projects that can't be moved</summary>

- **A project in no category** isn't moved by `m`. Move its folder into a category yourself, and it keeps its number.
- **A project that is a link to a folder somewhere else** can't be made inactive. `m` offers only the categories where the link would still work. If there are none, move it yourself.

</details>

## Clear what you don't need to see

Press `c` on a card to say "I've dealt with this" without opening it:

- **A question or a commit** is cleared, and the card says `idle`.
- **An unread answer** is marked as read.
- **An idle card** is marked as unread. If you just cleared that card, this undoes it.

This sends nothing to the session, so it still waits for your answer. The card still shows the question or the commit's title, with `cleared` before the state. When the session says or reports something new and still waits for you, the card needs you again.

You don't have to press `c` every time. When you read the answer in its tab, `unread` changes to `idle`. When you make the commit, the card stops saying `commit ready`.

<details>
<summary>When a commit counts as made, and when an answer counts as read</summary>

**A commit counts as made** when `git log` has one with the same title. If you amend or undo that commit later, or leave the branch, the card doesn't say `commit ready` again.

- rex-proj checks the repository that the session is in, and any that it worked in during the 40 minutes before. That includes a repository that a command used through `cd` or `git -C`.
- The title is the text in quotes after `-m` or `--message`. In single quotes, `\'` is an apostrophe, as in fish. If rex-proj can't read the title, like when it starts with `$(`, then any later commit counts: in the main folder of a repository that the code block names, or if it names none, where the session was or in the main folder of another repository that it worked in.
- In that case, commits that come from a pull, a merge, a rebase, a cherry-pick or another branch don't count, and neither do those in a linked worktree of another repository.

**An answer counts as read** when you:

- press `c`, open the card from the board, or make the commit it offered;
- go to its Rex tab from another tab;
- or, on a Mac, were in its tab when the turn ended, with Rex in front, and use a key or the mouse 3 seconds or more later. Until then it stays `unread`, in case you stepped away. Keys that go to a floating board over the session don't count.

**What you clear is cleared everywhere:** on every board on this computer, after a restart too, and in Rex, where the tab is marked as read and the count on the Dock icon goes down. Marking it in Rex needs the Rex app.

</details>

## Use categories

With two or more categories, they have a line of their own at the top. Press `f` for the next category and `F` for the previous category, or click a category.

`All` shows every project, with each column grouped by category. Two projects can have the same number there, so the board names them with their category, as in `career/P-004`.

The board opens in the category it showed last, and [the commands use that category too](../commands.md#how-to-say-which-project-you-mean).
