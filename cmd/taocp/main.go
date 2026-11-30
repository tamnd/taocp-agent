// Command taocp is the toolchain of taocp. It indexes the book on the machine of the owner, checks the map of the content repository, prints the status of each node from the record of the Lean build, runs the leak guard and builds the site taocp.tamnd.com.
//
// Exit codes: 0 for success, 1 for a failed check or a failed run, 2 for a usage error, and 3 for a command that is not written yet.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
)

// Version is the version of taocp. The release build sets it with -ldflags "-X main.Version=v0.1.0".
var Version = "dev"

// errUsage is a usage error. main exits with code 2.
var errUsage = errors.New("usage error")

// errLater is a subcommand that is not written yet. main exits with code 3.
var errLater = errors.New("not written yet")

// command is one subcommand of taocp.
type command struct {
	name      string
	summary   string
	milestone string // the milestone that adds the command, when it is not written yet
	run       func(args []string, stdout, stderr io.Writer) error
}

// commands returns the subcommands of taocp, in the order of the help text of spec 10.1.
func commands() []command {
	return []command{
		{name: "version", summary: "print the version of taocp", run: runVersion},
		{name: "book", summary: "index the private book and write the nodes of the map, with no book text", run: runBook},
		{name: "check", summary: "check the map: tags, references, uses, kinds and fields", run: runCheck},
		{name: "index", summary: "check the record of the Lean build and copy it to records/lean.json", run: runIndex},
		{name: "status", summary: "print the status of each node, from the record of the Lean build", run: runStatus},
		{name: "site", summary: "build, check or serve the site", run: runSite},
		{name: "guard", summary: "build the hashes of the book text, or check files for book text", run: runGuard},
		{name: "classify", summary: "propose the kind of each exercise of a section, list the proposals, or accept a kind", run: runClassify},
		{name: "fidelity", summary: "run the checks F1, F2 and F4 of the stated exercises and write records/fidelity.json", run: runFidelity},
		{name: "eval", summary: "run the evaluation sets E-state and E-fidelity of the agent", run: runEval},
		{name: "queue", summary: "print the work queue of a role, with the reason for each rank", milestone: "S1"},
		{name: "agent", summary: "run one role of the agent within the budget, or write the weekly report", milestone: "S1"},
		{name: "levels", summary: "compute the levels G1 to G6 of each volume", milestone: "S2"},
		{name: "errata", summary: "list the erratum candidates, or draft a letter", milestone: "S2"},
		{name: "lab", summary: "list, run or show the experiments of the computation lab", milestone: "S2"},
		{name: "bench", summary: "export the problem files of a milestone as a benchmark", milestone: "S3"},
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs taocp with the arguments args and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "-help" || args[0] == "--help" {
		usage(stdout)
		return 0
	}
	if args[0] == "-version" || args[0] == "--version" {
		args = []string{"version"}
	}
	for _, c := range commands() {
		if c.name != args[0] {
			continue
		}
		if c.run == nil {
			fmt.Fprintf(stderr, "taocp %s: this command is not written yet. Milestone %s adds it.\n", c.name, c.milestone)
			return 3
		}
		err := c.run(args[1:], stdout, stderr)
		switch {
		case err == nil, errors.Is(err, flag.ErrHelp):
			return 0
		case errors.Is(err, errLater):
			fmt.Fprintf(stderr, "taocp %s: %v\n", c.name, err)
			return 3
		case errors.Is(err, errUsage):
			fmt.Fprintf(stderr, "taocp %s: %v\n", c.name, err)
			return 2
		default:
			fmt.Fprintf(stderr, "taocp %s: %v\n", c.name, err)
			return 1
		}
	}
	fmt.Fprintf(stderr, "taocp: unknown command %q. Run taocp help to see the commands.\n", args[0])
	return 2
}

// usage writes the help text.
func usage(w io.Writer) {
	fmt.Fprintln(w, "taocp is the toolchain of taocp: index the book, check the map, read the Lean build and build taocp.tamnd.com.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage: taocp <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	cs := commands()
	width := 0
	for _, c := range cs {
		width = max(width, len(c.name))
	}
	for _, c := range cs {
		note := ""
		if c.run == nil {
			note = " (not written yet, milestone " + c.milestone + ")"
		}
		fmt.Fprintf(w, "  %-*s  %s%s\n", width, c.name, c.summary, note)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run taocp <command> -h to see the flags of a command.")
}

func runVersion(args []string, stdout, _ io.Writer) error {
	if len(args) > 0 {
		return fmt.Errorf("%w: version takes no arguments", errUsage)
	}
	fmt.Fprintln(stdout, "taocp", Version)
	return nil
}

// names returns the names of the commands, sorted. The tests use it.
func names() []string {
	var out []string
	for _, c := range commands() {
		out = append(out, c.name)
	}
	sort.Strings(out)
	return out
}
