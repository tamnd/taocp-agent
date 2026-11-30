package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tamnd/taocp-agent/eval"
)

func runEval(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: eval needs a set: state or fidelity", errUsage)
	}
	switch args[0] {
	case "state":
		return evalState(args[1:], stdout, stderr)
	case "fidelity":
		return evalFidelity(args[1:], stdout, stderr)
	case "prove":
		return fmt.Errorf("%w: the set E-prove starts at milestone S2", errLater)
	}
	return fmt.Errorf("%w: unknown set %q; use state or fidelity", errUsage, args[0])
}

// evalState checks the E-state set against taocp-lean, and with -candidate it measures how many statements a candidate tree reproduces.
func evalState(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp eval state", flag.ContinueOnError)
	fs.SetOutput(stderr)
	lean := fs.String("lean", "../taocp-lean", "the root of taocp-lean")
	cand := fs.String("candidate", "", "a tree with problem files at the same paths, such as the output of a new stater")
	if err := parse(fs, args); err != nil {
		return err
	}
	set, err := eval.LoadState()
	if err != nil {
		return err
	}
	res, err := eval.CheckState(set, *lean, *cand)
	if err != nil {
		return err
	}
	signed, changed, same := 0, 0, 0
	for _, r := range res {
		state := "pinned"
		switch {
		case !r.Found:
			state, changed = "missing", changed+1
		case !r.Same:
			state, changed = "changed", changed+1
		}
		if len(r.Signed) > 0 {
			signed++
		}
		line := fmt.Sprintf("%-10s %-10s %-8s", r.Ref, r.Kind, state)
		if *cand != "" {
			line += " " + r.Candidate
			if r.Candidate == "same" {
				same++
			}
			if r.Difference != "" {
				line += ": " + r.Difference
			}
		}
		fmt.Fprintln(stdout, strings.TrimSpace(line))
	}
	fmt.Fprintf(stdout, "E-state: %d entries, %d signed, %d candidates; the hashes are of taocp-lean %s\n", len(res), signed, len(res)-signed, short(set.Lean))
	if *cand != "" {
		fmt.Fprintf(stdout, "the candidate has the same text for %d of %d; a different text may still be equal by definition, which needs a Lean check\n", same, len(res))
	}
	if changed > 0 {
		return fmt.Errorf("%d statements of taocp-lean are not the pinned ones; a person must sign the new ones and update eval/e-state.yaml", changed)
	}
	return nil
}

// evalFidelity runs the E-fidelity set: each planted error must be caught by the battery.
func evalFidelity(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp eval fidelity", flag.ContinueOnError)
	fs.SetOutput(stderr)
	lean := fs.String("lean", "../taocp-lean", "the root of taocp-lean")
	python := fs.String("python", "python3", "the Python that runs scripts/f4.py")
	out := fs.String("out", "", "write each changed problem file to <out>/<id>/<path>, for a Lean build")
	if err := parse(fs, args); err != nil {
		return err
	}
	set, err := eval.LoadFidelity()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "taocp-eval-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	res, err := eval.RunFidelity(set, *lean, *python, *out, tmp)
	if err != nil {
		return err
	}
	count := map[string]int{}
	for _, r := range res {
		count[r.Verdict]++
		fmt.Fprintf(stdout, "%s %-9s %-22s expect %s: %s; %s\n", r.ID, r.Ref, r.Class, r.Expect, r.Verdict, r.Note)
	}
	fmt.Fprintf(stdout, "E-fidelity: %d planted errors; %d caught, %d missed, %d need a Lean build, %d wait for a role\n", len(res), count[eval.Caught], count[eval.Missed], count[eval.NeedBuild], count["not run"])
	if *out != "" {
		fmt.Fprintf(stdout, "wrote the changed files to %s\n", *out)
	}
	if count[eval.Missed] > 0 {
		return fmt.Errorf("the battery misses %d planted errors; each miss is a bug in the battery (spec 10.9)", count[eval.Missed])
	}
	return nil
}
