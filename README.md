# taocp-agent

The toolchain of [taocp](https://github.com/tamnd/taocp), the public project that states the definitions, theorems, algorithms, programs and exercises of The Art of Computer Programming in Lean 4, proves the items that have a known answer, and explains them to students. The command is `taocp`. It indexes the book on the machine of the owner, checks the map of the content repository, gives the status of each node from the record of the Lean build, runs the leak guard and builds the site [taocp.tamnd.com](https://taocp.tamnd.com).

This toolchain does not decide that a result is proved. The Lean kernel decides that, and `taocp` only reads the record of the build.

## Install

You need Go 1.27 or later.

```sh
go install github.com/tamnd/taocp-agent/cmd/taocp@latest
```

Each release on GitHub also has binaries for Linux, macOS and Windows, with checksums and a build provenance attestation.

## Use

Run the commands in a clone of `tamnd/taocp`.

```sh
taocp check                    # check the map in blueprint/
taocp status -summary          # count the nodes by status
taocp status -section 1.2.6    # the status of each node of a section
taocp index -lean lean.json    # copy the record of the Lean build to records/lean.json
taocp site build -out public   # build the site, then check it
taocp site serve -dir public   # serve the built site on 127.0.0.1:8080
taocp guard check -data guard/shingles.bin docs   # look for book text, with the key in TAOCP_GUARD_KEY
taocp book index -book ../taocp-book   # write the nodes of the exercises and of the items of Sections 1.1 and 1.2
taocp classify propose -section 1.2    # propose a kind for each exercise of Section 1.2 that has none
taocp classify list -section 1.2       # the proposals that wait for a person
taocp classify accept 1.2.6-42 K3 -by <name>   # a person accepts a kind
taocp fidelity run -lean ../taocp-lean -section 1.2   # the checks F1, F2 and F4 → records/fidelity.json
taocp eval state -lean ../taocp-lean      # the set E-state: are the pinned statements still the same
taocp eval fidelity -lean ../taocp-lean   # the set E-fidelity: does the battery catch each planted error
```

`taocp book index` runs only on the machine of the owner, with a clone of the private `tamnd/taocp-book`. It writes one node per exercise of Volumes 1 to 4B, and one node per numbered equation, algorithm, theorem and law of the sections of `-text` (Sections 1.1 and 1.2 by default), and one node per item of `blueprint/unnumbered.yaml`, the list of the items that the book does not number. A node has a reference, a kind, a title in the words of the project, the volume, the section, the number, the rating, the pages and the uses edges that the indexer finds by pattern. It has no text of the book. A new node gets the tag `TA` and 8 characters from the SHA-256 of its reference. A node that is in the map keeps its tag and the fields that a person wrote. The references follow spec 07.5: `1.2.6-42` for an exercise, `1.2.6-(21)` for an equation, `Algorithm 1.1E` for an algorithm, `Theorem 1.2.4F` for a theorem, `Law 1.2.4A` for a law, and `1.1-def-algorithm` for an item that the book does not number. The indexer fixes the corpus defects of spec 07.1 and prints each one with the path of its file. A second run with no change in the book writes nothing.

`taocp classify propose` runs the `classifier` role of `prompts/classifier.md` on the exercises of a section that have no kind and no proposal. It sends the private text of each exercise to the model, so it runs only on the machine of the owner. It writes the answer of the model to the field `proposal` of the node: the kind K1 to K9 or informal (spec 06.3), the number of parts, a short reason, the role and model, and the date. A proposal is never the kind of the node. A person accepts a kind with `taocp classify accept`, and the names go into the field `accepted`. The kind becomes the field `exkind` when one person accepts it, or two people for informal. `taocp check` refuses an `exkind` that has too few names. The default client is `api`, the Claude API with the key in `ANTHROPIC_API_KEY`, and the default model is Claude Haiku 5.5 (spec 10.6). Spec 14.6 rule 7 lets book text go only through the API of an allowed provider, so do not use the command line clients of a subscription (`-llm claude` or `-llm codex`) for it.

`taocp fidelity run` reads the fidelity files `fidelity/<section>.yaml` of taocp-lean, one entry for each stated exercise, and writes `records/fidelity.json`, with the checks of each node by its reference (spec 06.6). F1 passes when the statements build with no `sorry` and each witness theorem that the entry names is in the record of the build with no `sorry`. F2 passes when each small case theorem that the entry names is in the record with no `sorry`. A check that names no theorem is an argument in words, and its state is read: a person must accept it. F4 runs `scripts/f4.py` of taocp-lean on the answers of K3 and K4. F7 is recorded when the entry names a bridge theorem. F3 and F5 are the work of roles and F6 is the signature of a person, so they are not run, and no node is faithful yet. The record of the build in `records/lean.json` must be the build of the commit of taocp-lean, and the command refuses a run when they differ. The trust page shows F1, F2 and F4 of each node, and the site writes the record to `api/fidelity.json`.

`taocp eval` runs the evaluation sets of spec 10.9. The sets are in `eval/` and are part of the binary. E-state has an entry for each stated exercise: the reference, the kind, the path of the problem file in taocp-lean, and a hash of the `answer` and `statement` definitions, with spaces collapsed and comments left out. The hashes are of the commit of taocp-lean in the set. An entry with no signature is a candidate: a person signs it after a review. `taocp eval state` exits with code 1 when a statement of taocp-lean is not the pinned one. With `-candidate <dir>`, it compares each statement of a tree with the same paths, such as the output of a new stater, and prints the differences. E-fidelity is a list of planted errors, each with its class (spec 06.6), the definition it changes, the text before and after, and the check that must catch it. `taocp eval fidelity` applies each error to a copy of the problem file. For a changed `answer` it runs `scripts/f4.py` on the copy. It then finds the Lean checks in `TAOCP/Fidelity` that read the changed definition. An error that F4 does not catch and that no check reads is missed, and each miss is a bug in the battery. An error that a check reads needs a Lean build to decide; `-out <dir>` writes the changed files for that build. `taocp eval prove` exits with code 3, because the set E-prove starts at milestone S2.

The status of a node is computed from `records/lean.json` and `records/fidelity.json`. Nobody writes it by hand.

The exit codes are 0 for success, 1 for a failed check or a failed run, 2 for a usage error and 3 for a command that is not written yet. The help text gives the milestone of each command that is not written yet. The commands come from spec 10.1 in `tamnd/taocp`.

## The book text stays private

The book is in the private repository `tamnd/taocp-book`. Only the commands `taocp book` read it, and they write only references, ratings, markers and edges into the public tree. No public repository of the project holds text of the book. The leak guard checks this: `taocp guard build` runs on the machine of the owner and writes `guard/shingles.bin` of `tamnd/taocp`, a list of keyed hashes of each run of 10 words of the book. The CI of each public repository runs `taocp guard check` on the changed files of a pull request. The key is a secret, so the list tells nothing about the text.

## Develop

```sh
make check      # gofmt, vet, the tests with the race detector, and golangci-lint
```

Read [CONTRIBUTING.md](CONTRIBUTING.md) before you open a pull request.

## Licence

MIT. See [LICENSE](LICENSE).
