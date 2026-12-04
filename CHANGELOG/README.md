# Changelog

The changes in each release are recorded in one file per minor version, newest first. A release's page on
GitHub points at the section for that release.

- [v1.0](CHANGELOG-1.0.md)
- [v0.1](CHANGELOG-0.1.md)

## Adding a release

1. Add a `## vX.Y.Z` section to the newest file, in the same PR as the change. The release page carries the
   release date, so the section does not need one.
2. Starting a new minor version (v0.2.0): create `CHANGELOG-0.2.md` and link it above.
3. Tag the release. The release workflow refuses a final tag whose `## vX.Y.Z` section is missing.