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
			`href="/ex/1.2.1/2/"`, `href="/book/1.2.1/"`, `href="/learn/1.2.1/"`, `href="/handbook/c1/s1_2_1-mathematical-induction/"`, "<math", "solution written",
			"K1, prove: show that a stated fact is true", "from the Lean problem file", "M (mathematical), recommended",
		},
		"ex/1.2.1/2/index.html": {"not stated yet", "Show a sum.", `href="/ex/1.2.1/1/"`, "M30", "K3, find a value", "from the written solution"},
		"book/1.2.1/index.html": {`href="/ex/1.2.1/2/"`, "Companion chapter", "2 with a written solution", "1 stated in Lean"},
		"index.html":            {"Exercises:", "1 are stated"},
		"handbook/index.html":   {"Volume C1. Basic concepts", "A companion to Chapter 1", "c1.pdf", "c1.epub", "v0.0.6", "No PDF or EPUB of this volume", "Mathematical induction"},
		"handbook/c1/s1_2_1-mathematical-induction/index.html": {"Draft", `href="/node/TA00000001/"`, "<math", "status: not stated yet"},
		"handbook/x1/index.html":                               {"2 of the 2 exercises of the map have a written solution", `href="/learn/1.2.1/"`},
		"learn/index.html":                                     {"The Volume 1 course", "Mathematical induction", `href="/learn/1.2.1/"`, "P0, Chapter 1. Start"},
		"learn/1.2.1/index.html":                               {`href="/ex/1.2.1/1/"`, `href="/handbook/c1/s1_2_1-mathematical-induction/"`},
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

// TestStudyPages checks the study path: the volumes that volume.yaml names, the chapters to read first, the study page of each section with the exercises from the lowest rating, the navigation between exercises, and the Solutions volume page.
func TestStudyPages(t *testing.T) {
	root := content(t)
	put(t, root, "records/lean.json", leanRecord)
	put(t, root, "blueprint/nodes/TA00000005.yaml", "tag: TA00000005\nref: \"1.2.1-2\"\nkind: exercise\ntitle: Exercise 1.2.1-2\nvolume: 1\nsection: \"1.2.1\"\nnumber: 2\nrating: M30\n")
	put(t, root, "blueprint/nodes/TA00000006.yaml", "tag: TA00000006\nref: \"1.2.1-3\"\nkind: exercise\ntitle: Exercise 1.2.1-3\nvolume: 1\nsection: \"1.2.1\"\nnumber: 3\nrating: \"00\"\n")
	put(t, root, "blueprint/nodes/TA00000007.yaml", "tag: TA00000007\nref: \"1.2.2-1\"\nkind: exercise\ntitle: Exercise 1.2.2-1\nvolume: 1\nsection: \"1.2.2\"\nnumber: 1\nrating: \"05\"\n")
	hb := handbookClone(t)
	// A chapter that names what to read first: a volume that is not written, a chapter of P2 and a chapter of C1.
	put(t, hb, "content/c1-basic-concepts/s1_2_2-numbers/intro.md", "# Numbers, powers and logarithms\n\nText.\n")
	put(t, hb, "content/c1-basic-concepts/s1_2_2-numbers/01-numbers.md", "---\ntitle: Numbers\nrequires: [P1, P2.6, C1.1.2.1]\nstatus: checked\n---\n## Numbers\n\nText.\n")
	// A new volume that the code does not know: it shows because it has a volume.yaml.
	put(t, hb, "content/p2-concrete/volume.yaml", "number: P2\ntitle: Concrete mathematics\nsubtitle: Sums and binomials.\nlevel: prereq\nrequires: [P1]\n")
	put(t, hb, "content/p2-concrete/06-binomial-coefficients/intro.md", "# Binomial coefficients\n\nText.\n")
	put(t, hb, "content/p2-concrete/06-binomial-coefficients/01-definition.md", "---\nstatus: drafted\n---\n## Definition\n\nText.\n")
	// A folder with no volume.yaml is a volume that is not started.
	put(t, hb, "content/p7-machines/01-mix/intro.md", "# MIX\n\nText.\n")
	// The guide to the exercises of a section, and a solution with no exercise in the map.
	put(t, hb, "content/x1-solutions-vol1/s1_2_1/intro.md", "# Section 1.2.1: solutions\n\nStart with Exercise 3, then do Exercise 1.\n")
	put(t, hb, "content/x1-solutions-vol1/s1_2_1/99.md", "---\nref: 1.2.1-99\nstatus: drafted\n---\n### Solution\n\nNone.\n")
	put(t, hb, "content/x1-solutions-vol1/s1_2_1/2.md", "---\nref: 1.2.1-2\nstatus: checked\nexkind: K1\n---\n### Solution\n\nIt is 4.\n")
	out := filepath.Join(t.TempDir(), "public")
	if _, err := Build(context.Background(), Options{Content: root, Out: out, Handbook: hb}); err != nil {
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
		"learn/index.html": {`href="/learn/1.2.1/"`, `href="/learn/1.2.2/"`, `id="vol1"`, "Reading paths", "Sorting and searching", `href="/handbook/p2/"`,
			"P2, Chapter 6. Binomial coefficients", "This volume is not written yet."},
		"learn/1.2.1/index.html": {"Section 1.2.1. Mathematical induction", "Start with Exercise 3, then do Exercise 1.", "3 exercises: 2 with a written solution",
			`<span class="mark yes" title="a solution is written">written</span> <span class="sub">checked</span>`, `rel="next" href="/learn/1.2.2/"`, "K1"},
		"learn/1.2.2/index.html": {"Read first", "P1. Proof, induction and invariants <span class=\"sub\">not written yet</span>",
			`<a href="/handbook/p2/06-binomial-coefficients/">P2, Chapter 6. Binomial coefficients</a> <span class="sub">draft</span>`,
			`<a href="/handbook/c1/s1_2_1-mathematical-induction/">C1, Section 1.2.1. Mathematical induction</a>`, `rel="prev" href="/learn/1.2.1/"`},
		"ex/1.2.1/3/index.html":                 {`rel="next" href="/ex/1.2.2/1/"`, `rel="prev" href="/ex/1.2.1/2/"`, `href="/learn/1.2.1/"`, "Back to Section 1.2.1"},
		"ex/1.2.2/1/index.html":                 {`rel="prev" href="/ex/1.2.1/3/"`, "Numbers, powers and logarithms"},
		"handbook/x1/index.html":                {`href="/learn/1.2.1/"`, "<td>3</td><td>2</td><td>1</td>", "Solution files with no exercise in the map yet: 1", "s1_2_1/99.md"},
		"handbook/c1/s1_2_2-numbers/index.html": {"Read first", `href="/learn/1.2.2/"`},
		"handbook/p2/index.html":                {"Volume P2. Concrete mathematics", "Binomial coefficients"},
		"book/1.2.1/index.html":                 {`href="/learn/1.2.1/"`, "1 of them checked"},
		"learn/paths/index.html":                {`href="/learn/paths/volume-1-course/"`, `href="/learn/paths/lean-contributor/"`},
		"learn/paths/volume-1-course/index.html": {"For a one-semester course.", `<a href="/handbook/p2/06-binomial-coefficients/">P2, Chapter 6. Binomial coefficients</a>`,
			`<a href="/handbook/c1/s1_2_1-mathematical-induction/">C1, Section 1.2.1. Mathematical induction</a>`, "P7. Machines and programs", "This volume is not written yet."},
	} {
		got := read(name)
		for _, w := range wants {
			if !strings.Contains(got, w) {
				t.Errorf("%s does not have %q", name, w)
			}
		}
	}
	page := read("learn/1.2.1/index.html")
	if a, b, c := strings.Index(page, `"/ex/1.2.1/3/"`), strings.Index(page, `"/ex/1.2.1/1/"`), strings.Index(page, `"/ex/1.2.1/2/"`); a < 0 || a > b || b > c {
		t.Errorf("the study page does not list the exercises from the lowest rating: %d %d %d", a, b, c)
	}
	if _, err := os.Stat(filepath.Join(out, "handbook", "p7")); err == nil {
		t.Error("a folder with no volume.yaml has a page")
	}
	if r, err := Check(out); err != nil || !r.OK() {
		t.Errorf("Check: %v %v", err, r)
	}
}

func TestPrereq(t *testing.T) {
	h, err := loadHandbook(handbookClone(t), "")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]Prereq{
		"P0":       {ID: "P0", Text: "P0. Guide", URL: "/handbook/p0/"},
		"P0.1":     {ID: "P0.1", Text: "P0, Chapter 1. Start", URL: "/handbook/p0/01-start/"},
		"C1.1.2.1": {ID: "C1.1.2.1", Text: "C1, Section 1.2.1. Mathematical induction", URL: "/handbook/c1/s1_2_1-mathematical-induction/", Draft: true},
		"P5":       {ID: "P5", Text: "P5. Asymptotics"},
		"P5.3":     {ID: "P5.3", Text: "P5.3, in P5. Asymptotics"},
		"C1.9.9":   {ID: "C1.9.9", Text: "C1.9.9, in C1. Basic concepts", URL: ""},
	} {
		if got := h.Prereq(id); got != want {
			t.Errorf("Prereq(%s) = %+v, want %+v", id, got, want)
		}
	}
}
