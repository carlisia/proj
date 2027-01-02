---
title: Floating board
weight: 6
description: Show the board over any tab with one key.
---

You're in the middle of something and want a quick look at your board, without leaving your tab. A floating board shows up over that tab, and hides when you open something from it. There is only one floating board for all your Rex sessions.

## Set up a key

This makes `cmd+b` show and hide it. You need to do it once.

1. Add these lines to the end of Rex's config file, `~/.config/rex/init.lua`. If you don't have one yet, create it. Change `cmd+b` if you want another key.

   ```lua
   rex.action{
     name = "proj_board",
     title = "Show or Hide the Project Board",
     run = function(ctx)
       local home = os.getenv("HOME")
       local rex_folder = home .. "/Library/Application Support/com.superlogical.rex"
         .. "/RexServer/Versions/Current/Rex Server.app/Contents/MacOS"
       local r, err = rex.exec({ home .. "/go/bin/proj", "board", "--float" }, {
         env = { PATH = rex_folder .. ":" .. os.getenv("PATH"), REX_BLOCK = ctx.block_id },
       })
       if not r then error(err, 0) end
       if r.code ~= 0 then error(r.stderr, 0) end
     end,
   }
   rex.bind("cmd+b", "proj_board")
   ```

2. Run `which proj` and `which rex`. If a folder that they print isn't the folder in the lines above, change that line to the folder they print. Rex's server has its own `PATH`, and not the `PATH` of your shell, so it needs the full folders.

3. Check the file, and load it:

   ```sh
   rex config check && rex config reload
   ```

Press `cmd+b` to show the board, and `cmd+b` or `esc` to hide it.

## Bring back a board after Rex restarts

This works only for a board in a tab that you opened with `proj board` and no options. Add this line to `init.lua`:

```lua
rex.set("resume.trust.proj", { command = { "proj", "board" }, detect = true })
```

## What it opens on

- **If you were on your projects:** the same category and the same card.
- **If you were on the sessions list, and you open the board over a session's tab:** that session, selected.
- **If you were in the middle of a search or a title:** what you typed is still there.
- **Otherwise:** the same as [any board](_index.md#what-the-board-opens-on).

<details>
<summary>After you quit it, and while a tab closes</summary>

- **After `q`, in another tab or after Rex restarts,** it still opens where you left it, but the filter and the search on your projects are cleared.
- **After you start a fresh session in place of an old session,** the board hides instead of closing. Open the board again from the same tab, and the command to go back to the old session is at the bottom.
- **If you open something while a tab closes, or waits for its checkpoint,** the board hides instead of closing. When you open it again, it tells you whether the tab closed.

</details>
