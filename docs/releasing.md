# Releasing

## While you work

A change edits neither [CHANGELOG.md](../CHANGELOG.md), [README.md](../README.md) nor the pages in [guide](guide). It leaves a note instead: a file of its own beside its patch, outside the repository, so that changes made at the same time never meet in those documents. For a change that someone who uses rex-proj would notice, the note has:

- **The changelog entry:** what they can do now, or what no longer goes wrong, and whether that is added, changed or fixed. A change that goes on with a feature names that feature's entry, and the two share it.
- **The docs' facts:** what the docs must now say, and the page and section it belongs to.

For a refactor, tests, lint or CI, the note says that there is nothing to report.

The changelog, the README and the docs are written from the notes once the changes are put together, in commits of their own after the last commit of code. A changelog entry goes under `## Unreleased`, under `### Added`, `### Changed` or `### Fixed`.

## Cutting a release

1. Check that every note since the last release has reached `CHANGELOG.md` and `docs/guide`, and write in any that has not.
2. In `CHANGELOG.md`, rename `## Unreleased` to the version and date, such as `## v0.2.0 - 2027-01-15`, and add an empty `## Unreleased` above it.
3. Read the notes as they will appear: `scripts/release-notes.sh v0.2.0`.
4. Run `go list -m -u all`, and look at the eight pins of the workflows: five actions by SHA, and golangci-lint, GoReleaser and govulncheck by version. The docs have two more: Hugo in `docs/hugo/build.sh`, and its theme in `docs/hugo/go.mod`.
5. Commit, push `main`, and wait for its checks to pass. A push of documents alone starts none but `site`: look at those of the last commit that started them.
6. On a machine with `rex`, run `go test ./...` on that commit. The checks run where there is no `rex` and skip every test of a real Rex server, so this is the only run of those tests before the release.
7. Tag it:

   ```sh
   git tag v0.2.0
   git push origin v0.2.0
   ```

8. Once the release is out, close its milestone on GitHub. The `version` workflow takes the lowest version with an open milestone for the next one.

The `release` workflow runs the checks and the vulnerability scan on the tag, then [GoReleaser](https://goreleaser.com) builds rex-proj for macOS (amd64 and arm64) and publishes a GitHub release with the archives, their checksums, and that section of the changelog. If a check or the scan fails, or the version has no section, nothing is published.

The release is a draft while its files go up, and is published last, so `proj update` and the download links lead to the release before it until the new one is whole. A job that stops halfway leaves a draft, which nobody sees: run the job again, and delete the draft.

Never make the release on GitHub by hand, with "Draft a new release" or `gh release create`: push the tag, and let the workflow make it. A release that is there already is public while its files go up, so `proj update` answers `404 Not Found; try again later` for that time. If the job then stops halfway, running it again fails on the files that are there (`422 already_exists`), and can leave an archive beside checksums of another build, which `proj update` refuses. To repair that, delete the release on GitHub, keep the tag, and run the job again.

## Rules

- **Version numbers:** `vMAJOR.MINOR.PATCH`. Below `v1.0.0`, raise MINOR for a feature or a breaking change and PATCH for a fix.
- **Pre-releases:** a tag such as `v0.2.0-rc.1` makes one, with the text under `## Unreleased` as its notes.
- **Never move a published tag:** the Go module proxy keeps the first commit it saw for a version. Fix a bad release with a new one.
- **Licenses:** each archive carries `LICENSE` and `THIRD_PARTY_NOTICES.txt`, which `scripts/notices.sh` writes from the modules in the build. A module without a license file stops the release.
- **The checks:** they run on each push to `main` and each pull request, unless it changes only documents: a `.md` file at the top of the repository, or anything in `docs/`. They fail when `go mod tidy` would change `go.mod` or `go.sum`: run `go mod tidy` and commit what it writes. They also build the board of the page, and fail when the code no longer fits it.
- **The page:** the `site` workflow builds its board from the code on each push to `main` that changes either, and publishes it. The copy in `site/board/` is for a look at the page on your own machine: `site/play/build.sh` renews it. The pictures of the board are taken by hand, with `site/play/shots.mjs`, and the recording in the README with `site/play/film.mjs`.
- **The docs:** the same workflow builds them, on a push to `main` that changes `docs/guide` or `docs/hugo`, and after each release. `/docs` has the latest release, from its tag, or `main` until a release has docs, `/docs/main` has `main`, and each minor version has its newest release, such as `/docs/v0.3`. So a fix to the docs of a release shows at `/docs` once the next one is out.
- **Pull requests for another version:** the `version` workflow fails a pull request that closes an issue planned for another version than the next one. To take it anyway, move the issue to the next version's milestone and run the job again.
- **GoReleaser:** the `check` and `release` workflows name the same exact version, so a release is built by what the checks ran. Raise it in both at once, after `goreleaser check` and a build of the archives with that version.
- **Dependencies with a known hole:** the `vulnerabilities` workflow looks for one with `govulncheck` every Monday, whenever you start it by hand, and before every release, which it holds back; it fails when rex-proj calls code that has one. It changes nothing: raise the dependency, or the Go version in `go.mod`, by hand.
- **Mistakes in our own code:** the `codeql` workflow looks for security mistakes on each push to `main` and each pull request that changes more than documents, and every Monday. What it finds is under Security > Code scanning on GitHub, for maintainers alone. The workflow fails until each one is fixed or dismissed there, and holds no release back. It reads the Go code, the JavaScript of the page and the workflows. It reads the Go code on macOS, since a scan on Linux passes without the files that build only there. Leave GitHub's own default setup of CodeQL off: the two cannot run together.

To build the archives in `dist/` without publishing: `goreleaser release --snapshot --clean`.
