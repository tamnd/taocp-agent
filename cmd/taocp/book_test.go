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
	content := t.TempDir()
	if err := os.MkdirAll(filepath.Join(content, "blueprint"), 0o750); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"book", "index", "-book", book, "-content", content}, &out, &errb); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "1 nodes (1 exercise), 1 with the flag rating-check") || !strings.Contains(out.String(), "wrote 1 new nodes") {
		t.Errorf("stdout: %s", out.String())
	}
	if !strings.Contains(errb.String(), "content/vol2/exercises/3.1/13.md: 3.1-13: the rating Mg2 is not") {
		t.Errorf("stderr: %s", errb.String())
	}
	files, _ := filepath.Glob(filepath.Join(content, "blueprint", "nodes", "TA*.yaml"))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	b, _ := os.ReadFile(files[0])
	if strings.Contains(string(b), "test exercise") || !strings.Contains(string(b), "volume: \"2\"") {
		t.Errorf("node:\n%s", b)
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
