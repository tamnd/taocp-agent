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
```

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
