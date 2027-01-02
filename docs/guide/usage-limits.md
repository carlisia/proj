---
title: Usage limits
weight: 7
description: How much of each provider you have used, and when it runs out.
---

Is now a good time to start that big job, or should it wait for the reset? The top-right corner of the board shows how much of your limits you've used, and whether you'll run out at the pace you're going.

There's nothing to set up. The board shows a provider only if its command is installed and you're signed in to it. This works only in Rex.

| Provider    | Command   | What you see                                                                   |
| ----------- | --------- | ------------------------------------------------------------------------------ |
| **Claude**  | `claude`  | Your 5-hour window, your week, and any weekly limit of a single model          |
| **Codex**   | `codex`   | Each limit of your plan, and the credits you have left                         |
| **Amp**     | `amp`     | The credit you have left                                                       |
| **Copilot** | `copilot` | Each quota of your plan, or `unlimited requests`                               |
| **Grok**    | `grok`    | The one limit of all its models                                                |

Codex needs a sign-in with a ChatGPT plan. With an API key, it reports no limits.

Press `u` to go to the next provider. When you're looking at one provider and another provider is close to its limit, the board shows that provider's name under the limits. Ex: `! Claude`. Click the name to see its limits.

<details>
<summary>Why Google Antigravity isn't there</summary>

You can run its command, `agy`, to see your usage, and rex-proj could technically run it for you. What isn't clear is whether Google lets another app do that.

Its [terms](https://antigravity.google/terms) let other tools run `agy`, but a [reply on Google's developer forum](https://discuss.ai.google.dev/t/is-read-only-usage-quota-checking-allowed-for-third-party-apps-cli-usage-vs-oauth-token/203779) says that an app checking your usage this way isn't supported on consumer plans. Google can suspend Antigravity access for breaking its terms, and that access would be yours, so rex-proj leaves it out until Google makes this clear.

</details>

## Read a limit

```text
5h  ━━━───── 38% used│tight until 4:12 PM
```

You've used 38% of your 5-hour window. At the pace you're going, you'll have used 80% or more by the time it resets, at 4:12 PM.

| It says                   | What it means                                                      |
| ------------------------- | ------------------------------------------------------------------ |
| `resets 4:12 PM`          | You won't run out at this pace, or there is no forecast.           |
| `tight until 4:12 PM`     | You'll have used 80% or more by then.                              |
| `runs out Sun 12 PM`      | You'll run out before it resets.                                   |
| `may be out since 11:00 AM` | At your last known pace, you ran out at that time. The board has no newer figures. |

The colors change early, so that you have time to slow down:

- **The bar and the percentage** are yellow from 75%, and red from 90%.
- **The forecast** is yellow when it's tight, and red when you'll run out early or have used 90%.

<details>
<summary>More than four limits, no forecast, and a narrow terminal</summary>

- **You see four lines at most.** The limits that will run out come first, then the limits that will be tight. `+2 more` counts the rest.
- **There is no forecast** in the first 10% of a window, or for a limit when the provider doesn't say how long it lasts or when it resets. Copilot never says it, and Grok sometimes doesn't.
- **A reset more than a week away** is a date, as in `resets Jan 12`.
- **`Spend cap` at 100%** for Codex means that you've used what your workspace lets you spend.
- **`! Claude +1`** means that one more provider is close to its limit.
- **In a narrow terminal,** the bars are left out first. Under 92 columns or 24 rows, the limits are hidden.

</details>

## What checking your limits changes on your computer

While a board is open, even a hidden board, rex-proj gets new figures from each provider every 5 minutes. To do that, it runs the provider's own command, which uses the sign-in that you already have. **These commands don't start a conversation, and rex-proj never reads your tokens.**

Some of these commands change files of their own:

| Command                      | What it changes in its own folders                                |
| ---------------------------- | ----------------------------------------------------------------- |
| `claude -p /usage`           | Nothing that stays: it leaves no transcript                       |
| `codex app-server`           | Files in `~/.codex`, such as its databases and its list of models |
| `amp usage`                  | Nothing found in testing                                          |
| `copilot --headless --stdio` | Its cache in `~/Library/Caches/copilot`                           |
| `grok usage --json`          | Its logs and caches in `~/.grok`                                  |

Copilot also writes a log each time, in a temporary folder that rex-proj deletes afterwards.

If you have another program that is also named `grok`, rex-proj runs that program with `usage --json` too, but the board shows nothing from it.

rex-proj saves the figures in your cache folder (`~/Library/Caches/proj` on macOS), without your account or email.

## When the figures are old or missing

You see `signed out, 3h ago` under your limits. That means the figures are 3 hours old, because you're signed out of that provider. Sign in again, and the board shows new figures within 5 minutes.

The board says how old the figures are only if it got no new figures for 10 minutes. It shows old figures for a day, or for Claude until all its limits have reset. After that, it says `limits not known`.

<details>
<summary>Where the figures of Claude come from</summary>

The board reads the limits that Claude Code keeps in `~/.claude.json`, and runs `claude -p /usage` when they are more than 5 minutes old. If you have several boards open, only one board runs that command, and the other boards use its result. When you sign in to another Claude account, the board runs the command right away.

That file is internal to Claude Code, so a new version could change it. If the figures are missing or more than 10 minutes old, the board uses the figures that your [status line command](https://code.claude.com/docs/en/statusline) saved, but only if your command saves them. To save them, add this to your status line script. It needs `jq`, and the input of the script in `$json`:

```sh
limits=$(printf '%s\n' "$json" | jq -c '.rate_limits // empty')
transcript=$(printf '%s\n' "$json" | jq -r '.transcript_path // empty')
saved="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/state/rate-limits.json"
if [ -n "$limits" ] && [ -f "$transcript" ] && ! [ "$saved" -nt "$transcript" ]; then
  mkdir -p "${saved%/*}" && printf '%s\n' "$limits" >"$saved.$$" &&
    touch -r "$transcript" "$saved.$$" && mv -f "$saved.$$" "$saved"
fi
```

The file gets the time of the transcript, so that an idle session doesn't overwrite newer figures.

</details>
