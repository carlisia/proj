# rex-proj

<div align="center">

[![Checks](https://github.com/carlisia/rex-proj/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/carlisia/rex-proj/actions/workflows/check.yml)
[![Vulnerability scan](https://github.com/carlisia/rex-proj/actions/workflows/vulnerabilities.yml/badge.svg?branch=main)](https://github.com/carlisia/rex-proj/actions/workflows/vulnerabilities.yml)
[![CodeQL](https://github.com/carlisia/rex-proj/actions/workflows/codeql.yml/badge.svg?branch=main)](https://github.com/carlisia/rex-proj/actions/workflows/codeql.yml)
[![Netlify Status](https://api.netlify.com/api/v1/badges/55a9b17b-13ea-4109-adbf-49a7177d85cc/deploy-status)](https://rex-proj.grokkingtech.io)
[![Latest release](https://img.shields.io/github/v/release/carlisia/rex-proj)](https://github.com/carlisia/rex-proj/releases/latest)
[![License](https://img.shields.io/github/license/carlisia/rex-proj)](https://github.com/carlisia/rex-proj/blob/main/LICENSE)

</div>

rex-proj is a board for the [Rex](https://www.superlogical.com/rex) terminal. It shows your **projects** and every open Claude Code **session** in one place, so you can see at a glance which sessions need you. Press `enter` on a session to go straight to its tab.

<a href="https://rex-proj.grokkingtech.io/">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="site/images/projects-medium-light.png">
    <img src="site/images/projects-medium.png" alt="The projects on the board, in the columns Backlog, Active, Waiting and Done. The selected card, Postgres as a queue, asks a question, and its button says: enter Answer. The other three cards show the goal of their session and its next step.">
  </picture>
</a>

You stop for the day in the middle of something. The next morning, the decisions are somewhere in a very long chat. With rex-proj, you type `/proj` before you stop, and the session saves three things in your project's folder: what you decided, where things stand and what to do next. When you're back, you resume that session, or start a fresh session that reads those files first.

**[Try the board in your browser](https://rex-proj.grokkingtech.io/)**, or **[read the docs](https://rex-proj.grokkingtech.io/docs/)**.

## Install

You need macOS, [Rex](https://www.superlogical.com/rex) and [Claude Code](https://code.claude.com/docs/en/setup).

**[Install rex-proj](https://rex-proj.grokkingtech.io/docs/install/)** takes you from getting the program to your first project. It also says how to [update](https://rex-proj.grokkingtech.io/docs/install/#update) and [uninstall](https://rex-proj.grokkingtech.io/docs/install/#uninstall).

## Your files

Your projects are plain folders, and they stay yours with or without rex-proj. The docs say [what it reads, writes and runs](https://rex-proj.grokkingtech.io/docs/files/) on your computer.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) says how to pick an issue, what to check before you open a PR, and where things are in the code.
