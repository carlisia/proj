# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

Two design surfaces: the website in `site/`, and the board that `proj board` draws in a terminal. The board is a terminal program written in Go, so advice on browsers applies to the site alone.

## Users

The primary user is a project-first developer: someone who keeps their work as projects in folders, does it with Claude Code, and wants to pick a project up where it stopped. They run many sessions at once, and lose either the thread or the speed.

## Product Purpose

rex-proj solves two tensions at once. **Keep your head:** stop anytime, because the decisions are kept. **Keep your speed:** move between many parallel sessions, because the ones that need you come first. Without it a person gets one by giving up the other.

It lets a person stop work anytime and go on with it later, also months later and after its session is gone. It keeps what was decided, why, and what was ruled out, which a saved conversation buries under its wrong turns. It is a whole system: a folder for each project, the `/proj` skill that writes the checkpoint into it, the `proj` command, and the board that shows the projects and their open sessions. It succeeds when a project can be found, and its work continued from what was settled, without searching through tabs or old conversations.

## Positioning

A project is a plain numbered folder that remembers its Claude Code session. `proj` writes only YAML frontmatter to the folder's `README.md`, so the folders stay the user's own and can lie among the files of a notes app. The `/proj` skill has Claude write a checkpoint into the folder, from which a new session continues the work.

## Operating Context

- The board runs in a terminal tab, or as a floating overlay in Rex, beside the sessions it shows.
- Inside Rex it has two views: the sessions and the projects. Any other terminal is unsupported.
- The site is one page, `site/index.html`, with <https://rex-proj.grokkingtech.io/> as its canonical address. It is about the supported setup alone, and what lies outside it is told in the FAQ. It leads to the install command and the GitHub repository.

## Capabilities and Constraints

- The supported setup is one Mac, the Rex terminal and Claude Code. Parts of it run elsewhere, without support. Support for other coding agents is planned, and the site may say so in the FAQ.
- `GLOSSARY.md` has the one word for each thing, and the words to avoid. It binds the site and the board alike.
- The board is drawn in text cells with Bubble Tea and Lip Gloss, and has palettes for dark and for light terminals.
- The board works by keyboard and by mouse, and adapts to the size of the terminal: the detail of a session shows beside the list from 118 columns.
- The site is plain HTML and CSS. That is how it is built, and not a commitment.

## Brand Commitments

- rex-proj is the whole system, the repository and the site. `proj` is the command, and `/proj` is the skill.
- The site stays recognizably part of grokkingtech.io, with its wordmark and shared identity.

## Evidence on Hand

- Captures of the board: `site/images/sessions.png` and `site/images/projects.png`, each with a `-narrow` version and a `-light` one, and the board that the page runs, which `site/play/build.sh` builds from `internal/board`. Run it again when the board changes, and take the captures again from the page. For `card-closed` and `card-none`, Postgres as a queue has a session that has just ended, or none, in `site/play/projects.go`, for the capture alone. For `limits`, the top right corner of the board, the week has 70% used in `site/play/world.go`, also for the capture alone. The first starts on its projects and the second on its sessions, and each has made-up work of its own. The board is shown only as the real program or real captures of it, never as a mockup or an invented interface.
- `README.md` describes every command, key and state, and `CHANGELOG.md` every release.
- There are no testimonials, user counts, benchmarks or press in the repository. Do not make any up.

## Product Principles

Drawn from the confirmed facts above:

1. Projects come first, and sessions are how their work gets done.
2. One word for each thing, the same on the site and on the board.
3. Show the real board, or do not show it.
4. The folders belong to the user, and `proj` is a light layer over them.

## Accessibility & Inclusion

On the board, each state of a session has a mark or a word as well as a color. The standard for the site is WCAG 2.2 AA.
