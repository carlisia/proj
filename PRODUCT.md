# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

Three design surfaces: the page in `site/`, the docs under `/docs`, and the board that `proj board` draws in a terminal. The board is a terminal program written in Go, so advice on browsers applies to the page and the docs alone. [DESIGN.md](DESIGN.md) has the design of the page.

## Users

The primary user is a project-first terminal user: someone who keeps their work as projects in folders, whatever the work is, and wants to pick a project up where it stopped. They run many sessions at once, and lose either the thread or the speed. They also spend extra tokens redoing work that was done, searching for decisions that were already made and got lost, and explaining the same context again.

## Product Purpose

rex-proj solves two tensions at once. **Keep your head:** stop anytime, because the decisions are kept. **Keep your speed:** move between many parallel sessions, because the ones that need you come first. Without it a person gets one by giving up the other.

It lets a person stop work anytime and go on with it later, also months later and after its session is gone. It keeps what was decided, why, and what was ruled out, which a saved conversation buries under its wrong turns. It is a whole system: a folder for each project, the `/rex-proj-checkpoint` skill that writes the checkpoint into it, the `proj` command, and the board that shows the projects and their open sessions. It succeeds when a project can be found, and its work continued from what was settled, without searching through tabs or old conversations.

## Positioning

A project is a plain numbered folder that remembers its Claude Code session. In a project's `README.md`, `proj` changes only the YAML frontmatter, so the folders stay the user's own and can lie among the files of a notes app. The `/rex-proj-checkpoint` skill has Claude write a checkpoint into the folder, from which a new session continues the work.

## Operating Context

- The board runs in a terminal tab, or as a floating overlay in Rex, beside the sessions it shows.
- Inside Rex it has two views: the sessions and the projects. Any other terminal is unsupported.
- The site is one page, `site/index.html`, with <https://rex-proj.grokkingtech.io/> as its canonical address. It is about the supported setup alone, and the FAQ says what lies outside it. It leads to the install steps, the docs and the GitHub repository.
- The docs are at <https://rex-proj.grokkingtech.io/docs/>. They are the Markdown of `docs/guide`, which `docs/hugo/build.sh` builds for main and for each release that has them. What not every reader needs is there, and the page links to it.

## Capabilities and Constraints

- The supported setup is one Mac, the Rex terminal and Claude Code. Parts of it run elsewhere, without support. Support for other agents, several accounts and several machines is planned before v1, and the site says so in the FAQ.
- `GLOSSARY.md` has the one word for each thing, and the words to avoid. It binds the site and the board alike.
- The board is drawn in text cells with Bubble Tea and Lip Gloss, and has palettes for dark and for light terminals.
- The board works by keyboard and by mouse, and adapts to the size of the terminal: the details of a session show beside the list from 120 columns, and the usage limits from 92.
- The page is plain HTML, CSS and JavaScript, with the board built for the browser as WebAssembly, and the docs are built with Hugo and its theme Hextra. That is how they are built, and not a commitment.

## Brand Commitments

- rex-proj is the whole system, the repository and the site. `proj` is the command, and `/rex-proj-checkpoint` is the skill. On the board and the site, text that tells someone to run `proj` calls it a CLI command, so that nobody takes it for the skill.
- The site stays recognizably part of grokkingtech.io, with its wordmark and shared identity.

## Evidence on Hand

- Captures of the board: `site/images/sessions.png` and `site/images/projects.png`, each with a `-medium` and a `-narrow` version, and a `-light` one of all three, and the board that the page runs, which `site/play/build.sh` builds from `internal/board`. The `site` workflow builds that board anew from the code on main. The captures are not: `site/play/shots.mjs` takes all of them again when the board changes. For `card-closed` it gives Postgres as a queue a session that ended two days ago, and for `limits`, the top right corner of the board, a week with 70% used, in a copy of `site/play` for the capture alone. Of the two large boards the first starts on its projects and the second on its sessions, and each has made-up work of its own. The board is shown only as the real program or real captures of it, never as a mockup or an invented interface.
- `docs/guide` describes every command, key and state, `README.md` says what rex-proj is and links to it, and `CHANGELOG.md` describes every release.
- There are no testimonials, user counts, benchmarks or press in the repository. Do not make any up.

## Product Principles

Drawn from the confirmed facts above:

1. Projects come first, and sessions are how their work gets done.
2. One word for each thing, the same on the site and on the board.
3. Show the real board, or do not show it.
4. The project folders belong to the user, and rex-proj is a light layer over them. Text says what to do with a project folder or a file in it, such as move it, and never how. Where a `proj` command does the same, it is offered as another way.
5. **No decision is lost.** What was decided, why, and what was ruled out stays findable, also after a checkpoint is rewritten.
6. **Less to look at, not more.** rex-proj exists to cut clutter and mental overwhelm. A feature that adds files, rows or words has to earn them.
7. **A project folder has one checkpoint, the current one.** `/rex-proj-checkpoint` rewrites it in place and leaves no dated copies, so a search in the folder finds no older one.
8. **A fresh session starts from the checkpoint, and not from the old conversation.** It has what was true when it was saved. rex-proj does not check whether that still holds.

When two of these pull apart, the lower number wins.

## Accessibility & Inclusion

On the board, each state of a session has a mark or a word as well as a color. The standard for the page is WCAG 2.2 AA.
