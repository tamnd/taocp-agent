package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tamnd/taocp-agent/guard"
)

// KeyEnv is the environment variable with the key of the leak guard. The key is a secret. taocp never prints it.
const KeyEnv = "TAOCP_GUARD_KEY"

// BookVolumes are the directories of md/ in the book repository that the guard reads. The -v2 directories are other OCR runs of the same pages, so the guard skips them.
var BookVolumes = []string{"vol1", "vol2", "vol3", "vol4a", "vol4b", "vol4f6"}

// maxCheckSize is the size above which guard check skips a file. The book text in a public file is a short passage, not a large file.
const maxCheckSize = 20 << 20

func runGuard(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: guard needs a subcommand: build or check", errUsage)
	}
	switch args[0] {
	case "build":
		return guardBuild(args[1:], stdout, stderr)
	case "check":
		return guardCheck(args[1:], stdout, stderr)
	}
	return fmt.Errorf("%w: unknown subcommand %q; use build or check", errUsage, args[0])
}

// guardBuild reads the page files of the book, hashes the shingles of each volume and writes the list. The pages of a volume are joined in order, so a sentence across two pages is in the list too.
func guardBuild(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp guard build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	book := fs.String("book", "../taocp-book", "the root of the private book repository")
	out := fs.String("out", "guard/shingles.bin", "the file of the list of hashes")
	if err := parse(fs, args); err != nil {
		return err
	}
	key := os.Getenv(KeyEnv)
	if key == "" {
		return fmt.Errorf("%w: guard build needs the key in %s", errUsage, KeyEnv)
	}
	h, err := guard.NewHasher([]byte(key))
	if err != nil {
		return err
	}
	var all []guard.Hash
	for _, vol := range BookVolumes {
		dir := filepath.Join(*book, "md", vol)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "page_") && strings.HasSuffix(e.Name(), ".md") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		var text strings.Builder
		for _, n := range names {
			b, err := os.ReadFile(filepath.Join(dir, n)) // #nosec G304 -- a page file of the book
			if err != nil {
				return err
			}
			text.Write(b)
			text.WriteByte('\n')
		}
		hs := h.Shingles(text.String())
		fmt.Fprintf(stdout, "%s: %d pages, %d shingles\n", vol, len(names), len(hs))
		all = append(all, hs...)
	}
	d := guard.NewData(all)
	if err := os.MkdirAll(filepath.Dir(*out), 0o750); err != nil {
		return err
	}
	f, err := os.Create(*out) // #nosec G304 -- the output path is a flag
	if err != nil {
		return err
	}
	n, err := d.WriteTo(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s: %d hashes, %d bytes\n", *out, d.Len(), n)
	return nil
}

// guardCheck counts the shingles of each file that are in the list. A directory is read with all its files. A path that does not exist is skipped, because a pull request can delete a file.
func guardCheck(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp guard check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "guard/shingles.bin", "the file of the list of hashes")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("%w: guard check needs the files or the directories to check", errUsage)
	}
	key := os.Getenv(KeyEnv)
	if key == "" {
		fmt.Fprintf(stdout, "::warning::%s is not set, so the leak guard did not run. A pull request from a fork has no secrets; a person must read it for book text.\n", KeyEnv)
		return nil
	}
	h, err := guard.NewHasher([]byte(key))
	if err != nil {
		return err
	}
	d, err := guard.Read(*data)
	if err != nil {
		return err
	}
	var files []string
	for _, p := range fs.Args() {
		info, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			files = append(files, p)
			continue
		}
		err = filepath.WalkDir(p, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() && (e.Name() == ".git" || e.Name() == ".lake" || e.Name() == "node_modules") {
				return filepath.SkipDir
			}
			if !e.IsDir() {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	checked, bad := 0, 0
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			return err
		}
		if info.Size() > maxCheckSize {
			continue
		}
		b, err := os.ReadFile(f) // #nosec G304 -- a file to check
		if err != nil {
			return err
		}
		if bytes.IndexByte(b, 0) >= 0 || bytes.HasPrefix(b, []byte(guard.Magic)) {
			continue // a binary file, or the list itself
		}
		checked++
		m, lines := d.Lines(h, string(b))
		switch {
		case m > guard.MaxMatches:
			bad++
			fmt.Fprintf(stdout, "::error file=%s,line=%d::%s has %d runs of %d words from the book text; the limit is %d. Lines: %s\n", f, lines[0], f, m, guard.Width, guard.MaxMatches, lineList(lines))
		case m > 0:
			fmt.Fprintf(stdout, "%s: %d matches, in the limit of %d\n", f, m, guard.MaxMatches)
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d of %d files have book text", bad, checked)
	}
	fmt.Fprintf(stdout, "no book text in %d files (%d hashes in the list)\n", checked, d.Len())
	return nil
}

// lineList writes at most 20 line numbers.
func lineList(lines []int) string {
	var parts []string
	for i, l := range lines {
		if i == 20 {
			parts = append(parts, fmt.Sprintf("and %d more", len(lines)-20))
			break
		}
		parts = append(parts, fmt.Sprint(l))
	}
	return strings.Join(parts, ", ")
}
