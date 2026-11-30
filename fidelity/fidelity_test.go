package fidelity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tamnd/taocp-agent/blueprint"
	"go.yaml.in/yaml/v3"
)

func record() *blueprint.LeanRecord {
	clean := blueprint.Decl{Kind: "theorem", Axioms: []string{"propext"}}
	return &blueprint.LeanRecord{Commit: "abc", Decls: map[string]blueprint.Decl{
		"TAOCP.S1_2_1.Ex2.statement":       clean,
		"TAOCP.S1_2_1.Ex2.answer":          {Kind: "def", File: "TAOCP/Problems/S1_2_1/Ex2.lean"},
		"TAOCP.S1_2_1.Ex8.a.statement":     clean,
		"TAOCP.S1_2_1.Ex8.b.statement":     clean,
		"TAOCP.S1_2_1.Ex8.a.helper":        clean,
		"TAOCP.S1_2_1.Ex9.statement":       {Kind: "def", Axioms: []string{"sorryAx"}},
		"TAOCP.S1_2_1.Ex11.statement":      clean,
		"TAOCP.S1_2_1.Ex11.answer":         {Kind: "def", File: "TAOCP/Problems/S1_2_1/Ex11.lean"},
		"TAOCP.Fidelity.S1_2_1.ex2_f1":     clean,
		"TAOCP.Fidelity.S1_2_1.ex2_f2":     clean,
		"TAOCP.Fidelity.S1_2_1.ex8a_f2":    clean,
		"TAOCP.Fidelity.S1_2_1.ex11_f2":    {Kind: "theorem", Axioms: []string{"sorryAx"}},
		"TAOCP.Fidelity.S1_2_1.ex9_bridge": clean,
	}}
}

func TestNamespace(t *testing.T) {
	for ref, want := range map[string]string{"1.2.6-42": "TAOCP.S1_2_6.Ex42", "1.2.1-1": "TAOCP.S1_2_1.Ex1", "7.2.2.1-100": "TAOCP.S7_2_2_1.Ex100"} {
		if got, err := Namespace(ref); err != nil || got != want {
			t.Errorf("Namespace(%q) = %q, %v; want %q", ref, got, err, want)
		}
	}
	for _, ref := range []string{"MPR-1", "1.2.1-thm-induction", "Algorithm 1.1E"} {
		if _, err := Namespace(ref); err == nil {
			t.Errorf("Namespace(%q) has no error", ref)
		}
	}
}

func TestRun(t *testing.T) {
	rec := record()
	f4 := &F4{Summary: "f4: 2 answers read, 1 problems", Problems: map[string][]string{"TAOCP/Problems/S1_2_1/Ex11.lean": {"the answer has `∑`"}}}
	state := func(f blueprint.Fidelity) string {
		var s []string
		for _, id := range []string{"F1", "F2", "F4", "F7"} {
			s = append(s, id+"="+f.Checks[id].State)
		}
		return strings.Join(s, " ")
	}
	for _, tc := range []struct {
		item Item
		want string
		lean int
	}{
		{Item{ID: "1.2.1-2", Kind: "K3", Checks: map[string]string{"F1": "ex2_f1, a = 1.", "F2": "ex2_f2", "F4": "the set {1}."}}, "F1=pass F2=pass F4=pass F7=n/a", 1},
		{Item{ID: "1.2.1-8", Kind: "K1", Checks: map[string]string{"F1": "every n is allowed.", "F2": "ex8a_f2 and ex8b_f2.", "F4": "n/a"}}, "F1=read F2=fail F4=n/a F7=n/a", 2},
		{Item{ID: "1.2.1-9", Kind: "K1", Checks: map[string]string{"F1": "n/a", "F2": "n/a, real numbers.", "F7": "ex9_bridge"}}, "F1=fail F2=n/a F4=n/a F7=pass", 1},
		{Item{ID: "1.2.1-11", Kind: "K3", Checks: map[string]string{"F1": "n/a", "F2": "ex11_f2, n from 0 to 8.", "F4": "closed form."}}, "F1=pass F2=fail F4=fail F7=n/a", 1},
		{Item{ID: "1.2.1-12", Kind: "K4", Checks: map[string]string{"F1": "n/a"}}, "F1=fail F2=not run F4=fail F7=n/a", 0},
	} {
		f, err := Run(tc.item, rec, f4)
		if err != nil {
			t.Fatal(err)
		}
		if got := state(f); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.item.ID, got, tc.want)
		}
		if len(f.Lean) != tc.lean {
			t.Errorf("%s: statements %v, want %d", tc.item.ID, f.Lean, tc.lean)
		}
		if f.Pass || f.Checks["F3"].State != blueprint.CheckNotRun || f.Checks["F6"].State != blueprint.CheckNotRun {
			t.Errorf("%s: F3 and F6 must be not run, and the statement not faithful: %+v", tc.item.ID, f)
		}
	}
	f, _ := Run(Item{ID: "1.2.1-8", Kind: "K1", Checks: map[string]string{"F2": "ex8a_f2 and ex8b_f2."}}, rec, f4)
	if !strings.Contains(f.Checks["F2"].Note, "TAOCP.Fidelity.S1_2_1.ex8b_f2") {
		t.Errorf("the note of a missing check does not name it: %q", f.Checks["F2"].Note)
	}
}

func TestPassed(t *testing.T) {
	f := blueprint.Fidelity{Checks: map[string]blueprint.Check{}}
	for _, id := range []string{"F1", "F2", "F3", "F5", "F6"} {
		f.Checks[id] = blueprint.Check{State: blueprint.CheckPass}
	}
	f.Checks["F4"] = blueprint.Check{State: blueprint.CheckNA}
	if !f.Passed() {
		t.Error("F1 to F5 pass or n/a and F6 signed: not faithful")
	}
	f.Checks["F2"] = blueprint.Check{State: blueprint.CheckRead}
	if f.Passed() {
		t.Error("a check that a person has not accepted makes the statement faithful")
	}
}

func TestReadItem(t *testing.T) {
	var file File
	src := "section: \"1.2\"\nskipped:\n  - id: \"1.2.1-14\"\n    reason: Rated 50.\nitems:\n  - id: \"1.2.1-2\"\n    kind: K3\n    name: TAOCP.S1_2_1.Ex2.statement\n    F1: ex2_f1\n    F7: x\n"
	if err := yaml.Unmarshal([]byte(src), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Items) != 1 || file.Items[0].Checks["F1"] != "ex2_f1" || file.Items[0].Checks["F7"] != "x" || len(file.Skipped) != 1 {
		t.Fatalf("read %+v", file)
	}
	if err := yaml.Unmarshal([]byte("items:\n  - id: x\n    F9: y\n"), &file); err == nil {
		t.Error("an unknown field has no error")
	}
}

func TestRunF4(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o750); err != nil {
		t.Fatal(err)
	}
	script := "import sys\nprint('TAOCP/Problems/S1_2_1/Ex11.lean:3: the answer has `∑`; write a closed form')\nprint('f4: 2 answers read, 1 problems')\nsys.exit(1)\n"
	if err := os.WriteFile(filepath.Join(root, "scripts", "f4.py"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := RunF4(root, "python3")
	if err != nil {
		t.Skipf("no python3: %v", err)
	}
	if r.Summary != "f4: 2 answers read, 1 problems" || len(r.Problems["TAOCP/Problems/S1_2_1/Ex11.lean"]) != 1 {
		t.Errorf("RunF4 = %+v", r)
	}
}
