package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
)

// parse parses the flags of a command that takes no arguments.
func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%w: %s takes no arguments", errUsage, fs.Name())
	}
	return nil
}

func runCheck(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	content := fs.String("content", ".", "the root of the content repository")
	if err := parse(fs, args); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(*content, "blueprint")); err != nil {
		return fmt.Errorf("%s is not the content repository: %w", *content, err)
	}
	p, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	probs := p.Check()
	for _, s := range probs {
		fmt.Fprintln(stdout, "problem:", s)
	}
	if len(probs) > 0 {
		return fmt.Errorf("the map has %d problems", len(probs))
	}
	fmt.Fprintf(stdout, "the map is good: %d nodes, %d routes, %d milestones\n", len(p.Nodes), len(p.Routes), len(p.Milestones))
	return nil
}

func runStatus(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	content := fs.String("content", ".", "the root of the content repository")
	only := fs.String("only", "", "print only the nodes with this status, for example stated")
	volume := fs.String("volume", "", "print only the nodes of this volume, for example 4A")
	section := fs.String("section", "", "print only the nodes of this section, for example 1.2.6")
	summary := fs.Bool("summary", false, "print only the counts")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *only != "" && !contains(blueprint.Statuses, *only) {
		return fmt.Errorf("%w: unknown status %q; use one of %s", errUsage, *only, strings.Join(blueprint.Statuses, ", "))
	}
	if *volume != "" && !contains(blueprint.Volumes, strings.ToUpper(*volume)) {
		return fmt.Errorf("%w: unknown volume %q; use one of %s", errUsage, *volume, strings.Join(blueprint.Volumes, ", "))
	}
	p, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	type row struct {
		Tag    string `json:"tag"`
		Ref    string `json:"ref"`
		Status string `json:"status"`
		Kind   string `json:"kind"`
		Title  string `json:"title"`
		Why    string `json:"why"`
	}
	var rows []row
	counts := map[string]int{}
	for _, n := range p.Nodes {
		if *only != "" && n.Status != *only || *volume != "" && n.Volume != strings.ToUpper(*volume) || *section != "" && n.Section != *section {
			continue
		}
		rows = append(rows, row{n.Tag, n.Ref, n.Status, n.Kind, n.Title, n.Why})
		counts[n.Status]++
	}
	if *asJSON {
		if *summary {
			rows = nil
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"counts": counts, "nodes": rows})
	}
	if !*summary {
		for _, r := range rows {
			fmt.Fprintf(stdout, "%s  %-13s  %-12s  %s\n", r.Tag, r.Status, r.Ref, r.Title)
		}
	}
	var parts []string
	for _, s := range blueprint.Statuses {
		if counts[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[s], s))
		}
	}
	if len(parts) == 0 {
		parts = []string{"none"}
	}
	fmt.Fprintf(stdout, "%d nodes: %s\n", len(rows), strings.Join(parts, ", "))
	return nil
}

// runIndex reads the record that the export script of taocp-lean writes, checks it and writes it to records/lean.json of the content repository. A record with a declaration that uses sorry is accepted, because the status rules read it as stated.
func runIndex(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp index", flag.ContinueOnError)
	fs.SetOutput(stderr)
	content := fs.String("content", ".", "the root of the content repository")
	lean := fs.String("lean", "", "the record of the Lean build, from lake exe export in taocp-lean")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *lean == "" {
		return fmt.Errorf("%w: index needs -lean", errUsage)
	}
	f, err := os.Open(*lean)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var rec blueprint.LeanRecord
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return fmt.Errorf("%s: %w", *lean, err)
	}
	if rec.Commit == "" || rec.Toolchain == "" {
		return fmt.Errorf("%s: the record has no commit or no toolchain", *lean)
	}
	if len(rec.Decls) == 0 {
		return fmt.Errorf("%s: the record has no declarations", *lean)
	}
	sorry := 0
	for _, d := range rec.Decls {
		if d.Sorry() {
			sorry++
		}
	}
	out, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	dst := filepath.Join(*content, "records", "lean.json")
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(dst, append(out, '\n'), 0o644); err != nil { // #nosec G306 -- a public record
		return err
	}
	fmt.Fprintf(stdout, "wrote %s: %d declarations from commit %.7s, %d with sorry\n", dst, len(rec.Decls), rec.Commit, sorry)
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
