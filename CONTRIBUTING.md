# Contributing

Thanks for wanting to help! I maintain rex-proj alone, so these rules are here to help me keep up with reviews.

## Pick something for the upcoming version

- **Choose an issue planned for the next version.** That's the lowest version in the [open milestones](https://github.com/carlisia/rex-proj/milestones). A pull request for a later one fails the `version` check. That doesn't mean your change is bad, only that it'll have to wait.
- **Want to work on a later one?** Ask in the issue first. I may move it up.
- **No issue for it yet?** [Open one](https://github.com/carlisia/rex-proj/issues/new/choose) before you write code, so you don't spend your time on something I can't accept. A typo doesn't need one.
- **One open pull request at a time.** This helps me keep the bots at bay.

## AI is welcome, with a person behind it

I use AI to build rex-proj too. But I also run manual tests as implementations progress, and I am a heavy user of this tool myself.

For contributors, I need to know there's someone on the other end, and I expect that you care:

- **Say that you used it:** which tool, and for how much of the work.
- **Understand every line.** You can explain what your change does, and how it fits with the rest and with the [principles of the project](PRODUCT.md).
- **Read and trim what it wrote,** the description included.
- **Answer the review yourself.**

I close a pull request when nobody has answered the review for a couple of weeks. Tell me when you're back, and I'll gladly open it again.

## Before you open a PR

- Add a test for what you changed, and run `go test -race ./...` and [`golangci-lint run`](https://golangci-lint.run). The checks run both. Some tests only run on a Mac. If you don't have one, say what you couldn't run.
- Unless you're fixing a typo, leave `README.md`, `CHANGELOG.md` and `docs/guide` as they are, and write what they should say in the description.
- The `version` check runs right away. The other checks start once I've looked at your change and approved their runs, so they may take a while to show up.

## Find your way around the code

- **[GLOSSARY.md](GLOSSARY.md)** has the one word for each thing, in the code, on the screen and in the documents.
- **[docs/areas.md](docs/areas.md)** maps the code: which files belong to which area, and where two areas meet.
- **[docs/rex.md](docs/rex.md)** says how `proj` and `rex` behave together, for a change to anything that calls `rex` and for running either in a test.
- **[docs/releasing.md](docs/releasing.md)** says what a change leaves for the changelog and the docs, and how a release is cut.
- **[docs/guide](docs/guide)** has the pages of the docs, and `docs/hugo/build.sh` builds them.

The website is in `site/`, as plain HTML, CSS and JavaScript, and **[DESIGN.md](DESIGN.md)** has its design. To see it on your computer, with [Node.js](https://nodejs.org) installed:

```sh
npx serve site
```

## Found a security problem?

Please use the [private form](https://github.com/carlisia/rex-proj/security/advisories/new), and not a public issue, so I can fix it first.
