# Changelog

All changes that a user can see are in this file. The format follows Keep a Changelog, and the versions follow Semantic Versioning.

## Unreleased

### Added

- The command `taocp` with `taocp version` and the help text. The other commands of spec 10.1 exit with code 3 and name the milestone that adds them.
- The CI: gofmt, go mod tidy, vet, the tests with the race detector, golangci-lint, govulncheck, a smoke test, actionlint, zizmor, the dependency review, CodeQL and the OpenSSF scorecard.
- The release workflow. A tag builds the binaries for Linux, macOS and Windows, with checksums and a build provenance attestation.
