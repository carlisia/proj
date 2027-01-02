# Contributing

Thanks for wanting to help! I maintain rex-proj alone, so these rules are here to help me keep up with reviews.

## Pick something for the upcoming version

- **Choose an issue planned for the next version.** That's the lowest version in the [open milestones](https://github.com/carlisia/rex-proj/milestones). A pull request for a later one fails the `version` check. That doesn't mean your change is bad, only that it'll have to wait.
- **Want to work on a later one?** Ask in the issue first. I may move it up.
- **No issue for it yet?** [Open one](https://github.com/carlisia/rex-proj/issues/new/choose) before you write code, so you don't spend your time on something I can't accept. A typo doesn't need one.
- **One open pull request at a time.** This helps me keep the bots at bay.

### Found a security problem?

I am very diligent testing any operation that has file access or could spill out access to things outside the boundary for rex-proj.

But if you find any security issue, please use the [private form](https://github.com/carlisia/rex-proj/security/advisories/new) to let me know.

## AI is welcome, with a person behind it

I use AI to build rex-proj too. But I also run manual tests as implementations progress, and I am a heavy user of this tool myself.

For contributors, I need to know there's someone on the other end, and I expect that you care:

- **Say that you used it:** which tool, and for how much of the work.
- **Understand every line.** You can explain what your change does, and how it fits with the rest and with the [principles of the project](PRODUCT.md).
- **Read and trim what it wrote,** the description included.
- **Answer the review yourself.**

I close a pull request when nobody has answered the review for a couple weeks. Tell me when you're back, and I'll gladly open it again.

## Before you open it

- Add a test for what you changed, and run `go test ./...`. Some tests only run on a Mac. If you don't have one, say what you couldn't run. But that means you don't use rex-proj so, why.
- Leave `README.md`, `CHANGELOG.md` and `docs/guide` as they are, and write what they should say in the description.
- The checks start once I've looked at your change and approve their runs, so they may take a while to show up.

The [README](README.md#contributing) says where to find your way around the code.
