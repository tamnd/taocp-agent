# Changelog

All changes that a user can see are in this file. The format follows Keep a Changelog, and the versions follow Semantic Versioning.

## Unreleased

### Added

- `taocp guard build` and `taocp guard check`, the leak guard of spec 08.6. The build hashes each run of 10 words of the book text with HMAC-SHA256 under the key in TAOCP_GUARD_KEY and writes the first 5 bytes of each hash. The check fails a file with more than 2 runs in the list, and gives the lines but no text. With no key, the check writes a warning and passes.
- `taocp check`, which checks the map of the content repository: the tags, the references, the uses with no cycle, the kinds, the volumes, the sections, the ratings, the flags, the summaries and the routes.
- `taocp status`, which prints the status of each node from the record of the Lean build, with filters by status, volume and section.
- `taocp index`, which checks the record of the Lean build and copies it to records/lean.json.
- `taocp site build`, `taocp site check` and `taocp site serve`. The site has the pages of site/, the book with a page for each volume and each section, the map, a page for each node, the trust report, the search, the JSON in api/, llms.txt and the sitemap.
- The command `taocp` with `taocp version` and the help text. The other commands of spec 10.1 exit with code 3 and name the milestone that adds them.
- The CI: gofmt, go mod tidy, vet, the tests with the race detector, golangci-lint, govulncheck, a smoke test, actionlint, zizmor, the dependency review, CodeQL and the OpenSSF scorecard.
- The release workflow. A tag builds the binaries for Linux, macOS and Windows, with checksums and a build provenance attestation.
