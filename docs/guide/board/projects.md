---
title: Projects
weight: 4
description: Read the cards, and find, move and file your projects.
---

Press `p` to go from the sessions list to your projects, and `p` again to go back.

Your projects are in five columns: `Unsorted`, `Backlog`, `Active`, `Waiting` and `Done`. A project whose session is open has a card, with a stripe in the color of what the session is doing. Any other project is one line.

## What the colors mean

| Color  | State            | What it means                                                              |
| ------ | ---------------- | -------------------------------------------------------------------------- |
| Yellow | `! asks`         | The session waits for your answer, your approval or a sign-in.             |
| Yellow | `$ commit ready` | Its last message has a `git commit` that isn't made yet.                   |
| Red    | `x failed`       | The agent reported an error.                                               |
| Blue   | `* working`      | The session is in a turn, or its workers are.                              |
| Green  | `+ unread`       | Its turn ended, and you haven't seen the answer yet.                       |
| Gray   | `o idle`         | You've seen its last answer, or you haven't sent it anything yet.          |
| Gray   | `? no report`    | Rex has no state for it yet. If Rex has a state that isn't on this list, you see that state's name here. |

The first three need you. What a session is doing never moves its project to another column.

<details>
<summary>How the board finds a question or a commit</summary>

- **A question:** one of the last lines of the message ends in a question mark, or has English words that ask for an answer, such as `Tell me which one you want.` In any other language, only the question mark counts.
- **A commit:** the message has a code block with `git commit` in it. If the message also asks you something, the card says `commit ready` first, and `asks` once the commit is made or cleared.

</details>

## What a card says

From top to bottom:

1. **The project's title**, with the session's state at the right and how long it has lasted, as in `! asks 4m`.
2. **What the session says:** its question, the title of its commit, or the start of its last message. When its turn is over, you see its `Goal` and `Next` instead, but only if the agent wrote a recap. To get a recap, type `/recap` in the session.
3. **Its workers**, if it has any, on up to two lines. A worker that waits for an answer comes first.
4. **Where it is:** its tab, its folder and its git branch, as in `K1  proj/ @ main`.
5. **A button**, on the selected card: `Approve`, `Sign in`, `Answer`, `Commit` or `Open`. Each one takes you to the session's tab, like `enter`. After it is `p Details`, which shows the session's [details](detail.md) when the terminal is wide enough for them.

`Next: (may be done)` means that the session did more work after that recap.

A project without an open session has one of these at the right of its line, and `enter` does what fits:

| It says      | What `enter` does                                  |
| ------------ | -------------------------------------------------- |
| `closed`     | Resumes the session.                               |
| `checkpoint` | Starts a fresh session, which reads the checkpoint. |
| `-`          | Starts the project's first session.                |

<details>
<summary>What a card leaves out, and when</summary>

- **The project's number** is at the bottom of the board while the card is selected.
- **Workers** are not on a card that is `unread` or `idle`, unless you cleared it. The [sessions list](sessions.md) counts them on the session's row.
- **Idle workers** have no line of their own. They are in the count when there are more than two workers.
- **Shell commands** have a line only if nothing else in the session is still running.
- **The folder** is left out when it's the project's own. The branch is left out when the agent recorded none, or when the session has moved to another folder.
- **A tab** shows only when its label starts with a position, such as `K1 - Newsletter`.
- **A status that isn't one of the five columns** is at the right of the project's line, in `Unsorted`.
- **A long title** takes up to two lines and is then cut. On a narrow card, the state has a line of its own.

</details>

## Find a project

Press `/` and type. Every word has to be in the project's number or title. For a project with an open session, its card's text counts too: the tab, the folder, the branch, the question or message, the workers, the goal and the next step.

This also finds the older projects in `Done`, which shows only the 20 you finished last. To see every project, run `proj list`.

The search covers every column, even if you have a filter on. If you have categories, it searches only the category you're in. To search all of them, go to `All` first.

## Show only some of them

Press `tab` to go through the filters: `needs you`, `working`, `unread`, `idle`, and back to all. You can also click a count at the top of the board. `tab` skips a filter if it has nothing to show.

The filter goes with the card you selected. Say you're on `needs you` and you answer a question: the card is now `working`, so the filter changes to `working` and you don't lose your place.

<details>
<summary>When the filter changes by itself</summary>

- **The selected card changes state:** the filter changes to that state, unless you have no filter on, you're searching, or the session closed or has no report.
- **You clear a card with `c`:** the filter stays the same while other cards need you. After you clear the last card, the filter changes to `idle`, with that card selected.
- **The filter has nothing left to show:** the board goes to the nearest filter on the left that has something. If there is none, it shows all your projects.
- **Only other categories have matches:** the filter stays, and the bottom of the board says so, as in `only + unread: none in craft, 2 in other categories (tab)`.

</details>

## Move and order your projects

| Key     | What it does                                                          |
| ------- | --------------------------------------------------------------------- |
| `H` `L` | Moves the project to the previous or next column, which changes its status. |
| `J` `K` | Moves it up or down in `Unsorted` or `Backlog`.                        |
| `m`     | Moves it to another [category](../workspace.md#categories).            |
| `x`     | Makes it inactive, which takes it off the board.                       |

`m` and `x` move the project's folder on your disk, so they ask first: `enter` does it, and `esc` leaves the project where it is.

- **Close its session first.** A session that is still open keeps using the old folder, and can write files there. If the session is open, the board tells you when it asks.
- **`m` gives the project a new number:** the next free one in that category.
- **`x` keeps its number.** The folder goes to `x_inActive/` in the same category. To bring it back, run `proj activate PROJECT`.

Each column has its own order:

- **`Unsorted` and `Backlog`** are in the order you choose.
- **`Active` and `Waiting`** have the latest activity at the top, so `J` and `K` do nothing there.
- **`Done`** has the 20 projects you finished last. Its heading counts all of them, as in `DONE 20/37`. To find an older one, press `/`, or run `proj open` with its number.

<details>
<summary>What counts as activity, and projects that can't be moved</summary>

- **Activity** is when the open session last reported to Rex. Without an open session, it's the time of the session's last message, and without that, when the project's `README.md` was last written. If the `README.md` is newer, its time counts, so a card you just moved is at the top of its new column.
- **Your order is kept.** A project that goes back to `Backlog` is where it was.
- **In `Done`,** projects finished before rex-proj recorded the time come last.
- **A project in no category** isn't moved by `m`. Move its folder into a category yourself, and it keeps its number.
- **A project that is a link to a folder somewhere else** can't be made inactive. `m` offers only the categories where the link would still work. If there are none, move it yourself.
- **Without categories,** `f`, `m` and `x` do nothing. With every project in one category, `f` does nothing and `m` says there is no other.

</details>

## Clear what you don't need to see

Press `c` on a card to say "I've dealt with this" without opening it:

| The card says    | What `c` does                                                   |
| ---------------- | --------------------------------------------------------------- |
| `! asks`         | Clears the question, and the card says `idle`.                  |
| `$ commit ready` | Clears the commit. If there's a question too, `c` again clears it. |
| `+ unread`       | Marks it as read.                                               |
| `o idle`         | Marks it as unread. If you just cleared it, this undoes that.   |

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

`c` does nothing on a session that is `working`, `failed` or has no report. The bottom of the board says why.

</details>

## Use categories

With two or more categories, they have a line of their own at the top, each with its count: `All 31   career 4   learning 6   personal 12`. Press `f` for the next category and `F` for the previous category, or click a category.

`All` shows every project, with each column grouped by category. In a group, `H` `L` and `J` `K` work as usual, but a project stays in its category until you press `m`. Two projects can have the same number there, so the board names them with their category, as in `career/P-004`.

<details>
<summary>Few columns of room, and projects in no category</summary>

- **When they don't all fit,** the line ends with how many are left out, as in `3 more >`. Click that to go to the first category that was left out. You always see the category you're in.
- **Projects in no category** are under `in no category`, right after `All`, until you file the last one.
- **With one category,** its name is in the first line of the board, as in `in personal`.
- **The board opens** in the category it showed last. That name is in the file `proj/category` in your cache folder (`~/Library/Caches` on macOS), and the commands use it too.
- **A category named `All`** shows as `All/`.

</details>

## Copy text from a card

Drag over the card of an open session and let go. The text is on your clipboard, without the outline, and the bottom of the board says `copied 2 lines`. Text that the card cuts off is copied as it shows. For the whole message, go to the [session's details](detail.md).

Dragging never opens a session or moves a card.
