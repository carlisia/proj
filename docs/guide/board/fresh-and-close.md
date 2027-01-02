---
title: Start fresh or close a tab
weight: 5
description: Start a new conversation, or close a tab, without losing your work.
---

## Resume or start fresh?

- **Resume with `enter`** when you want the whole conversation back.
- **Start fresh with `R`** when the conversation got too long, or went off in a direction you don't want. The new session starts from what you decided, without the rest of the old conversation.

Claude Code deletes a conversation after 30 days, unless you [keep them longer](../install.md#keep-sessions-for-longer). After that, `enter` starts a fresh session too.

## Start fresh

Type `/proj` in the session first, to save a checkpoint. Then press `R` to start a new conversation for the same project. The new session reads the project's checkpoint first, and continues from there.

**If the project has no checkpoint,** the board asks you first, because the new session would start with nothing from the old session. Press `esc`, type `/proj` in the old session to save a checkpoint, and then press `R` again.

**To go back to the old session,** use the command that the board shows at the bottom after the new session starts. The new tab shows that command too. It looks like this:

```sh
proj record "P-026" --session ID
```

After that, `enter` on the project resumes the old session.

`R` needs a project. To make one from a session, press `P`.

## Close a tab

You're done with a session, but you don't remember whether you saved anything. Press `d`. The board names the tab and the session, and says what would be lost: text you typed but didn't send, work that is going on, a question, or a commit that isn't made.

| Key     | What it does                                                                |
| ------- | --------------------------------------------------------------------------- |
| `enter` | Closes the tab.                                                             |
| `s`     | Has the session save a checkpoint, and then closes the tab.                 |
| `P`     | Makes a project first, for a session that has none.                         |
| `esc`   | Keeps the tab.                                                              |

**The conversation isn't deleted.** `enter` on the project's card resumes it. For a session without a project, the bottom of the board has the command to resume it, until you press another key.

If the tab has other panes, only the session's pane closes.

### Save a checkpoint first

With `s`, the board types `/proj` and the project's number in the session. Once the checkpoint is saved and the turn is over, it closes the tab. To call it off, press `d` on the session again.

But if the session asks you something, fails or saves nothing, or if you type in it, the tab stays open and the board tells you why.

If Rex stops responding while the board types, a part of `/proj` can be left in the session's prompt. The board tells you to check.

<details>
<summary>When s isn't offered</summary>

`s` needs a session that:

- belongs to a project with a number;
- has said something since its last checkpoint;
- has finished its turn, with nothing typed in its prompt;
- has no worker that is working or waiting. Workers that you reported with `proj worker` count too.

If `s` isn't offered, the question tells you which of these is missing, or that the checkpoint is up to date.

If you hide the board while it waits for the checkpoint, it still closes the tab at the end. But if you quit the board, the tab stays open.

</details>

<details>
<summary>When the tab doesn't close</summary>

- **Something changed after the board asked you:** the session started to work, you typed in its prompt, or you opened another pane in that tab. The tab stays open, and the board tells you.
- **Another program is running in front of the agent in that tab.** Ex: you pressed `ctrl+z` and started an editor. Close that editor, or go back to the agent with `fg`, and press `d` again.
- **Rex doesn't respond:** the board has no way to check whether the tab closed. Check in Rex.

</details>

<details>
<summary>When you make a project first</summary>

`P` asks for a title and a category. After you make the project, the board asks about the tab again, and the tab stays open until you answer. If you press `esc` at the title, you're back at that same question.

If the project was made but the link to it failed, the board shows the command that makes the link, and doesn't ask about the tab again.

</details>
