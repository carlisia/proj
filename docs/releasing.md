# Releasing

A release starts with a tag. From an up-to-date `main` whose checks pass:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The `release` workflow runs the checks on the tag, then [GoReleaser](https://goreleaser.com) builds `proj` for macOS and Linux (amd64 and arm64) and publishes a GitHub release with the archives, their checksums, and a changelog of the commits since the last tag. If a check fails, nothing is published.

- **Version numbers:** `vMAJOR.MINOR.PATCH`. Below `v1.0.0`, raise MINOR for a feature or a breaking change and PATCH for a fix. A tag such as `v0.2.0-rc.1` makes a pre-release.
- **Changelog:** commits titled `feat` and `fix` get a section each, and `docs`, `test`, `chore` and `ci` are left out.
- **Never move a published tag:** the Go module proxy keeps the first commit it saw for a version. Fix a bad release with a new one.

- **Licenses:** each archive carries `LICENSE` and `THIRD_PARTY_NOTICES.txt`, which `scripts/notices.sh` writes from the modules in the build. A module without a license file stops the release.

To build the archives in `dist/` without publishing: `goreleaser release --snapshot --clean`.
