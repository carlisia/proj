# rex-proj

<div align="center">

[![Checks](https://github.com/carlisia/rex-proj/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/carlisia/rex-proj/actions/workflows/check.yml)
[![Vulnerability scan](https://github.com/carlisia/rex-proj/actions/workflows/vulnerabilities.yml/badge.svg?branch=main)](https://github.com/carlisia/rex-proj/actions/workflows/vulnerabilities.yml)
[![CodeQL](https://github.com/carlisia/rex-proj/actions/workflows/codeql.yml/badge.svg?branch=main)](https://github.com/carlisia/rex-proj/actions/workflows/codeql.yml)
[![Netlify Status](https://api.netlify.com/api/v1/badges/55a9b17b-13ea-4109-adbf-49a7177d85cc/deploy-status)](https://rex-proj.grokkingtech.io)
[![Latest release](https://img.shields.io/github/v/release/carlisia/rex-proj)](https://github.com/carlisia/rex-proj/releases/latest)
[![License](https://img.shields.io/github/license/carlisia/rex-proj)](https://github.com/carlisia/rex-proj/blob/main/LICENSE)

</div>

rex-proj is a board for the [Rex](https://www.superlogical.com/rex) terminal. It shows your **projects** and every open **session** in one place, so you can see at a glance which sessions need you. Press `enter` on a session to go straight to its tab.

You stop for the day in the middle of something. The next morning, the decisions are somewhere in a very long chat. With rex-proj, you type `/proj` before you stop, and the session writes what you decided, where things stand and what's next to your project's folder. The next morning, you resume that session, or start a fresh session that reads those files first.

**[See it in action](https://rex-proj.grokkingtech.io/)**, or **[read the docs](https://rex-proj.grokkingtech.io/docs/)**.

## Projects and sessions

|                  | Projects                                                                 | Sessions                                                              |
| ---------------- | ------------------------------------------------------------------------ | --------------------------------------------------------------------- |
| **What it is**   | A numbered folder for any files: code, docs, images, data                | A conversation with an agent, open in a Rex tab                       |
| **On the board** | A card or a line in `Unsorted`, `Backlog`, `Active`, `Waiting` or `Done` | A row of the sessions list, and a card if it has a project            |
| **What you do**  | Create, search, move and order                                           | Go to its tab, clear what it asks, link it to a project, get an alert |

Your projects are plain folders. They stay yours, with or without rex-proj.

## Requirements

- **macOS.** No other system is supported.
- **[Rex](https://www.superlogical.com/rex)**, the terminal that rex-proj is made for.
- **[Claude Code](https://code.claude.com/docs/en/setup)**, whose sessions rex-proj lists, opens and resumes. Other agents aren't supported.

## Install

These steps are for zsh and a Mac with Apple silicon. The docs have them for [Intel, Go, fish and bash](https://rex-proj.grokkingtech.io/docs/install/#get-the-program).

1. Get the program. It prints its version when it works.

   ```sh
   mkdir -p ~/go/bin && curl -fsSL \
     https://github.com/carlisia/rex-proj/releases/latest/download/proj_darwin_arm64.tar.gz \
     | tar -xz -C ~/go/bin proj \
     && ~/go/bin/proj --version
   ```

2. Let your shell find it, and choose the folder that holds your projects:

   ```sh
   echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc
   echo 'export REXPROJ="$HOME/projects"' >> ~/.zshrc
   source ~/.zshrc && mkdir -p "$REXPROJ"
   ```

3. Add the `/proj` skill to Claude Code:

   ```sh
   proj skill setup
   ```

4. Start your first project, and open the board:

   ```sh
   proj new My first project --open
   proj board
   ```

Later, `proj update` gets you the latest release. `proj uninstall` uninstalls rex-proj and leaves your projects as they are. Both need a version newer than v0.2.0.

## The docs

| Page | What it has |
| --- | --- |
| [Install](https://rex-proj.grokkingtech.io/docs/install/) | Every way to install, update and uninstall |
| [Workspace and categories](https://rex-proj.grokkingtech.io/docs/workspace/) | How your projects lie on disk, cloud drives, a second Mac |
| [Commands](https://rex-proj.grokkingtech.io/docs/commands/) | Every `proj` command |
| [Board](https://rex-proj.grokkingtech.io/docs/board/) | The two views, [every key](https://rex-proj.grokkingtech.io/docs/board/keys/), a [floating board](https://rex-proj.grokkingtech.io/docs/board/floating/), and the board [on your phone](https://rex-proj.grokkingtech.io/docs/board/phone/) |
| [Alerts](https://rex-proj.grokkingtech.io/docs/alerts/) | Get told when a session needs you |
| [Usage limits](https://rex-proj.grokkingtech.io/docs/usage-limits/) | How much of each provider you have used |
| [Workers outside the agent](https://rex-proj.grokkingtech.io/docs/workers/) | Show a worker that the agent didn't start |
| [The `/proj` skill](https://rex-proj.grokkingtech.io/docs/skill/) | Save a checkpoint, so that a fresh session can go on |
| [Files and data](https://rex-proj.grokkingtech.io/docs/files/) | What rex-proj reads, writes and runs |
| [Limitations](https://rex-proj.grokkingtech.io/docs/limitations/) | What it doesn't do |

## Contributing

- **[GLOSSARY.md](GLOSSARY.md)** has the one word for each thing, in the code, on the screen and in the documents.
- **[docs/areas.md](docs/areas.md)** maps the code: which files belong to which area, and where two areas meet.
- **[docs/rex.md](docs/rex.md)** says how `proj` and `rex` behave together, for a change to anything that calls `rex` and for running either in a test.
- **[docs/releasing.md](docs/releasing.md)** says what a change leaves for the changelog and the docs, and how a release is cut.
- **[docs/guide](docs/guide)** has the pages of the docs, and `docs/hugo/build.sh` builds them.

The website is in `site/`, as plain HTML, CSS and JavaScript, and **[DESIGN.md](DESIGN.md)** has its design. To see it on your computer, with [Node.js](https://nodejs.org) installed:

```sh
npx serve site
```
