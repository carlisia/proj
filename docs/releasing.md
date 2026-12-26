# Releasing

## While you work

A change that someone who uses `proj` would notice gets a line under `## Unreleased` in [CHANGELOG.md](../CHANGELOG.md), in the same commit. Write what they can do now, or what no longer goes wrong, under `### Added`, `### Changed` or `### Fixed`. Refactors, tests, lint and CI get no line, and several commits for one feature share one.

## Cutting a release

1. In `CHANGELOG.md`, rename `## Unreleased` to the version and date, such as `## v0.2.0 - 2027-01-15`, and add an empty `## Unreleased` above it.
2. Read the notes as they will appear: `scripts/release-notes.sh v0.2.0`.
3. Commit, push `main`, and wait for its checks to pass.
4. Tag it:

   ```sh
   git tag v0.2.0
   git push origin v0.2.0
   ```

The `release` workflow runs the checks on the tag, then [GoReleaser](https://goreleaser.com) builds `proj` for macOS and Linux (amd64 and arm64) and publishes a GitHub release with the archives, their checksums, and that section of the changelog. If a check fails, or the version has no section, nothing is published.

## Rules

- **Version numbers:** `vMAJOR.MINOR.PATCH`. Below `v1.0.0`, raise MINOR for a feature or a breaking change and PATCH for a fix.
- **Pre-releases:** a tag such as `v0.2.0-rc.1` makes one, with the text under `## Unreleased` as its notes.
- **Never move a published tag:** the Go module proxy keeps the first commit it saw for a version. Fix a bad release with a new one.
- **Licenses:** each archive carries `LICENSE` and `THIRD_PARTY_NOTICES.txt`, which `scripts/notices.sh` writes from the modules in the build. A module without a license file stops the release.

To build the archives in `dist/` without publishing: `goreleaser release --snapshot --clean`.
