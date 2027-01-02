---
title: Tab positions
weight: 8
description: Show where each session's tab is, as in A1.
---

You have 20 tabs open, and the board says that one session needs you. Which tab is it in? If your panes have labels like `A1 - api`, the board shows `A1` next to that session.

The board shows a position only if the pane's label starts with it: capital letters and a number, then a hyphen with a space on each side, then a name. Rex doesn't give your panes these labels, so you need to add them.

## Label every pane at once

1. Add these lines to the end of Rex's config file, `~/.config/rex/init.lua`. If you don't have one yet, create it.

   ```lua
   rex.action{
     name = "label_panes",
     title = "Give Every Pane Its Position",
     run = function()
       local view, err = rex.session.view{}
       if not view then error(err, 0) end
       for t, window in ipairs(view.windows) do
         local letter = (t > 26 and string.char(64 + math.floor((t - 1) / 26)) or "")
           .. string.char(65 + (t - 1) % 26)
         local n = 0
         for _, layer in ipairs(window.layers) do
           for _, block in ipairs(layer.kind == "floating" and {} or layer.blocks) do
             n = n + 1
             local name = block.label:gsub("^%u+%d+ %- ", "")
             if name == "shell" or name:match("^Block %x+$") then
               local info = rex.call("block.method",
                 { session_id = view.session_id, block_id = block.block_id, method = "process" })
               local cwd = info and info.foreground and info.foreground.cwd
               name = not window.label:match("^Window %x+$") and window.label
                 or cwd and cwd:match("([^/]+)/?$") or "shell"
             end
             rex.session.set_block_label{
               session_id = view.session_id, block_id = block.block_id,
               label = letter .. n .. " - " .. name,
             }
           end
         end
       end
     end,
   }
   ```

2. Check the file, load it, and run the action, in any tab:

   ```sh
   rex config check && rex config reload && rex do label_panes
   ```

Each tab gets a letter, in the order of the tab bar, and each of its panes a number. If you gave a pane a name, it keeps that name. If you didn't, it gets the name of its tab, or of its folder if the tab has no name.

Run `rex do label_panes` again after you open, close or move tabs.
