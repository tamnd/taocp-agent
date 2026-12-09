# Changelog

All changes that a user can see are in this file. The format follows Keep a Changelog, and the versions follow Semantic Versioning.

## Unreleased

## v0.0.20 - 2026-12-10

## v0.0.19 - 2026-12-09

## v0.0.18 - 2026-12-09

## v0.0.17 - 2026-12-09

## v0.0.16 - 2026-12-03

## v0.0.15 - 2026-12-02

## v0.0.14 - 2026-12-02

## v0.0.13 - 2026-12-02

## v0.0.12 - 2026-12-02

## v0.0.11 - 2026-12-01

## v0.0.10 - 2026-12-01

- The notes on the exercises of a volume show as "Notes" in tables, links and breadcrumbs, and as "The notes on the exercises of Volume N" in sentences, in place of the raw label `V2-NE`; the place of a node and the exercise pages name the section in full.
- `/learn/` has a study path for each volume of TAOCP, with the sections that have a written solution, the companion chapters, the number of written solutions and the section to start with; the page `/solutions/` lists the exercises with a written solution by volume and section, easiest first, with the rating, the markers and the kind, and the top menu links to it; the section table of a volume of the book has a column of written solutions and a link to the study page of each section.

## v0.0.9 - 2026-12-01

## v0.0.8 - 2026-12-01

- The site has a study page for each section at `/learn/<section>/`, with the chapters to read first (from the `requires` of the companion chapter), the companion chapter, the guide of the Solutions volume and the exercises from the lowest rating, each with its kind, a mark for a written solution and the Lean status; `/learn/` has the Volume 1 course and the reading paths of spec 11.5, with a page for each path at `/learn/paths/`; the handbook volumes come from their `volume.yaml`, the X1 page counts the written, checked, stated and proved exercises of each section and lists the solution files with no exercise in the map, and an exercise page links to the next exercise across sections, to the study page and to the companion chapter.

## v0.0.7 - 2026-12-01

## v0.0.6 - 2026-12-01

## v0.0.5 - 2026-12-01

## v0.0.4 - 2026-12-01

## v0.0.3 - 2026-12-01

## v0.0.2 - 2026-12-01

### Added

- `taocp book index` makes a node for each item that the book does not number, from the list blueprint/unnumbered.yaml of the content repository (flag `-unnumbered`). The reference is `<section>-<short kind>-<name>` of spec 07.5, such as `1.1-def-algorithm` or `1.2.1-thm-induction`, with the short kinds def, thm, anal and ex. The list gives the title, the summary and the uses in the words of the project. It also indexes the laws of a section, such as `Law 1.2.4A`, as theorems, and finds the uses edges of an exercise to a law.
- `taocp classify propose`, `list` and `accept`. The `classifier` role (prompt `prompts/classifier.md`, version 1) proposes the kind K1 to K9 or informal of each exercise of a section, and writes it to the new node field `proposal`. A person accepts a kind with `taocp classify accept`, which writes the new node field `accepted`; the kind becomes `exkind` with one name, or two for informal. `taocp check` refuses an `exkind` without enough names. The default client is the Claude API and the default model is Claude Haiku 5.5. The node page of the site shows the accepted or the proposed kind.
- `taocp fidelity run` runs the fidelity checks F1, F2 and F4 of spec 06.6 (and F7 where a bridge theorem exists) on the stated exercises of a section. It reads the fidelity files of taocp-lean and `scripts/f4.py`, and writes `records/fidelity.json`, keyed by the reference of the node. A check that names no Lean theorem is marked read, for a person to accept. The trust page shows F1, F2 and F4 of each node, and the site writes `api/fidelity.json`. `taocp check` refuses an entry of the record with no node or with a bad state.
- `taocp eval state` and `taocp eval fidelity`, with the evaluation sets of spec 10.9 in `eval/`. E-state pins the `answer` and `statement` of the 20 stated exercises of Section 1.2 by a hash, at taocp-lean 783d668; each entry is a candidate until a person signs it. With `-candidate`, the command compares the statements of another tree. E-fidelity has 12 planted errors in nine classes. The command applies each one to a copy, runs `scripts/f4.py` on a changed answer, and finds the Lean checks that read the changed definition. It exits with code 1 when the battery misses a planted error. `taocp eval prove` exits with code 3 until milestone S2.

### Changed

- `records/fidelity.json` is keyed by the reference of the node, not by the Lean name, and each check has a state, the theorems that do it and a note.

## v0.0.1 - 2026-11-30

### Added

- `taocp book index` indexes the text items of Section 1.1 as well as those of Section 1.2: the default of `-text` is now `1.1,1.2`.
- The job `no-book-text` of the leak guard, in the workflow guard.yml. It builds taocp from the main branch and checks the files that a pull request adds or changes.
- `taocp book index`, which reads the private book repository and writes the nodes of the exercises and of the equations, algorithms and theorems of Section 1.2, with no book text. It fixes the corpus defects of spec 07.1: the volume comes from the directory, the front matter exercises become V1-NE-n to V3-NE-n, 7-n and MPR-n, a rating that does not parse or is above 50 goes to rating_raw with the flag rating-check, a rating of 46 or more gets the flag rating-check, and a page range has "to" in place of the en dash. It prints each defect with the path of its file. The uses edges come from the references in the text of each exercise, and only an edge to an earlier node is kept. `taocp book answers` and `taocp book diff` exit with code 3.
- `taocp guard build` and `taocp guard check`, the leak guard of spec 08.6. The build hashes each run of 10 words of the book text with HMAC-SHA256 under the key in TAOCP_GUARD_KEY and writes the first 5 bytes of each hash. The check fails a file with more than 2 runs in the list, and gives the lines but no text. With no key, the check writes a warning and passes.
- `taocp check`, which checks the map of the content repository: the tags, the references, the uses with no cycle, the kinds, the volumes, the sections, the ratings, the flags, the summaries and the routes.
- `taocp status`, which prints the status of each node from the record of the Lean build, with filters by status, volume and section.
- `taocp index`, which checks the record of the Lean build and copies it to records/lean.json.
- `taocp site build`, `taocp site check` and `taocp site serve`. The site has the pages of site/, the book with a page for each volume and each section, the map, a page for each node, the trust report, the search, the JSON in api/, llms.txt and the sitemap.
- The command `taocp` with `taocp version` and the help text. The other commands of spec 10.1 exit with code 3 and name the milestone that adds them.
- The CI: gofmt, go mod tidy, vet, the tests with the race detector, golangci-lint, govulncheck, a smoke test, actionlint, zizmor, the dependency review, CodeQL and the OpenSSF scorecard.
- The release workflow. A tag builds the binaries for Linux, macOS and Windows, with checksums and a build provenance attestation.
