package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
	"github.com/tamnd/taocp-agent/fidelity"
)

func runFidelity(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: fidelity needs a subcommand: run", errUsage)
	}
	switch args[0] {
	case "run":
		return fidelityRun(args[1:], stdout, stderr)
	case "sign":
		return fmt.Errorf("%w: taocp fidelity sign is not written yet; milestone S2 adds it", errLater)
	}
	return fmt.Errorf("%w: unknown subcommand %q; use run", errUsage, args[0])
}

// fidelityRun runs F1, F2 and F4 (and F7 where a bridge theorem exists) on the stated exercises of a section, and writes records/fidelity.json. The record of the build, records/lean.json, must be the build of the commit of taocp-lean that the fidelity files come from.
func fidelityRun(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp fidelity run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	content := fs.String("content", ".", "the root of the content repository")
	lean := fs.String("lean", "../taocp-lean", "the root of taocp-lean, with fidelity/*.yaml and scripts/f4.py")
	section := fs.String("section", "", "only the exercises of this section and its subsections; empty means all")
	python := fs.String("python", "python3", "the Python that runs scripts/f4.py")
	if err := parse(fs, args); err != nil {
		return err
	}
	p, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	if p.Lean == nil {
		return fmt.Errorf("%s has no records/lean.json; run taocp index -lean first", *content)
	}
	if err := sameCommit(*lean, p.Lean.Commit); err != nil {
		return err
	}
	files, err := fidelity.ReadFiles(*lean)
	if err != nil {
		return err
	}
	f4, err := fidelity.RunF4(*lean, *python)
	if err != nil {
		return err
	}
	rec := p.FidelityOf
	if rec == nil {
		rec = &blueprint.FidelityRecord{}
	}
	nodes := map[string]blueprint.Fidelity{}
	for ref, f := range rec.Nodes {
		if !inSection(fidelity.Section(ref), *section) {
			nodes[ref] = f
		}
	}
	rec.Nodes = nodes
	rec.Lean = blueprint.FidelitySource{Repository: p.Lean.Repository, Commit: p.Lean.Commit, Built: p.Lean.Built}
	rec.F4 = f4.Summary
	count := map[string]map[string]int{}
	ran, skipped := 0, 0
	for _, file := range files {
		for _, s := range file.Skipped {
			if inSection(fidelity.Section(s.ID), *section) {
				skipped++
			}
		}
		for _, it := range file.Items {
			if !inSection(fidelity.Section(it.ID), *section) {
				continue
			}
			n := p.ByRef(it.ID)
			if n == nil {
				return fmt.Errorf("fidelity/S%s.yaml: the map has no node %s", strings.ReplaceAll(file.Section, ".", "_"), it.ID)
			}
			f, err := fidelity.Run(it, p.Lean, f4)
			if err != nil {
				return err
			}
			f.Tag = n.Tag
			rec.Nodes[it.ID] = f
			ran++
			for id, c := range f.Checks {
				if count[id] == nil {
					count[id] = map[string]int{}
				}
				count[id][c.State]++
			}
			for _, id := range []string{"F1", "F2", "F4"} {
				if c := f.Checks[id]; c.State == blueprint.CheckFail {
					fmt.Fprintf(stdout, "%s %s fail: %s\n", it.ID, id, c.Note)
				}
			}
		}
	}
	if ran == 0 {
		return fmt.Errorf("the fidelity files of %s have no stated exercise of Section %s", *lean, *section)
	}
	out, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	dst := filepath.Join(*content, "records", "fidelity.json")
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(dst, append(out, '\n'), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d stated exercises, %d not stated; build %s; %s\n", ran, skipped, short(p.Lean.Commit), f4.Summary)
	failed := 0
	for _, id := range []string{"F1", "F2", "F4"} {
		c := count[id]
		failed += c[blueprint.CheckFail]
		fmt.Fprintf(stdout, "%s: %d pass, %d read, %d fail, %d n/a\n", id, c[blueprint.CheckPass], c[blueprint.CheckRead], c[blueprint.CheckFail], c[blueprint.CheckNA])
	}
	fmt.Fprintf(stdout, "wrote %s\n", dst)
	if failed > 0 {
		return fmt.Errorf("%d checks failed", failed)
	}
	return nil
}

// sameCommit refuses a run when taocp-lean is not at the commit of the build record, or when its fidelity files, problems or checks have changes that are not committed.
func sameCommit(lean, commit string) error {
	head, err := exec.Command("git", "-C", lean, "rev-parse", "HEAD").Output() // #nosec G204 -- git on a path of the user
	if err != nil {
		return fmt.Errorf("%s is not a clone of taocp-lean: %v", lean, err)
	}
	if h := strings.TrimSpace(string(head)); h != commit {
		return fmt.Errorf("taocp-lean is at %s, and records/lean.json is the build of %s; run taocp index -lean with the record of the same commit", short(h), short(commit))
	}
	dirty, err := exec.Command("git", "-C", lean, "status", "--porcelain", "--", "fidelity", "TAOCP/Problems", "TAOCP/Fidelity", "scripts/f4.py").Output() // #nosec G204 -- git on a path of the user
	if err != nil {
		return err
	}
	if d := strings.TrimSpace(string(dirty)); d != "" {
		return fmt.Errorf("taocp-lean has changes that are not committed:\n%s", d)
	}
	return nil
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}
