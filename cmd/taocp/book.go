package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
	"github.com/tamnd/taocp-agent/book"
)

func runBook(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: book needs a subcommand: index", errUsage)
	}
	switch args[0] {
	case "index":
		return bookIndex(args[1:], stdout, stderr)
	case "answers", "diff":
		return fmt.Errorf("%w: book %s is not written yet", errLater, args[0])
	}
	return fmt.Errorf("%w: unknown subcommand %q; use index", errUsage, args[0])
}

// bookIndex reads the private book repository and writes one node per exercise, per text item of the sections of -text, and per item of the list of the items that the book does not number, into the map of the content repository. It writes no text of the book. It prints each defect of the corpus with the path of its file to stderr.
func bookIndex(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp book index", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("book", "../taocp-book", "the root of the private book repository")
	content := fs.String("content", ".", "the root of the content repository")
	text := fs.String("text", "1.1,1.2", "the sections whose equations, algorithms and theorems are indexed, with their subsections, separated by commas; none for no text item")
	unnumbered := fs.String("unnumbered", "", "the list of the items that the book does not number (spec 07.5); the default is blueprint/unnumbered.yaml of -content")
	dry := fs.Bool("n", false, "print the counts and the defects, and write nothing")
	if err := parse(fs, args); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(*root, "content")); err != nil {
		return fmt.Errorf("%s is not the book repository; book index runs only on a machine with tamnd/taocp-book: %w", *root, err)
	}
	if _, err := os.Stat(filepath.Join(*content, "blueprint")); err != nil {
		return fmt.Errorf("%s is not the content repository: %w", *content, err)
	}
	var opt book.Options
	if *text != "none" && *text != "" {
		for _, s := range strings.Split(*text, ",") {
			opt.Text = append(opt.Text, strings.TrimSpace(s))
		}
	}
	if *unnumbered == "" {
		*unnumbered = filepath.Join(*content, "blueprint", "unnumbered.yaml")
	}
	list, err := book.LoadUnnumbered(*unnumbered)
	if err != nil {
		return err
	}
	opt.Unnumbered, opt.UnnumberedPath = list, *unnumbered
	p, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	ix, err := book.Run(*root, p.Nodes, opt)
	if err != nil {
		return err
	}
	for _, d := range ix.Defects {
		fmt.Fprintln(stderr, "defect:", d)
	}
	kinds := map[string]int{}
	flagged := 0
	for _, n := range ix.Nodes {
		kinds[n.Kind]++
		if n.HasFlag("rating-check") {
			flagged++
		}
	}
	var parts []string
	for k, c := range kinds {
		parts = append(parts, fmt.Sprintf("%d %s", c, k))
	}
	sort.Strings(parts)
	fmt.Fprintf(stdout, "%d nodes (%s), %d with the flag rating-check, %d defects\n", len(ix.Nodes), strings.Join(parts, ", "), flagged, len(ix.Defects))
	if *dry {
		return nil
	}
	r, err := book.Write(filepath.Join(*content, "blueprint", "nodes"), ix.Nodes)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %d new nodes and changed %d; %d had no change\n", r.Added, r.Changed, r.Same)
	q, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	if probs := q.Check(); len(probs) > 0 {
		for _, s := range probs {
			fmt.Fprintln(stdout, "problem:", s)
		}
		return fmt.Errorf("the map has %d problems after the index", len(probs))
	}
	return nil
}
