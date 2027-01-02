---
name: rex-proj
description: The website of rex-proj, which keeps the decisions of a project so that its work can stop anytime, in the dark ground and pink of grokkingtech.io, with a light theme.
colors:
  paper: "#1a1a1d"
  paper-2: "#222226"
  paper-3: "#2a2a2d"
  stage: "#41298a"
  stage-2: "#2f1c6b"
  stage-ink: "#e2dbf8"
  head: "#ffffff"
  ink: "#dcdcdc"
  ink-2: "#c4c4c8"
  muted: "#a3a3a9"
  rule: "#4f4f4f"
  accent: "#d36eb2"
  accent-ink: "#1a1a1d"
  link-ground: "rgba(130, 92, 229, 0.16)"
  focus: "#8ab4f8"
  asks: "#f2c037"
  failed: "#ff8585"
  unread: "#5bd08a"
  working: "#45c1e8"
  idle: "#a8adbd"
typography:
  display:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "clamp(2.5rem, 5vw, 4.5rem)"
    fontWeight: 700
    lineHeight: 1.05
    letterSpacing: "-0.02em"
  section:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "clamp(2rem, 2.5vw + 1rem, 3.5rem)"
    fontWeight: 700
    lineHeight: 1.05
    letterSpacing: "-0.02em"
  subtitle:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 600
    lineHeight: 1.2
  title:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "clamp(1.25rem, 0.75vw + 0.875rem, 1.625rem)"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  lead:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "clamp(1.125rem, 0.35vw + 1rem, 1.375rem)"
    fontWeight: 400
    lineHeight: 1.45
  body:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.55
  wordmark:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "1.5625rem"
    fontWeight: 700
    lineHeight: 1
    letterSpacing: "-0.02em"
  button:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 600
    lineHeight: 1
  command:
    fontFamily: "IBM Plex Mono, ui-monospace, monospace"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.7
  mono-label:
    fontFamily: "IBM Plex Mono, ui-monospace, monospace"
    fontSize: "1rem"
    fontWeight: 600
    lineHeight: 1.5
rounded:
  input: "5px"
  card: "10px"
  frame: "14px"
spacing:
  2xs: "4px"
  xs: "8px"
  sm: "12px"
  md: "16px"
  lg: "24px"
  xl: "40px"
  2xl: "64px"
  3xl: "96px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.accent-ink}"
    typography: "{typography.button}"
    rounded: "{rounded.input}"
    padding: "0 16px"
    height: "44px"
    width: "6.5rem"
  button-primary-hover:
    backgroundColor: "#6f8eff"
    textColor: "{colors.accent-ink}"
  button-quiet:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    typography: "{typography.button}"
    rounded: "{rounded.input}"
    padding: "0 16px"
    height: "44px"
    width: "6.5rem"
  button-quiet-hover:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
  command:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.head}"
    typography: "{typography.command}"
    rounded: "{rounded.card}"
    padding: "1.75rem 4px 4px 16px"
  link:
    backgroundColor: "{colors.link-ground}"
    textColor: "{colors.accent}"
    rounded: "{rounded.input}"
    padding: "0 0.2em"
  nav-link:
    textColor: "{colors.ink}"
    typography: "{typography.body}"
    height: "44px"
  nav-link-hover:
    textColor: "#6f8eff"
  key:
    backgroundColor: "{colors.paper-3}"
    textColor: "{colors.head}"
    rounded: "{rounded.input}"
    padding: "0.05em 0.45em"
  board:
    backgroundColor: "{colors.paper}"
    rounded: "{rounded.card}"
  board-hero:
    backgroundColor: "#232327"
    rounded: "{rounded.frame}"
    padding: "0 4px 4px"
    width: "1312px"
  code-sample:
    textColor: "{colors.ink-2}"
    rounded: "{rounded.card}"
    padding: "24px"
---

# Design System: rex-proj

## Overview

**Creative North Star: "The Way Back In"**

The website tells a developer that they can stop anytime: the headline says so, two lines tell that rex-proj keeps the decisions of the work, a second slide in the same place promises speed, a line says what rex-proj is (centered in the header from 84rem on, and under the lead below that), and the board itself fills the rest of the first screen, where it can be played with. The setting is a quiet page, dark unless the visitor or their computer asks for light, so that the captures of the board carry nearly all the color and the detail.

The form is the category standard for a developer tool, played straight. Headings are large, bold and short, sections are far apart, and the only ornament is what the product really has: the board, its keys, its files and its commands. Pink comes from grokkingtech.io, with the wordmark, and keeps the site recognizably part of it.

This document covers the website in `site/`. The docs under `/docs` are the Hextra theme of Hugo with the fonts and the accent of the page, and the 404 page is one of them: `docs/hugo/assets/css/custom.css` has what differs from the theme. The colors that the board draws in a terminal belong to the program, and reach the site in three places alone: inside the board and its captures, in the legend of states, and in the sessions that the page draws.

**Key Characteristics:**

- A near-black ground in three close steps, with white headings and light gray text.
- One pink, for the wordmark, links and the button to press next.
- One purple band, and a light theme with the same layout.
- Inter for the page's own words, and IBM Plex Mono for commands, files, keys and states.
- Real captures of the board, large and never redrawn.
- Hairline rules and open space for structure, and a shadow under each Rex window alone.

## Colors

A neutral dark ground and white type, with one pink that marks where to act. The values here are those of the dark theme. `site/tokens.css` has every color of both.

### Primary

- **Grokking Pink** (`accent`, #d36eb2): the wordmark, links in the text, the border of a quiet button on hover, the fill of the Install button at the close of the page and of the Play button over the board of the keys, and the Install link of the navigation. A key that the page presses for the visitor is filled with it, the option chosen in a small choice has it as a border, and the dot of a demo that plays is pink. It is also the text cursor, and at 22% the ground of selected text.
- **Violet Wash** (`link-ground`, rgba(130, 92, 229, 0.16)): the ground behind each link in the text. On the ground of the two phone sections it lies over the near-black one, since it would be too faint. It is what sets a link apart besides its pink and its weight, since links have no underline.
- **On Pink** (`accent-ink`, #1a1a1d): text on a pink fill.

### Neutral

- **Near-Black Ground** (`paper`, #1a1a1d): the page, the inside of a framed capture, and command boxes.
- **Raised Ground** (`paper-2`, #222226): the hover of each key beside the board that plays it, and the full-width ground that the two sections on the phone share.
- **Purple Stage** (`stage`, #41298a): the full-width band of the checkpoint, the one section on a color, with white headings and a white focus outline. The wallpaper of the phone goes from it to Deep Stage.
- **Deep Stage** (`stage-2`, #2f1c6b): on the band, the part of the story that is on, and each file in the folder.
- **Lavender** (`stage-ink`, #e2dbf8): running text on the band, what the story lights, and its Play button.
- **Frame Ground** (`paper-3`, #2a2a2d): the ground of a key, of the option that is chosen, of the key whose story is on, and of what the user types in a session.
- **Heading White** (`head`, #ffffff): headings, commands, keys, the product name, and the leading terms of a list.
- **Text Gray** (`ink`, #dcdcdc): running text, navigation links and the links in the list of the footer.
- **Sample Gray** (`ink-2`, #c4c4c8): the text of a code sample, under the white of its bold lines.
- **Quiet Gray** (`muted`, #a3a3a9): the captions of code samples, and what a session shows in passing, such as its folder.
- **Hairline Gray** (`rule`, #4f4f4f): one-pixel borders and rules. The edge of a Rex window is #37373d, and the borders on the band are Lavender at 30%, or at 45% around the folder.
- **Focus Blue** (`focus`, #8ab4f8): the focus outline, and nothing else.

### Light theme

The button at the right of the navigation changes the theme, and the page keeps the choice. Before that it has the theme of the computer. In the light theme the ground is #ffffff, with #f4f4f4 and #e9e9ec as its steps, headings are #2b2b2b and text is #4a4a4f. The accent is a violet, #7850dc with white text on it, over a pink wash, rgba(168, 51, 130, 0.1), and turns to teal on hover, #3d7079. The band is #6a43cf, the focus outline #1f4fb0, and the state colors are darker ones of the same hues. Command boxes stay dark. Each picture of the board has a light one, and the board that runs on the page changes with the theme.

### States of a session

These five color the legend's terms, to match the board in the capture above them: **asks** and **commit ready** (#f2c037), **failed** (#ff8585), **working** (#45c1e8), **unread** (#5bd08a) and **idle** (#a8adbd).

### Named Rules

**The Pink Means Go Rule.** Pink marks something that can be followed or pressed. It is never a decoration, a heading or a ground for a section.

**The Board's Colors Rule.** The five state colors name states of a session in the legend. They never color a button or a section, and each one stands beside the state's mark and word, there also as the bar that the board draws beside the session. A session that the page draws has two of them where Claude Code has a color: green for the dot of a tool that ran, and red for an error.

## Typography

**Display and Body Font:** Inter, with system-ui and sans-serif behind it, in weights 400, 600 and 700, and 500 for the tabs of a Rex window.

**Mono Font:** IBM Plex Mono, with ui-monospace and monospace behind it, in weights 400 and 600.

One sans carries the page from headline to footer, by size and weight alone. The mono gives what belongs to the terminal and the disk its own voice.

### Hierarchy

- **Display** (700, clamp(2.5rem, 5vw, 4.5rem), 1.05, -0.02em): the headline of the first screen, on either of its two slides.
- **Section** (700, clamp(2rem, 2.5vw + 1rem, 3.5rem), 1.05, -0.02em): the heading of each section, at most 30ch wide.
- **Title** (700, clamp(1.25rem, 0.75vw + 0.875rem, 1.625rem), 1.2, -0.02em): the name of one of the three parts, of a group of questions in the FAQ, and of what follows the install steps, at most 40ch wide.
- **Subtitle** (1.25rem, 1.2): the heading of an install step and of each side of the legend at 700, and at 600 a question of the FAQ, a part of a story, a key beside its board, and a way to reach the board from a phone.
- **Lead** (400, clamp(1.125rem, 0.35vw + 1rem, 1.375rem), 1.45): the paragraph under a heading. It is at most 52ch wide, 68ch in the first screen, 56ch in the band and 60ch at the close.
- **Body** (400, 1rem, 1.55): running text, at most 65ch wide, and 80ch in the install steps and the FAQ. The entries of the three parts have their titles in body text at 600 in white.
- **Wordmark** (700, 1.5625rem, 1, -0.02em): grokkingtech.io. Up to 40rem the logo stands in its place. The product name beside it is 600 at 1.25rem, and 1rem up to 40rem.
- **Button** (600, 0.875rem, 1): the words on a button. Those that control a demo are 0.8125rem.
- **Command** (IBM Plex Mono, 400, 0.875rem, 1.7): what the visitor pastes. Code samples are 1rem, 0.875rem up to 40rem, and captions are 0.875rem at a line height of 1.5.
- **Mono Label** (IBM Plex Mono, 600, 1rem, 1.5): file names in the project folder of the band, and the terms of the legend of states.

Headings balance their lines, and paragraphs avoid a short last line.

### Named Rules

**The Typed or Stored Rule.** IBM Plex Mono is for what is typed, stored or drawn by the board: a command, a key, a file, a state, and the caption of a code sample. Headings, navigation, buttons and explanations are in Inter.

## Layout

The content is at most 1440px wide, gutters included, and centered. The gutters are 64px, then 24px up to 60rem and 16px up to 40rem. Narrower measures sit inside it: the two large boards take the full 1312px.

The sections tell one story in order: the decisions are kept, each next step is one key away, what needs you next, the board that floats over the work, the alerts on a phone, the board on a phone, the usage limits, and the storage, which answers what the program does to a machine right before the install steps. After the steps come the three parts of rex-proj, each with its commands or keys, then the FAQ, and a close with the Install button. The page has the steps that every reader takes. How to set up anything else is in the docs, and the section that shows its result links there.

Sections are 144px apart, then 96px and 72px at the two breakpoints. The band has 120px above and below its content, then 80px and 56px. Within a section the steps are 16px from heading to lead, 40px to what follows, and 64px between two sides of a split, 40px once they stack, or 16px where the sides are a heading and its text. The first screen starts 40px under the header, with 24px from headline to lead and from lead to the line under it, 40px from there to the keys of the board, and 12px from the keys to the board. Up to 40rem the keys go under the board.

The first screen, the band and the close are centered. The other sections read from the left, and most set text beside evidence: a window or a phone in columns of 7 and 5 parts, text and code samples of at most 30rem, a heading and its lead in equal halves above a full-width board, and what the install needs beside its steps. The text is at the left of the board of the keys, at the right of the floating board, at the left of the alerts and at the right of the board on a phone. The steps are one column, each title over its command box, at most 56rem wide. From 87.5rem the heading, the lead and the line under it stand in a column of 20rem at their left and stay in view, and the steps take the rest of the width.

The section on the three parts has its heading and lead beside a code sample of the project's folder, of at most 30rem. Under them the parts stand in three columns from 75rem, 32px apart, on the rows of one grid, so that the boxes of a row stand on one line. From 60rem to 75rem they are one under the other, and each entry has its text and its box in equal halves.

The text of the folders section stays in view beside its samples too. At 60rem every split becomes one column. The text on the limits stands beside their capture from 75rem up, and under it below that, so that the capture stays large enough to read. The legend of states has one column from 75rem down. At 62.5rem the two large boards change from 150 columns by 40 rows to 100 by 32, so that their letters stay large enough to read, and at 40rem to 42 by 30. There the wordmark becomes a logo too, and a command box of the install steps puts its button under the command at full width. At 23rem the FAQ link leaves the header.

### Named Rules

**The Proof Beside the Claim Rule.** Each section after the first screen says one thing in a short heading and a lead, and shows the capture, files or commands that prove it.

## Elevation & Depth

The page is flat. Depth comes from the three close grounds (#1a1a1d, #222226, #2a2a2d) and from hairlines. Only a Rex window is lifted off it.

### Shadow Vocabulary

- **Window lift** (`box-shadow: 0 32px 64px -16px rgb(0 0 0 / 0.55)`): under every Rex window (`.rex`). In the light theme it is at 0.25.

### Named Rules

**The One Lift Rule.** Only a Rex window has a shadow, and it is what sets a picture of the product apart from the page. Everything else, the capture of the limits included, is set apart by its ground or a hairline.

## Shapes

Corners are gently rounded in two sizes: 5px for what is small and can be pressed or typed (buttons, keys, links), and 10px for what holds content (captures, command boxes, code samples). The tabs of a Rex window are pills. The phone has corners of 3rem at its top and fades out at its foot. A Rex window has 14px corners, which are the 10px of the screen inside it plus the 4px between them, so the two curves run parallel.

Borders are one pixel, solid and in the hairline gray. Lists are ruled above each entry and below the last, with no box around them. What plays a story when it is pressed is a box with a hairline and 10px corners. The project folder in the band has a dashed border, which is solid while it is picked. The frame of the phone is 10px. The band and the ground of the two phone sections run to both edges of the screen, with square corners.

## Components

### Buttons

Compact and plain: one copies the command beside it, one plays a story, one leads to the install steps.

- **Shape:** 5px corners, at least 44px high and 6.5rem wide, 16px of padding at the sides, so the word can change without moving the box.
- **Primary:** pink with near-black text. On hover the fill turns blue (`--color-accent-hover`).
- **Quiet:** transparent with a hairline border and light gray text. On hover the border turns pink. The Copy buttons use it, and the ones that step through a story.
- **Active:** either one moves down by 1px.
- **Focus:** the page's blue outline, 2px wide and 2px away.
- **Feedback:** the word changes to "Copied" for two seconds, or to "Selected" when the clipboard refuses and the command is selected instead. A status message says the same to a screen reader, and after a refusal that cmd+C copies what is selected.
- **Without JavaScript:** the buttons are not shown, and the command can still be selected.

### Command Boxes

The page's main call to action, shaped like something to paste.

- **Style:** dark in both themes: #1a1a1d ground, hairline border and 10px corners, with 4px of padding around the button, at the top right, and 16px before the command.
- **Label:** a line above the command that says where it goes: Claude Code, in its orange, with a border of that, or the board, as its tab in Rex. A shell has three dots there, 9px wide, in the orchid, violet and teal of the terminal on grokkingtech.io (#cb6ce6, #825ce5, #5fa8b5). They are not the red, yellow and green of a Rex window, and there is no cursor, since nothing can be typed in the box.
- **What to change:** the part that the reader replaces has a #37373d ground, and the text above names it on a ground of its own. It is an example that works as it is, never a placeholder that fails.
- **Text:** white mono at 0.875rem. The `$` prompt is in the orchid of the first dot and generated by the stylesheet, so it is never copied.
- **Long commands:** they wrap at every width, so a box never scrolls and takes no focus of its own.
- **Keys:** a box of the board holds the keys of one entry, each before the word that the foot of the board has for it, 24px apart.
- **Without a button:** the boxes of the three parts show what to type or press, on example values, and have no Copy button. Each is at least 5.125rem high, so that all nine are one size. Up to 40rem those of the board are 5.5rem.

### Small Choices

- **Style:** the options on one line in a box with a hairline border and 5px corners, each 44px high. The chosen one has a #2a2a2d ground and a pink border. Up to 40rem they share the full width.
- **Behavior:** it picks which command shows: the Mac, and the shell. The choice of a shell stands at every place that depends on it, all of them agree, and what has no choice is the same in every shell. The shells are zsh, fish and bash, in that order, and zsh is chosen at first, since a Mac has it.

### Links

Marked like a highlighted word.

- **Links in the text:** 600 in pink on the violet wash, with 0.2em of padding at the sides and 5px corners. On hover the text turns to `--color-accent-hover`, with no underline.
- **Links in the list of the footer:** 400 in light gray, with no ground. They have the same hover.
- **Notes:** a pink `*` with no ground, after the sentence that it belongs to. It leads to the docs or to the FAQ, and its label says what the note is about.
- **Focus:** the page's blue outline.

### Navigation

One line, 72px high, at the head of the page. It stays in view.

- **Left:** the pink wordmark, a hairline, and the product name in white at 600, which leads back to the top, with an arrow once the page has scrolled. Up to 40rem the logo of grokkingtech.io stands in place of the wordmark.
- **Middle:** from 84rem on, the line that says what rex-proj is.
- **Right:** Install, Docs, FAQ, the mark of GitHub, and the button that changes the theme. The links are light gray, 44px high and 24px apart, 16px up to 40rem. The Install link is always pink. On hover a link turns to `--color-accent-hover`, which is blue in the dark theme.
- **Skip link:** white with near-black text, above the screen until it has keyboard focus.

### Keys

- **Style:** mono at 600 and 0.85em, white on #2a2a2d, with a hairline border and 5px corners. A key sits in the sentence that says what it does, and is written as the board takes it: `enter`, `R`, `n`.

### Board Captures

The signature component: the real board. Two large ones can be played with, each of them whole, and a third, between them on the page, plays the story of the keys. The first starts on its projects and the second on its sessions, and `p` leads from one view to the other in both. Each has made-up work of its own, so that nothing is a project on one and a session without a project on the other; only Order history is on both, since it shows how a project and its session belong together. The work is the user's, there and in every session that the page draws: Claude says "you" and "your" for the code, the data, the team and the decisions, "I" only for what it did itself, and never "we", "our" or "my". The line of the user states what they have concluded, and mostly why, and asks the one thing that is open; the answer opens with the answer. A session that the page draws by hand has the words that it has on the board. The usage limits stay in the corner of both, and have a section of their own too.

- **Rex window** (`.rex`): every window that shows Rex is the same one, large or small: a bar of #232327 with the three window buttons and a strip of tabs, the corners 14px, a hairline border and the shadow. The strip is #37373d. The tab that is up is the darkest thing in it, #0e0e10 with an edge of #85858f and white text, and it alone has its icon in color: a dark green, #1f3d2b with an edge of #4f8a63, for `rex-proj board`, the orange of Claude for a session. The others have a gray icon and #bcbcc4 text. In the light theme the tab that is up is white on a darker strip. A blue dot on an icon says that its session asks. The icons are drawn for the page: the prompt of a shell for the board, as Rex has it for a tab that runs a command, the mascot for Claude Code.
- **What the tabs say:** they agree with the board below them. A place such as A1 or A2 is a pane, and its letter is the tab, so there is one tab for each letter, with the name of the session that was last seen in it. A session that is open has its tab from the start, and one that is closed or new gets one at the end when it opens. Up to 40rem only `rex-proj board`, the tab that is up and one that asks are shown.
- **First capture:** it rises 40px and uncovers its lower 30% once, in 700ms with `cubic-bezier(0.16, 1, 0.3, 1)`. With reduced motion it is simply there.
- **Playable board:** the board itself takes the place of each large capture once it loads: `internal/board`, built for the browser by `site/play/build.sh`, on the made-up projects and sessions of `site/play/`. It takes every key and click that the board takes, and a drag selects text and copies it. The wheel scrolls the page until the board has been clicked; then it scrolls what is under the pointer, and the page again at the end of that. While the board asks for the name of a new project, `space` and `tab` are the board's too; otherwise they stay with the page. On a touch screen a tap clicks, and no text is selected. On a phone, and where the browser saves data, the board loads only when "Play with the board" is pressed. A row of keys over it, and under it up to 40rem, has the main ones that do something in the view that is up. On the sessions left and right stay, gray and without effect, and `n` takes the place of `f`, so that no key moves when the view changes. In both views it ends in `tab`, `p`, `u` and `d`, without `u` up to 40rem, where the board has no room for the limits. A line beside the keys says what the last one did. At the right edge are the controls of the demo, which plays once by itself: its state with how many of its steps it has shown, Play or Pause, Step, and Reset. A visitor who uses the board pauses it. While the program loads, the keys are there, gray, and the state says how much of it has come. The capture stays where the board cannot be loaded. The lines and blocks of the board come from a small font of their own, `site/board/lines.woff2`, so that they meet.
- **Session tab:** `enter`, or a click on a tab, opens a session in its tab, as Claude Code shows it: what the user asked, the last message, and an empty input that takes nothing. It lies over the board, so the frame keeps its size. The text is at least 0.875rem. A longer message scrolls by itself above the input, and opens at its end. It has the keyboard focus, with a ring that ends 8px above the line of the input, and the keys of the board rest until `esc` or a click on `rex-proj board` leads back.
- **Story of the keys:** three keys at the left, and a board at the right that plays the one that is picked. It is the real board, 82 columns by 27 rows, or 42 by 24 up to 40rem and from 60rem to 75rem, where the windows are narrow, and it gets real keys. What a step is about has a ring of 2px, the rest of the board is dimmed to 30%, and the key that is pressed stands beside it, pink, and larger for a moment. Over the board are Play, which names the part that it plays and is Pause while one plays, Back and Step. It waits to be played, and never starts by itself.
- **Small captures:** `site/images/card-open.png` and `card-closed.png`, each with a `-light` one, show the same project on the board with its session open and closed. Each is the whole board, in the sizes of the story of the keys, so that it fills its window, and the `-narrow` ones take their place at the same widths. The open one is the floating board, and stands in the place of the story of the keys until that has loaded. The closed one is in the band, between the two sessions.
- **Story of the checkpoint:** in the band, over three parts that are pressed to play them, and with the same three buttons: `/rex-proj-checkpoint` writes the files one by one, `enter` resumes the same session, and `R` starts a new one that reads the files. What the chat says and the file that it goes into, or comes from, are lit together in Lavender. The window keeps its size in every step. Without JavaScript the page shows how the story ends, and with reduced motion each part shows one still.
- **Capture of the limits:** `site/images/limits.png`, with a `-light` one, is the top right corner of the board, in a hairline and without a window, since it is a part of the board and not the whole. The `-narrow` one, up to 40rem, is the table of the limits alone. It shows a limit that lasts, one that is close and one that runs out, in one table, and its words need no legend beside it.
- **Floating board:** the capture of the board lies over a shell and an editor in a Rex window, at nine tenths of its width, as the board does in Rex. The two are dimmed while it is there. They belong to the made-up passkeys project, and have no date, person or version, so that they stay true. Where the narrow capture is used the shell is alone. Its tab has a prompt for an icon, in gray. `cmd+B` is a button beside it that hides the board and shows it again. Without JavaScript the board stays and the button is not there.
- **Board on a phone:** its section and that of the alerts before it are one story, so they share a ground of `--color-paper-2` over the whole width, 64px apart. The picture is the narrow capture of the projects in the frame of the phone that shows the alerts, on the ground of the board. No part of the Rex app is drawn around it.
- **Narrow captures:** each of the two large captures has a `-medium` one up to 62.5rem and a `-narrow` one up to 40rem, taken from a board of that size, so their text can still be read.
- **Text alternative:** it tells what the board shows, in the words of the glossary.

### Slides of the First Screen

- **Style:** two slides in one place, each a headline and its lead. The first stays for 6 seconds and the second, which has more to read, for 10. Then the old one moves 24px to the left as it fades out, in 180ms, and the next fades in from 24px on the right, in 320ms with `cubic-bezier(0.16, 1, 0.3, 1)`, starting at 140ms, and always in that direction. The text never passes under the arrow: where there is less room beside it, the next one moves less, or only fades in. Nothing else moves, and the page never scrolls sideways. Both have the room of the taller one, so the board below never moves.
- **Control:** one arrow, a chevron of 2px lines in a box of 44px with the border, ground, corners and hover of the keys above the board. It stands 32px to the right of the widest line of the two slides, in one place for both, and centered on their height. Where there is no room for that it stands at the edge of the window: 4px from it up to 60rem, and against it up to 40rem, where the ring of the focus goes inside the box. The lead keeps 29px clear at both sides there, so that the arrow is over no text. It goes to the next slide, and from the last to the first, and starts the time of that slide.
- **Behavior:** they wait while the pointer or the focus of the keyboard is on them, and stop for good once a board is used. After a tap on a touch screen they go on. With reduced motion they change only by the arrow, and at once. Without JavaScript the first one shows. The hidden slide is inert, and no change is announced. The first has the only `h1`.

### Head of the Sessions Board

- **Style:** a split with a short `h2` on the left and one paragraph on the right, over the keys of the board.

### Code Samples

- **Style:** no fill, a hairline border, 10px corners and 24px of padding, 16px up to 40rem. The text is #c4c4c8, and the parts to notice are white at 600. A gray mono caption above names the workspace or the file, and says what the white parts mean where they carry the point; a name that it sets in white at 600 is one that the text beside it explains. Long lines wrap at every width, so a sample never scrolls and takes no focus of its own.

### Ruled Lists

- **Install steps:** a numbered title and a short text over its command box, with 24px above and below. A step is something every reader does. The list ends with the first project, and the command that opens the board follows it.
- **Parts:** under the name of each part, three entries, each a title in white at 600 and a short text over its command box.
- **Optional setup:** under its own heading after the steps, a plain list of links to the docs.
- **Ways in from a phone:** two entries, each a title in white at 600 and 1.25rem over its text, with 16px above and below.
- **Questions of the FAQ:** in four groups, each with its name in a column of 19rem at the left, set against the questions, and above them from 60rem down. A question is white at 600 and 1.25rem, with a chevron at the right that turns over when it opens. What you need to run rex-proj is open at first. One is open at a time, and what was pressed stays in its place while another closes.

### Files of the Checkpoint

- **Style:** in the band, a folder with a dashed border and its name above, and in it a box for each file on Deep Stage, with the mono name in white over what it holds. They stand 8px apart, and 4px up to 40rem.

### Phone

- **Style:** the top of a phone, 25rem wide at most, with a frame of 10px in #37373d that fades out at its foot. One has the alerts on a purple wallpaper, under the day and the time, each with the icon of ntfy, the name of the session, what it needs, and how long ago. The other has the board.

### Legend of States

- **Style:** two parts under the board, as wide as it: the states that need you, in the wider part, and those that are no rush, in 30rem. At 75rem they stack. Each part is a ruled list: the bar that the board draws beside such a session in the list (2px, and none for idle), then the state's mark and word in mono at 600, all in its color, beside what the state means in light gray.

## Do's and Don'ts

### Do:

- **Do** keep pink (#d36eb2) for the wordmark, links, and what is to be pressed next.
- **Do** use real captures of the board, with a medium capture for each large one up to 62.5rem and a narrow one up to 40rem.
- **Do** set commands, keys, files and states in IBM Plex Mono, and everything else in Inter.
- **Do** give each state its mark and its word along with its color.
- **Do** keep buttons and navigation links at least 44px high, but for the controls of the demo, which are 32px with a mouse, and the 2px focus outline in #8ab4f8, which is white on the band.
- **Do** separate content with open space, a hairline in #4f4f4f, or a step of ground.

### Don't:

- **Don't** draw a mockup of the board or invent an interface for it.
- **Don't** use a state color outside the legend, the board and the sessions.
- **Don't** give a shadow to anything but a Rex window.
- **Don't** use a pink button for anything but Install, playing the story of the keys, or sending the page on to a Mac from a touch screen; the Copy buttons are quiet, and on the band Play is Lavender.
- **Don't** use #4f4f4f for text; it is for borders and rules.
