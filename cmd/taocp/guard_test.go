package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The text is written for the test. It is not from the book.
const guardText = "A small garden grows tomatoes and beans in the summer, and the gardener waters the plants every morning before the heat of the day arrives over the hills."

func TestGuard(t *testing.T) {
	book := t.TempDir()
	for _, v := range BookVolumes {
		dir := filepath.Join(book, "md", v)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		body := "Other words of volume " + v + "."
		if v == "vol2" {
			body = guardText
		}
		if err := os.WriteFile(filepath.Join(dir, "page_0001.md"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	work := t.TempDir()
	data := filepath.Join(work, "guard", "shingles.bin")
	clean := filepath.Join(work, "docs", "clean.md")
	leak := filepath.Join(work, "docs", "leak.md")
	if err := os.MkdirAll(filepath.Dir(clean), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clean, []byte("My own words about a vegetable plot and a plan to water it, with no long run of words from elsewhere."), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leak, []byte("Quote: "+guardText), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv(KeyEnv, "")
	var out, errb bytes.Buffer
	if code := run([]string{"guard", "build", "-book", book, "-out", data}, &out, &errb); code != 2 {
		t.Errorf("guard build with no key: exit %d, want 2", code)
	}
	if code := run([]string{"guard", "check", "-data", data, leak}, &out, &errb); code != 0 || !strings.Contains(out.String(), "::warning::") {
		t.Errorf("guard check with no key: exit %d, want 0 and a warning", code)
	}

	t.Setenv(KeyEnv, "test key")
	out.Reset()
	if code := run([]string{"guard", "build", "-book", book, "-out", data}, &out, &errb); code != 0 {
		t.Fatalf("guard build: exit %d: %s", code, errb.String())
	}
	if strings.Contains(out.String(), "test key") {
		t.Error("guard build prints the key")
	}
	out.Reset()
	if code := run([]string{"guard", "check", "-data", data, clean, filepath.Join(work, "gone.md"), data}, &out, &errb); code != 0 {
		t.Errorf("guard check of a clean file: exit %d: %s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"guard", "check", "-data", data, filepath.Join(work, "docs")}, &out, &errb); code != 1 || !strings.Contains(out.String(), "leak.md") {
		t.Errorf("guard check of a leak: exit %d, want 1: %s", code, out.String())
	}
	for _, args := range [][]string{{"guard"}, {"guard", "x"}, {"guard", "check"}} {
		if code := run(args, &out, &errb); code != 2 {
			t.Errorf("taocp %v: exit %d, want 2", args, code)
		}
	}
}
