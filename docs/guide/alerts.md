---
title: Alerts
weight: 6
description: Get told when a session needs you, on your phone if you like.
---

You start a session on a big job and go make lunch. Two minutes later, it stops to ask you a question, and you find out an hour later.

With alerts, your phone tells you right away. rex-proj runs a command that you choose each time a session in Rex starts to need you: when it asks you something, has a commit ready, or fails.

## Get alerts on your phone

This uses [ntfy](https://ntfy.sh), a free app that shows a notification for each message sent to a topic.

1. Install the ntfy app on your phone, and subscribe to a topic. **Pick a name that nobody can guess:** anyone who has that name can read your alerts, and your alerts have the text of your sessions' questions.
2. Run the command for your shell, with the name of your topic in place of `<your-topic>`.

   In zsh:

   ```sh
   cat >> ~/.zshrc <<'EOF'
   export PROJ_NOTIFY='curl -fsS \
     -H "Title: $PROJ_NOTIFY_NAME" \
     -d "$PROJ_NOTIFY_STATE: $PROJ_NOTIFY_TEXT" \
     https://ntfy.sh/<your-topic>'
   EOF
   ```

   In fish:

   ```sh
   set -Ux PROJ_NOTIFY 'curl -fsS \
     -H "Title: $PROJ_NOTIFY_NAME" \
     -d "$PROJ_NOTIFY_STATE: $PROJ_NOTIFY_TEXT" \
     https://ntfy.sh/<your-topic>'
   ```

   In bash:

   ```sh
   cat >> ~/.bash_profile <<'EOF'
   export PROJ_NOTIFY='curl -fsS \
     -H "Title: $PROJ_NOTIFY_NAME" \
     -d "$PROJ_NOTIFY_STATE: $PROJ_NOTIFY_TEXT" \
     https://ntfy.sh/<your-topic>'
   EOF
   ```

3. Open a new terminal, and start the board from it. You get alerts only if a board is open. A floating board that is hidden counts as open.

If you open your [floating board](board/floating.md) with a key, that board gets its settings from Rex and not from your shell. Add `PROJ_NOTIFY` to `env` in `init.lua` too.

## Use another command

Put any command in `PROJ_NOTIFY`, or use it for one board alone with `proj board --notify COMMAND`. Your command gets these variables:

| Variable            | What it has                                                              |
| ------------------- | ------------------------------------------------------------------------ |
| `PROJ_NOTIFY_NAME`  | The name of the project or the session                                   |
| `PROJ_NOTIFY_STATE` | `needs you`, `commit ready` or `failed`                                  |
| `PROJ_NOTIFY_TEXT`  | The question, the approval it asks for, or the title of the commit       |
| `PROJ_NOTIFY_COUNT` | How many sessions need you now, this session included                    |

## When you get an alert

You get one alert each time a session starts to need you, unless:

- **the session already needed you when you opened the board;**
- **the session's tab is in front in Rex.** If you switch to another tab while that session still waits, you get the alert then.

**If you walk away from your computer while a session's tab is in front, you get no alert for that session.** Rex reports which tab is in front, but not whether you're there. So before you leave, switch to another tab, like the tab of your board.

<details>
<summary>When a session has both a commit and a question, when you have several boards open, and when a session is open in two tabs</summary>

- **When a session has both a commit and a question,** you get an alert for the commit first. After you make the commit, you get another alert for the question. But if you clear the commit with `c`, you get no alert for the question.
- **When you have several boards open,** only one board runs your command. If you close that board while the command is running, another board runs the command again 25 seconds after the first start, so you can get the same alert twice.
- **When a session is open in two tabs,** you get one alert for a question or a commit, and no alert while either tab is in front.

</details>

## When an alert fails

Ex: your internet is down. The bottom of the board says which session you got no alert for, why, and when the board tries again: `no alert for P-026 Gaps skill: no answer in 20s (next try in 10s)`.

If your command fails or takes more than 20 seconds, the board runs it again, up to 8 times in all, for as long as that session needs you. It waits 10 seconds before the second try, and twice as long before each try after that. After the last try, the board says `(not tried again)`.

If you have several boards open, the other boards try too, up to 8 times each.
