package site

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const leanRecord = `{"repository": "https://github.com/tamnd/taocp-lean", "commit": "0123456789abcdef", "toolchain": "4.36.0", "decls": {
  "TAOCP.S1_2_1.Ex1.statement": {"kind": "def", "file": "TAOCP/Problems/S1_2_1/Ex1.lean", "line": 18, "axioms": []},
  "TAOCP.S1_2_1.Ex1.solved": {"kind": "theorem", "file": "TAOCP/Solutions/S1_2_1/Ex1.lean", "line": 13, "axioms": ["propext"]}
}}`

const solution = "---\nref: 1.2.1-1\nstatus: drafted\nmarkers: [M, ▶]\nexkind: K3\nhints: 2\n---\n## Exercise 1.2.1-1\n\n### The task\n\nAdd the first $n$ odd numbers.\n\n### Hints\n\n1. Draw the squares.\n2. Use induction.\n\n### Solution\n\nThe sum is $n^2$ by induction.\n\n### Check\n\nTake $n=3$.\n\n### Lean\n\nCopied.\n\n### Remarks\n\nNone.\n"

// handbookClone makes a small clone of the handbook, with one companion chapter and one solution.
func handbookClone(t *testing.T) string {
	root := t.TempDir()
	put(t, root, "content/c1-basic-concepts/volume.yaml", "number: C1\ntitle: Basic concepts\nsubtitle: A companion to Chapter 1\nlevel: core\nrequires: [P0]\n")
	put(t, root, "content/c1-basic-concepts/s1_2_1-mathematical-induction/intro.md", "# Mathematical induction\n\nA short chapter.\n")
	put(t, root, "content/c1-basic-concepts/s1_2_1-mathematical-induction/01-induction.md", "---\ntitle: Induction\nstatus: drafted\n---\n## Induction\n\nSee $x^2$.\n\nNode: TA00000001 · Lean: not yet stated\n")
	put(t, root, "content/p0-guide/volume.yaml", "number: P0\ntitle: Guide\nsubtitle: How to read\nlevel: guide\nrequires: []\n")
	put(t, root, "content/p0-guide/01-start/intro.md", "# Start\n\nText.\n")
	put(t, root, "content/x1-solutions-vol1/volume.yaml", "number: X1\ntitle: Solutions to Volume 1\nsubtitle: Hints and solutions\nlevel: core\nrequires: [C1]\n")
	put(t, root, "content/x1-solutions-vol1/s1_2_1/1.md", solution)
	put(t, root, "content/x1-solutions-vol1/s1_2_1/2.md", "---\nref: 1.2.1-2\nstatus: drafted\nexkind: K3\n---\n### Solution\n\nIt is 4.\n")
	return root
}

// leanClone makes a small clone of taocp-lean with the problem file of 1.2.1-1.
func leanClone(t *testing.T) string {
	root := t.TempDir()
	put(t, root, "TAOCP/Problems/S1_2_1/Ex1.lean", "/-!\n# Exercise 1.2.1-1 [10]\n\nAdd.\n\nKind: K1.\n-/\n")
	return root
}

func releaseJSON(t *testing.T) string {
	dir := t.TempDir()
	put(t, dir, "release.json", `{"tagName": "v0.0.6", "url": "https://example.org/r", "publishedAt": "2026-12-01T05:13:26Z", "assets": [
	  {"name": "taocp-handbook-c1-basic-concepts-0.0.6.pdf", "url": "https://example.org/c1.pdf", "size": 1579161},
	  {"name": "taocp-handbook-c1-basic-concepts-0.0.6.epub", "url": "https://example.org/c1.epub", "size": 664571},
	  {"name": "SHA256SUMS", "url": "https://example.org/sums", "size": 600}]}`)
	return filepath.Join(dir, "release.json")
}

func TestExercisePages(t *testing.T) {
	root := content(t)
	put(t, root, "records/lean.json", leanRecord)
	put(t, root, "blueprint/nodes/TA00000002.yaml", "tag: TA00000002\nref: \"1.2.1-1\"\nkind: exercise\ntitle: Exercise 1.2.1-1\nvolume: 1\nsection: \"1.2.1\"\nnumber: 1\nrating: \"10\"\nuses: [TA00000001]\n")
	put(t, root, "blueprint/nodes/TA00000005.yaml", "tag: TA00000005\nref: \"1.2.1-2\"\nkind: exercise\ntitle: Exercise 1.2.1-2\nvolume: 1\nsection: \"1.2.1\"\nnumber: 2\nrating: M30\nsummary: Show a sum.\n")
	out := filepath.Join(t.TempDir(), "public")
	if _, err := Build(context.Background(), Options{Content: root, Out: out, Handbook: handbookClone(t), Releases: releaseJSON(t), Lean: leanClone(t)}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for name, wants := range map[string][]string{
		"api/status.json": {`"TA00000002": "proved"`, `"TA00000005": "unclassified"`},
		"ex/1.2.1/1/index.html": {
			"Exercise 1.2.1-1", "proved", "<details class=\"hint\"><summary>Hint 1</summary>", "Hint 2", "<details class=\"solution\">",
			"The sum is", "Take", "Remarks", "TAOCP/Problems/S1_2_1/Ex1.lean#L18", "TAOCP/Solutions/S1_2_1/Ex1.lean#L13",
			`href="/ex/1.2.1/2/"`, `href="/book/1.2.1/"`, `href="/handbook/c1/s1_2_1-mathematical-induction/"`, "<math", "solution written",
			"K1, prove: show that a stated fact is true", "from the Lean problem file", "M (mathematical), recommended",
		},
		"ex/1.2.1/2/index.html": {"not stated yet", "Show a sum.", `href="/ex/1.2.1/1/"`, "M30", "K3, find a value", "from the written solution"},
		"book/1.2.1/index.html": {`href="/ex/1.2.1/2/"`, "Companion chapter", "2 with a written solution", "1 stated in Lean"},
		"index.html":            {"Exercises:", "1 are stated"},
		"handbook/index.html":   {"Volume C1. Basic concepts", "A companion to Chapter 1", "c1.pdf", "c1.epub", "v0.0.6", "No PDF or EPUB of this volume", "Mathematical induction"},
		"handbook/c1/s1_2_1-mathematical-induction/index.html": {"Draft", `href="/node/TA00000001/"`, "<math", "status: not stated yet"},
		"handbook/x1/index.html":                               {"2 solutions are written", `href="/book/1.2.1/"`},
		"learn/index.html":                                     {"The study path", "Mathematical induction", `href="/ex/1.2.1/1/"`, "Guide"},
	} {
		got := read(name)
		for _, w := range wants {
			if !strings.Contains(got, w) {
				t.Errorf("%s does not have %q", name, w)
			}
		}
	}
	if r, err := Check(out); err != nil || !r.OK() {
		t.Errorf("Check: %v %v", err, r)
	}
}

// TestCheckFindsActiveHTML checks that a script or an event handler that comes from the content fails the check.
func TestCheckFindsActiveHTML(t *testing.T) {
	root := content(t)
	hb := handbookClone(t)
	put(t, hb, "content/x1-solutions-vol1/s1_2_1/1.md", solution+"\n<img src=x onerror=\"alert(1)\">\n\n<script>alert(2)</script>\n")
	out := filepath.Join(t.TempDir(), "public")
	if _, err := Build(context.Background(), Options{Content: root, Out: out, Handbook: hb}); err != nil {
		t.Fatal(err)
	}
	r, err := Check(out)
	if err != nil {
		t.Fatal(err)
	}
	var script, handler bool
	for _, p := range r.Problems {
		script = script || strings.Contains(p, "script tag")
		handler = handler || strings.Contains(p, "active HTML")
	}
	if !script || !handler {
		t.Errorf("the check misses the active HTML: %v", r.Problems)
	}
}

func TestNoHandbook(t *testing.T) {
	out := filepath.Join(t.TempDir(), "public")
	if _, err := Build(context.Background(), Options{Content: content(t), Out: out}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"handbook/index.html", "learn/index.html", "ex/1.2.1/1/index.html"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseSolution(t *testing.T) {
	_, body := splitFront(solution)
	_ = body
	w := parseSolution(solution)
	if len(w.Hints) != 2 || w.Hints[1] != "Use induction." || w.Task == "" || w.Solution == "" || w.Check == "" || w.Remarks != "None." {
		t.Errorf("parseSolution: %+v", w)
	}
	if h := splitHints("First paragraph.\n\nSecond one."); len(h) != 2 {
		t.Errorf("hints by paragraph: %v", h)
	}
}
