package blueprint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// write writes files under a new content root and returns the root.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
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

func node(tag, ref, kind, extra string) string {
	return "tag: " + tag + "\nref: \"" + ref + "\"\nkind: " + kind + "\ntitle: Item " + ref + "\nvolume: 1\nsection: \"1.2.1\"\n" + extra
}

const lean = `{"commit": "abc1234", "toolchain": "leanprover/lean4:v4.36.0", "mathlib": "v4.36.0", "built": "2026-11-30", "decls": {
  "A.def": {"kind": "def", "axioms": []},
  "A.thm": {"kind": "theorem", "axioms": ["propext"]},
  "A.pf": {"kind": "theorem", "axioms": ["propext", "Quot.sound"]},
  "B.thm": {"kind": "theorem", "axioms": []},
  "B.pf": {"kind": "theorem", "axioms": ["sorryAx"]},
  "C.thm": {"kind": "theorem", "axioms": []},
  "C.pf": {"kind": "theorem", "axioms": ["Lean.ofReduceBool"]},
  "D.thm": {"kind": "theorem", "axioms": []},
  "D.pf": {"kind": "theorem", "axioms": []},
  "E.neg": {"kind": "theorem", "axioms": ["propext"]},
  "F.thm": {"kind": "theorem", "axioms": []}
}}`

func TestStatus(t *testing.T) {
	root := write(t, map[string]string{
		"blueprint/nodes/TA00000001.yaml": node("TA00000001", "1.2.1-1", "exercise", ""),
		"blueprint/nodes/TA00000002.yaml": node("TA00000002", "1.2.1-2", "exercise", "exkind: K2\naccepted: {exkind: K2, by: [a]}\n"),
		"blueprint/nodes/TA00000003.yaml": node("TA00000003", "Algorithm 1.2.1E", "definition", "lean:\n  problem: A.def\n"),
		"blueprint/nodes/TA00000004.yaml": node("TA00000004", "1.2.1-4", "exercise", "exkind: K3\naccepted: {exkind: K3, by: [a]}\nuses: [TA00000003]\nlean:\n  problem: A.thm\n  solution: A.pf\n"),
		"blueprint/nodes/TA00000005.yaml": node("TA00000005", "1.2.1-5", "exercise", "exkind: K3\naccepted: {exkind: K3, by: [a]}\nlean:\n  problem: B.thm\n  solution: B.pf\n"),
		"blueprint/nodes/TA00000006.yaml": node("TA00000006", "1.2.1-6", "exercise", "exkind: K5\naccepted: {exkind: K5, by: [a]}\nlean:\n  problem: C.thm\n  solution: C.pf\n"),
		"blueprint/nodes/TA00000007.yaml": node("TA00000007", "1.2.1-7", "exercise", "exkind: K3\naccepted: {exkind: K3, by: [a]}\nuses: [TA00000005]\nlean:\n  problem: D.thm\n  solution: D.pf\n"),
		"blueprint/nodes/TA00000008.yaml": node("TA00000008", "1.2.1-8", "exercise", "exkind: K3\naccepted: {exkind: K3, by: [a]}\nlean:\n  problem: F.thm\n  negation: E.neg\n"),
		"blueprint/nodes/TA00000009.yaml": node("TA00000009", "1.2.1-9", "exercise", "exkind: K9\naccepted: {exkind: K9, by: [a]}\nlean:\n  problem: F.thm\n"),
		"blueprint/nodes/TA0000000A.yaml": node("TA0000000A", "1.2.1-10", "exercise", "exkind: informal\naccepted: {exkind: informal, by: [a, b]}\n"),
		"blueprint/nodes/TA0000000B.yaml": node("TA0000000B", "1.2.1-11", "exercise", "exkind: K3\naccepted: {exkind: K3, by: [a]}\nlean:\n  problem: F.thm\n"),
		"blueprint/nodes/TA0000000C.yaml": node("TA0000000C", "1.2.1-12", "exercise", "exkind: K3\naccepted: {exkind: K3, by: [a]}\nlean:\n  problem: G.thm\n"),
		"records/lean.json":               lean,
	})
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if probs := p.Check(); len(probs) > 0 {
		t.Fatalf("Check: %v", probs)
	}
	want := map[string]string{
		"TA00000001": Unclassified,
		"TA00000002": Unstated,
		"TA00000003": Defined,
		"TA00000004": Proved,
		"TA00000005": Stated,
		"TA00000006": ProvedNative,
		"TA00000007": ProvedMod,
		"TA00000008": Refuted,
		"TA00000009": Open,
		"TA0000000A": Informal,
		"TA0000000B": Stated,
		"TA0000000C": Unstated,
	}
	for tag, s := range want {
		if n := p.Node(tag); n.Status != s {
			t.Errorf("%s: status %s (%s), want %s", tag, n.Status, n.Why, s)
		}
	}
	if got := p.Node("TA00000003").UsedBy; len(got) != 1 || got[0] != "TA00000004" {
		t.Errorf("used by of TA00000003: %v", got)
	}
	if p.ByRef("1.2.1-4").Tag != "TA00000004" {
		t.Error("ByRef does not find 1.2.1-4")
	}
}

func TestCheck(t *testing.T) {
	root := write(t, map[string]string{
		"blueprint/nodes/TA00000001.yaml": node("TA00000001", "1.2.1-1", "exercise", "uses: [TA00000002]\nrating: M91\n"),
		"blueprint/nodes/TA00000002.yaml": node("TA00000002", "1.2.1-2", "exercise", "uses: [TA00000001, TAZZZZZZZZ]\nrating_raw: \"2\\\\dagger\"\n"),
		"blueprint/nodes/TA00000003.yaml": node("TA00000003", "1.2.1-2", "lemmas", "exkind: K3\naccepted: {exkind: K3, by: [a]}\nsummary: One. Two. Three.\npages: \"12–13\"\n"),
		"blueprint/nodes/TAbad.yaml":      "tag: TAbad\nref: x\nkind: exercise\ntitle: t\nvolume: \"5\"\nsection: \"1.2.1\"\n",
	})
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(p.Check(), "\n")
	for _, want := range []string{
		"the rating \"M91\"",
		"TAZZZZZZZZ, which is not in the map",
		"needs the flag rating-check",
		"the reference 1.2.1-2 is also in",
		"the kind \"lemmas\"",
		"only an exercise has an exkind",
		"the summary has 3 sentences",
		"an en dash or an em dash",
		"the tag \"TAbad\"",
		"the volume \"5\"",
		"the uses have a cycle",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("Check does not say %q. It says:\n%s", want, all)
		}
	}
}

func TestUnknownField(t *testing.T) {
	root := write(t, map[string]string{
		"blueprint/nodes/TA00000001.yaml": node("TA00000001", "1.2.1-1", "exercise", "status: proved\n"),
	})
	if _, err := Load(root); err == nil {
		t.Fatal("Load accepts a node with a status field; the status is computed")
	}
}

func TestOrder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.2.9", "1.2.10", -1},
		{"1.2", "1.2.1", -1},
		{"1.2.11.1", "1.2.11", 1},
		{"MPR", "7.2", -1},
		{"7", "7.1", -1},
		{"V1-NE", "1.1", -1},
		{"5", "5", 0},
	} {
		if got := CompareSections(c.a, c.b); got != c.want {
			t.Errorf("CompareSections(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	text := &Node{Volume: "1", Section: "1.2.1", Kind: "algorithm", Number: 0, Ref: "Algorithm 1.2.1E"}
	ex := &Node{Volume: "1", Section: "1.2.1", Kind: "exercise", Number: 1, Ref: "1.2.1-1"}
	later := &Node{Volume: "1", Section: "1.2.2", Kind: "equation", Number: 1, Ref: "1.2.2-(1)"}
	if !Less(text, ex) || !Less(ex, later) || Less(later, text) {
		t.Error("Less does not keep the order of the book")
	}
}

func TestDecl(t *testing.T) {
	if !(Decl{Axioms: []string{"propext", "Classical.choice", "Quot.sound"}}).Clean() {
		t.Error("the standard axioms are not clean")
	}
	if (Decl{Axioms: []string{"propext", "Lean.ofReduceBool"}}).Clean() {
		t.Error("a native proof is clean")
	}
	if !(Decl{Axioms: []string{"propext", "Lean.trustCompiler"}}).Native() {
		t.Error("a proof with Lean.trustCompiler is not native")
	}
	if (Decl{Axioms: []string{"propext"}}).Native() {
		t.Error("a proof with the standard axioms only is native")
	}
	if !(Decl{Axioms: []string{"sorryAx"}}).Sorry() {
		t.Error("sorryAx is not a sorry")
	}
}

func TestCheckClassification(t *testing.T) {
	root := write(t, map[string]string{
		"blueprint/nodes/TA00000001.yaml": node("TA00000001", "1.2.1-1", "exercise", "proposal: {exkind: K3, reason: A value., by: classifier@1 m, date: 2026-11-30}\n"),
		"blueprint/nodes/TA00000002.yaml": node("TA00000002", "1.2.1-2", "exercise", "exkind: K3\n"),
		"blueprint/nodes/TA00000003.yaml": node("TA00000003", "1.2.1-3", "exercise", "exkind: informal\naccepted: {exkind: informal, by: [a]}\n"),
		"blueprint/nodes/TA00000004.yaml": node("TA00000004", "1.2.1-4", "exercise", "accepted: {exkind: K1, by: [a]}\n"),
		"blueprint/nodes/TA00000005.yaml": node("TA00000005", "1.2.1-5", "exercise", "proposal: {exkind: K10, reason: \"\", by: x, date: d}\n"),
		"blueprint/nodes/TA00000006.yaml": node("TA00000006", "1.2.1-6", "exercise", "accepted: {exkind: informal, by: [a]}\nproposal: {exkind: informal, reason: No formal content., by: x, date: d}\n"),
		"blueprint/nodes/TA00000007.yaml": node("TA00000007", "1.2.1-(1)", "equation", "proposal: {exkind: K1, reason: r, by: x, date: d}\n"),
	})
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	probs := p.Check()
	all := strings.Join(probs, "\n")
	for _, want := range []string{
		"TA00000002.yaml: the exkind K3 has no person who accepted it",
		"TA00000003.yaml: the exkind informal needs 2 people who accept it; it has 1",
		"TA00000004.yaml: the kind K1 is accepted, and the exkind is empty",
		"TA00000005.yaml: the proposal \"K10\" is not one of",
		"TA00000005.yaml: the proposal needs a reason",
		"TA00000007.yaml: only an exercise has a proposal",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("Check does not say %q. It says:\n%s", want, all)
		}
	}
	for _, s := range probs {
		if strings.Contains(s, "TA00000001.yaml") || strings.Contains(s, "TA00000006.yaml") {
			t.Errorf("a good node has a problem: %s", s)
		}
	}
	if n := p.Node("TA00000001"); n.Status != Unclassified {
		t.Errorf("a proposal is not a kind: the status is %s", n.Status)
	}
}

func TestCheckFidelity(t *testing.T) {
	n := &Node{Tag: "TA00000001", Ref: "1.2.1-1"}
	p := &Project{byTag: map[string]*Node{n.Tag: n}, byRef: map[string]*Node{n.Ref: n}, Fidelity: map[string]Fidelity{
		"1.2.1-1": {Ref: "1.2.1-1", Tag: "TA00000001", Checks: map[string]Check{"F1": {State: CheckPass}}},
		"1.2.1-9": {Ref: "1.2.1-9", Checks: map[string]Check{"F1": {State: "good"}}},
	}}
	got := strings.Join(p.Check(), "\n")
	for _, want := range []string{"the map has no node 1.2.1-9", `the state "good" of F1`} {
		if !strings.Contains(got, want) {
			t.Errorf("Check does not report %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "1.2.1-1") {
		t.Errorf("Check reports a good entry:\n%s", got)
	}
}
