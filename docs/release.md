# Release

Moved from AGENTS.md. Same text, not a new decision.

*Proposed (S332, adj 402):* slices keep their changelog entries in
`landed-changed/`, one file each, written with `slicer changelog add`. Before
the owner writes the release section, they run `slicer changelog assemble`.
It writes every entry under `## Unreleased` and deletes the entry files;
`--dry-run` previews it.

*Proposed:* the owner writes a `## vX.Y.Z (YYYY-MM-DD)` section in
`CHANGELOG.md`, creates an annotated `vX.Y.Z` tag whose message is the short
release summary, and pushes that tag. Check the Release Actions run after
the push. ork does not create or push tags.

The proposed workflow tests on Ubuntu and macOS before building darwin/arm64,
darwin/amd64 and linux/amd64 archives. Each archive holds `ork`, `LICENSE`,
`NOTICE` and `README.md`. It uploads archives and `SHA256SUMS` to the release.
New release notes use the annotated tag message followed by the matching
CHANGELOG section; lightweight tags use the section alone. A new release
fails before it is created when `CHANGELOG.md` has no section for the tag.
A signed tag's signature block is left out of the notes. An existing
release keeps its notes and receives replacement assets with `--clobber`.

*Decided (S970, adj 907):* `.github/workflows/ci.yml` runs
`go test -race -timeout 20m ./...`, `go vet ./...` and the gofmt check on
ubuntu-latest on every push to main and every pull request.
*Decided (adj 1492):* `.github/workflows/macos.yml` runs the same steps on
macos-latest weekly, on a release tag and on demand (`workflow_dispatch`), and
the release workflow tests on ubuntu-latest only (adj 1124); the macOS run uses
`go test` without `-race` (adj 1123). Run it on demand before pushing a tag.

After landing, the owner first runs `workflow_dispatch` from the Actions tab.
This proposed dry run tests and builds, retains the archives and checksums
as workflow artifacts, and never creates or edits a release. Its version is
`dev-` plus the short commit SHA. Confirm the test job passes, all three
archives and checksums exist, and the binaries print that version with
`--version` before pushing a release tag.
