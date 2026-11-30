package site

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func content(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"site/home.md":                    "---\ntitle: Home\nlead: The main page.\ndoors:\n  - title: The book\n    path: book/\n    text: The volumes.\n---\nThe text of the home page.\n",
		"site/book.md":                    "---\ntitle: The book\nlead: The volumes.\n---\nThe book page.\n",
		"site/map.md":                     "---\ntitle: The map\nlead: The nodes.\n---\nThe map page.\n",
		"site/trust.md":                   "---\ntitle: Trust\nlead: The checks.\n---\nThe trust page.\n",
		"site/about.md":                   "---\ntitle: About\nlead: Who runs it.\n---\nThe about page with $x^2$.\n",
		"blueprint/routes.yaml":           "routes:\n  - id: R1\n    title: Foundations\n    weight: 1.0\n    scope: The notation.\n    exit: S1\n",
		"blueprint/nodes/TA00000001.yaml": "tag: TA00000001\nref: Algorithm 1.2.1E\nkind: algorithm\ntitle: Algorithm 1.2.1E\nvolume: 1\nsection: \"1.2.1\"\nroute: R1\n",
		"blueprint/nodes/TA00000002.yaml": "tag: TA00000002\nref: \"1.2.1-1\"\nkind: exercise\ntitle: Exercise 1.2.1-1\nvolume: 1\nsection: \"1.2.1\"\nnumber: 1\nrating: \"10\"\nrecommended: true\nsummary: A sum of the first $n$ odd numbers.\nuses: [TA00000001]\nlean:\n  problem: TAOCP.S1_2_1.Ex1\n",
		"records/fidelity.json":           `{"lean": {"repository": "https://github.com/tamnd/taocp-lean", "commit": "0123456789abcdef"}, "nodes": {"1.2.1-1": {"ref": "1.2.1-1", "tag": "TA00000002", "kind": "K3", "lean": ["TAOCP.S1_2_1.Ex1.statement"], "checks": {"F1": {"state": "pass"}, "F2": {"state": "read"}, "F4": {"state": "fail"}}, "pass": false}}}`,
		"blueprint/nodes/TA00000003.yaml": "tag: TA00000003\nref: MPR-1\nkind: exercise\ntitle: Exercise MPR-1\nvolume: 4B\nsection: MPR\nnumber: 1\nrating_raw: HM2x\nflags: [rating-check]\nproposal: {exkind: K3, reason: It asks for a value., by: classifier@1 m, date: 2026-11-30}\n",
	}
	for _, name := range []string{"learn", "handbook", "code", "agent"} {
		files["site/"+name+".md"] = "---\ntitle: " + name + "\nlead: The page " + name + ".\n---\nText.\n"
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestBuild(t *testing.T) {
	out := filepath.Join(t.TempDir(), "public")
	res, err := Build(context.Background(), Options{Content: content(t), Out: out, Commit: "0123456789", Date: "2026-11-30"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages == 0 {
		t.Fatal("Build wrote no page")
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for name, want := range map[string]string{
		"index.html":                 "The text of the home page.",
		"book/index.html":            `href="/book/vol1/"`,
		"book/vol1/index.html":       `href="/book/1.2.1/"`,
		"book/vol4b/index.html":      `href="/book/mpr/"`,
		"book/1.2.1/index.html":      `href="/node/TA00000002/"`,
		"book/mpr/index.html":        "Mathematical Preliminaries Redux",
		"map/index.html":             "Foundations",
		"node/TA00000002/index.html": "TAOCP.S1_2_1.Ex1",
		"node/TA00000002/index.md":   "A sum of the first $n$ odd numbers.",
		"node/TA00000003/index.html": "K3 proposed, not accepted yet",
		"trust/index.html":           "Q10.",
		"trust/index.md":             "| [1.2.1-1](/node/TA00000002/) | K3 | pass | read | fail | no |",
		"api/fidelity.json":          `"commit": "0123456789abcdef"`,
		"about/index.html":           "<math",
		"404.html":                   "Page not found",
		"api/status.json":            `"TA00000002": "unstated"`,
		"llms.txt":                   "# taocp",
		"sitemap.xml":                "https://taocp.tamnd.com/node/TA00000001/",
	} {
		if got := read(name); !strings.Contains(got, want) {
			t.Errorf("%s does not have %q", name, want)
		}
	}
	if !strings.Contains(read("node/TA00000003/index.html"), "not read yet") {
		t.Error("a rating that is not read has no note")
	}
	if _, err := os.Stat(filepath.Join(out, "node", "TA00000001", "index.md")); err == nil {
		t.Error("a node with no summary has a Markdown copy")
	}
	if strings.Contains(read("node/TA00000002/index.html"), "mmp") {
		t.Error("a node page still names mmp")
	}
	r, err := Check(out)
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK() {
		t.Errorf("Check: %v", r.Problems)
	}
}

func TestBuildRefusesABadMap(t *testing.T) {
	root := content(t)
	bad := "tag: TA00000004\nref: \"1.2.1-2\"\nkind: exercise\ntitle: x\nvolume: 1\nsection: \"1.2.1\"\nuses: [TA99999999]\n"
	if err := os.WriteFile(filepath.Join(root, "blueprint", "nodes", "TA00000004.yaml"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), Options{Content: root, Out: filepath.Join(t.TempDir(), "public")}); err == nil || !strings.Contains(err.Error(), "run taocp check") {
		t.Fatalf("Build accepts a bad map: %v", err)
	}
}

func TestNumber(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1464: "1,464", 1234567: "1,234,567"} {
		if got := number(n); got != want {
			t.Errorf("number(%d) = %s, want %s", n, got, want)
		}
	}
}
