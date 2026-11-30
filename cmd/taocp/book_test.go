package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBookIndex(t *testing.T) {
	book := t.TempDir()
	for _, v := range []string{"vol1", "vol2", "vol3", "vol4a", "vol4b"} {
		if err := os.MkdirAll(filepath.Join(book, "content", v, "exercises"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	// The exercise is written for the test. It is not from the book.
	ex := filepath.Join(book, "content", "vol2", "exercises", "3.1", "13.md")
	if err := os.MkdirAll(filepath.Dir(ex), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ex, []byte("---\nsection: \"3.1\"\nvolume: 1\nbook_pages: \"1–9\"\nexercise: 13\nrating: \"Mg2\"\nrecommended: false\n---\n**13.** A test exercise.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The section file is written for the test. It is not from the book.
	sec := filepath.Join(book, "content", "vol1", "01_1_1_a_section.md")
	if err := os.WriteFile(sec, []byte("---\nsection: \"1.1\"\nbook_pages: \"1–9\"\nvolume: 1\n---\n**Algorithm E** (*A test*). Steps.\n$$x \\eqno(1)$$\n\n## Exercises\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	content := t.TempDir()
	if err := os.MkdirAll(filepath.Join(content, "blueprint"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(content, "blueprint", "unnumbered.yaml"), []byte("- ref: 1.1-def-algorithm\n  title: The definition of an algorithm\n  uses: [Algorithm 1.1E]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"book", "index", "-book", book, "-content", content}, &out, &errb); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "4 nodes (1 algorithm, 1 definition, 1 equation, 1 exercise), 1 with the flag rating-check") || !strings.Contains(out.String(), "wrote 4 new nodes") {
		t.Errorf("stdout: %s", out.String())
	}
	if !strings.Contains(errb.String(), "content/vol2/exercises/3.1/13.md: 3.1-13: the rating Mg2 is not") {
		t.Errorf("stderr: %s", errb.String())
	}
	files, _ := filepath.Glob(filepath.Join(content, "blueprint", "nodes", "TA*.yaml"))
	if len(files) != 4 {
		t.Fatalf("files: %v", files)
	}
	var all string
	for _, f := range files {
		b, _ := os.ReadFile(f)
		all += string(b)
	}
	if strings.Contains(all, "test exercise") || strings.Contains(all, "A test") || !strings.Contains(all, "volume: \"2\"") || !strings.Contains(all, "ref: Algorithm 1.1E") || !strings.Contains(all, "ref: 1.1-(1)") || !strings.Contains(all, "ref: 1.1-def-algorithm") {
		t.Errorf("nodes:\n%s", all)
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"book"}, 2},
		{[]string{"book", "nothing"}, 2},
		{[]string{"book", "answers"}, 3},
		{[]string{"book", "index", "-book", filepath.Join(book, "none"), "-content", content}, 1},
		{[]string{"book", "index", "-book", book, "-content", filepath.Join(content, "none")}, 1},
	} {
		out.Reset()
		errb.Reset()
		if code := run(c.args, &out, &errb); code != c.code {
			t.Errorf("%q: exit %d, want %d\n%s", c.args, code, c.code, errb.String())
		}
	}
}
