---
title: The board on your phone
weight: 7
description: Open the same board on your iPhone or iPad.
---

Rex runs on iPhone and iPad too. Open your board's tab there and it's the same board, still running on your Mac. Tap a card to select it, or a key at the bottom to press it.

You don't need to install rex-proj on the phone.

## Connect your phone

Get [Rex for iPhone and iPad](https://apps.apple.com/app/id6813649254), which is free, and update Rex on your Mac. Then connect them in one of these two ways.

**With Tailscale:** on your Mac, run `Pair Device with QR Code...` from Rex's command palette. It takes you through signing in, and then shows a code to scan with your phone.

**Without a Tailscale account:** choose `I Don't Have Tailscale` when Rex's first-run guide offers to pair your phone. If you already went through that guide, there's an experimental setting for it: turn on `Use Superlogical Networking` in Settings, under Developer, with Developer Mode on. This needs Rex 1.0.2 or later on your Mac.

**Pair only your own devices.** Whoever connects can do anything that your terminal can.

Rex can be reached over SSH and other networks too. See [Remote Access](https://www.superlogical.com/rex/docs/linux/remote-access) in its docs.

## Open the board

On your phone, open the session that your board is in, and go to its tab. Your Mac has to be on and awake, since that's where everything runs.

A phone is too narrow for some of the board: the usage limits need 92 columns, and the details of a session need 120.
