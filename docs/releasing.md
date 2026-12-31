# Releasing

## While you work

A change edits neither [CHANGELOG.md](../CHANGELOG.md) nor [README.md](../README.md). It leaves a note instead: a file of its own beside its patch, outside the repository, so that changes made at the same time never meet in those two documents. For a change that someone who uses rex-proj would notice, the note has:

- **The changelog entry:** what they can do now, or what no longer goes wrong, and whether that is added, changed or fixed. A change that goes on with a feature names that feature's entry, and the two share it.
- **The README's facts:** what the README must now say, and the section it belongs to.

For a refactor, tests, lint or CI, the note says that there is nothing to report.

The two documents are written from the notes once the changes are put together, in commits of their own after the last commit of code. A changelog entry goes under `## Unreleased`, under `### Added`, `### Changed` or `### Fixed`.

## Cutting a release

1. Check that every note since the last release has reached `CHANGELOG.md` and `README.md`, and write in any that has not.
2. In `CHANGELOG.md`, rename `## Unreleased` to the version and date, such as `## v0.2.0 - 2027-01-15`, and add an empty `## Unreleased` above it.
3. Read the notes as they will appear: `scripts/release-notes.sh v0.2.0`.
4. Commit, push `main`, and wait for its checks to pass.
5. On a machine with `rex`, run `go test ./...` on that commit. The checks run where there is no `rex` and skip every test of a real Rex server, so this is the only run of those tests before the release.
6. Tag it:

   ```sh
   git tag v0.2.0
   git push origin v0.2.0
   ```

The `release` workflow runs the checks on the tag, then [GoReleaser](https://goreleaser.com) builds rex-proj for macOS (amd64 and arm64) and publishes a GitHub release with the archives, their checksums, and that section of the changelog. If a check fails, or the version has no section, nothing is published.

## Rules

- **Version numbers:** `vMAJOR.MINOR.PATCH`. Below `v1.0.0`, raise MINOR for a feature or a breaking change and PATCH for a fix.
- **Pre-releases:** a tag such as `v0.2.0-rc.1` makes one, with the text under `## Unreleased` as its notes.
- **Never move a published tag:** the Go module proxy keeps the first commit it saw for a version. Fix a bad release with a new one.
- **Licenses:** each archive carries `LICENSE` and `THIRD_PARTY_NOTICES.txt`, which `scripts/notices.sh` writes from the modules in the build. A module without a license file stops the release.

- **GoReleaser:** the `check` and `release` workflows name the same exact version, so a release is built by what the checks ran. Raise it in both at once, after `goreleaser check` and a build of the archives with that version.
- **Dependencies with a known hole:** the `vulnerabilities` workflow looks for one every Monday with `govulncheck`, and fails when rex-proj calls code that has one. It changes nothing: raise the dependency, or the Go version in `go.mod`, by hand.

To build the archives in `dist/` without publishing: `goreleaser release --snapshot --clean`.
