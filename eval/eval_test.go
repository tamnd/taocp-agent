package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const problem = `/-! # Exercise 1.2.1-3 [18]
A docstring. -/

namespace TAOCP.S1_2_1.Ex3

/-- The value. -/
def answer (n : ℕ) : ℚ := 1 - 1 / n

def statement : Prop :=
  ∀ n : ℕ, 1 ≤ n → ∑ k ∈ Finset.Ico 1 n, (1 : ℚ) / (k * (k + 1)) = answer n

end TAOCP.S1_2_1.Ex3
`

const checks = `namespace TAOCP.Fidelity.S1_2_1
open TAOCP.S1_2_1

def ex3_brute (n : ℕ) : ℚ := Ex3.answer n

theorem ex3_f1 : ∃ n : ℕ, 1 ≤ n := ⟨1, le_rfl⟩

theorem ex3_f2 : ∀ n ∈ Finset.Icc (1 : ℕ) 8,
    ex3_brute n = Ex3.answer n := by
  decide

end TAOCP.Fidelity.S1_2_1
`

func TestBlocks(t *testing.T) {
	b := Blocks(problem)
	if len(b) != 2 || b[0] != "def answer (n : ℕ) : ℚ := 1 - 1 / n" || !strings.HasPrefix(b[1], "def statement : Prop := ∀ n : ℕ, 1 ≤ n → ∑") {
		t.Fatalf("Blocks = %q", b)
	}
	other := strings.Replace(problem, "A docstring.", "Another docstring.", 1)
	other = strings.Replace(other, "  ∀ n", "      ∀ n", 1)
	if StatementHash(other) != StatementHash(problem) {
		t.Error("a change of a docstring or of the spaces changes the hash")
	}
	if StatementHash(strings.Replace(problem, "1 - 1 / n", "1 - 1 / (n + 1)", 1)) == StatementHash(problem) {
		t.Error("a change of the answer does not change the hash")
	}
}

func TestSets(t *testing.T) {
	s, err := LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Items) < 20 {
		t.Errorf("E-state has %d entries", len(s.Items))
	}
	f, err := LoadFidelity()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Items) < 12 {
		t.Errorf("E-fidelity has %d entries", len(f.Items))
	}
}

func lean(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range map[string]string{
		"TAOCP/Problems/S1_2_1/Ex3.lean": problem,
		"TAOCP/Fidelity/S1_2_1.lean":     checks,
		"scripts/f4.py":                  "import pathlib, sys\nbad = 0\nfor p in sorted(pathlib.Path('TAOCP/Problems').rglob('*.lean')):\n    if '∑' in p.read_text().split('def statement')[0]:\n        print(f'{p}:1: the answer has `∑`'); bad += 1\nprint(f'f4: 1 answers read, {bad} problems')\nsys.exit(1 if bad else 0)\n",
	} {
		if err := write(filepath.Join(root, filepath.FromSlash(name)), text); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRunFidelity(t *testing.T) {
	root := lean(t)
	set := &FidelitySet{Items: []Mutant{
		{ID: "A", Ref: "1.2.1-3", Class: "off-by-one", Decl: "answer", From: "1 - 1 / n", To: "1 - 1 / (n + 1)", Expect: "F2", Why: "x"},
		{ID: "B", Ref: "1.2.1-3", Class: "leaked-answer", Decl: "answer", From: "def answer (n : ℕ) : ℚ := 1 - 1 / n", To: "def answer (n : ℕ) : ℚ := ∑ k ∈ Finset.range n, 0", Expect: "F4", Why: "x"},
		{ID: "C", Ref: "1.2.1-3", Class: "vacuous-hypothesis", Decl: "statement", From: "1 ≤ n →", To: "1 ≤ n → n < 1 →", Expect: "F1", Why: "x"},
		{ID: "D", Ref: "1.2.1-3", Class: "too-strong-hypothesis", Decl: "statement", From: "1 ≤ n →", To: "2 ≤ n →", Expect: "F5", Why: "x"},
	}}
	out := filepath.Join(t.TempDir(), "out")
	res, err := RunFidelity(set, root, "python3", out, t.TempDir())
	if err != nil {
		t.Skipf("no python3 or a bad tree: %v", err)
	}
	want := map[string]string{"A": NeedBuild, "B": Caught, "C": Missed, "D": "not run"}
	for _, r := range res {
		if r.Verdict != want[r.ID] {
			t.Errorf("%s: %s (%s), want %s", r.ID, r.Verdict, r.Note, want[r.ID])
		}
	}
	if got := strings.Join(res[0].Readers, ","); got != "TAOCP.Fidelity.S1_2_1.ex3_f2" {
		t.Errorf("readers of the answer: %q; a helper def must not count", got)
	}
	data, err := os.ReadFile(filepath.Join(out, "A", "TAOCP", "Problems", "S1_2_1", "Ex3.lean"))
	if err != nil || !strings.Contains(string(data), "1 - 1 / (n + 1)") {
		t.Errorf("the changed file is not written: %v", err)
	}
	set.Items[0].From = "not in the file"
	if _, err := RunFidelity(set, root, "python3", "", t.TempDir()); err == nil {
		t.Error("a mutant that does not apply has no error")
	}
}

func TestCheckState(t *testing.T) {
	root := lean(t)
	cand := t.TempDir()
	file := "TAOCP/Problems/S1_2_1/Ex3.lean"
	if err := write(filepath.Join(cand, filepath.FromSlash(file)), strings.Replace(problem, "1 - 1 / n", "1 - n⁻¹", 1)); err != nil {
		t.Fatal(err)
	}
	set := &StateSet{Items: []State{
		{Ref: "1.2.1-3", File: file, Hash: StatementHash(problem)},
		{Ref: "1.2.1-4", File: "TAOCP/Problems/S1_2_1/Ex4.lean", Hash: strings.Repeat("0", 64)},
	}}
	res, err := CheckState(set, root, cand)
	if err != nil {
		t.Fatal(err)
	}
	if !res[0].Same || res[0].Candidate != "differs" || !strings.Contains(res[0].Difference, "n⁻¹") {
		t.Errorf("entry 1: %+v", res[0])
	}
	if res[1].Found || res[1].Candidate != "missing" {
		t.Errorf("entry 2: %+v", res[1])
	}
}
