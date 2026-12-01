package blueprint

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func writeFile(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exercise(tag string, n int) string {
	return "tag: " + tag + "\nref: \"1.2.6-" + itoa(n) + "\"\nkind: exercise\ntitle: Exercise\nvolume: 1\nsection: \"1.2.6\"\nnumber: " + itoa(n) + "\nrating: \"10\"\nuses: [TA00000099]\n"
}

func itoa(n int) string { return strconv.Itoa(n) }

// TestStatusFromLeanNames checks that the exercises and the equations get their status from the layout of taocp-lean, with no lean field in the node.
func TestStatusFromLeanNames(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "blueprint/nodes/TA00000001.yaml", exercise("TA00000001", 1)) // proved
	writeFile(t, root, "blueprint/nodes/TA00000002.yaml", exercise("TA00000002", 2)) // stated
	writeFile(t, root, "blueprint/nodes/TA00000003.yaml", exercise("TA00000003", 3)) // sorry in the proof
	writeFile(t, root, "blueprint/nodes/TA00000004.yaml", exercise("TA00000004", 4)) // nothing in Lean
	writeFile(t, root, "blueprint/nodes/TA00000005.yaml", "tag: TA00000005\nref: 1.2.6-(3)\nkind: equation\ntitle: Equation\nvolume: 1\nsection: \"1.2.6\"\nnumber: 3\n")
	writeFile(t, root, "blueprint/nodes/TA00000099.yaml", "tag: TA00000099\nref: 1.2.6-(99)\nkind: equation\ntitle: Equation\nvolume: 1\nsection: \"1.2.6\"\nnumber: 99\n")
	std := `["propext", "Quot.sound"]`
	writeFile(t, root, "records/lean.json", `{"repository": "r", "commit": "c", "toolchain": "t", "decls": {
	  "TAOCP.S1_2_6.Ex1.statement": {"kind": "def", "file": "TAOCP/Problems/S1_2_6/Ex1.lean", "line": 3, "axioms": [], "type": "Prop"},
	  "TAOCP.S1_2_6.Ex1.solved": {"kind": "theorem", "file": "TAOCP/Solutions/S1_2_6/Ex1.lean", "line": 3, "axioms": `+std+`},
	  "TAOCP.S1_2_6.Ex2.statement": {"kind": "def", "file": "TAOCP/Problems/S1_2_6/Ex2.lean", "line": 3, "axioms": []},
	  "TAOCP.S1_2_6.Ex3.statement": {"kind": "def", "file": "TAOCP/Problems/S1_2_6/Ex3.lean", "line": 3, "axioms": []},
	  "TAOCP.S1_2_6.Ex3.solved": {"kind": "theorem", "file": "TAOCP/Solutions/S1_2_6/Ex3.lean", "line": 3, "axioms": ["sorryAx"]},
	  "TAOCP.S1_2_6.eq3": {"kind": "theorem", "file": "TAOCP/V1/S1_2_6.lean", "line": 9, "axioms": `+std+`}
	}}`)
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for tag, want := range map[string]string{
		"TA00000001": Proved, // its exercise uses a node that is not proved, and it is still proved
		"TA00000002": Stated,
		"TA00000003": Stated,
		"TA00000004": Unclassified,
		"TA00000005": Proved,
	} {
		if got := p.Node(tag).Status; got != want {
			t.Errorf("%s: status %s, want %s", tag, got, want)
		}
	}
	if got := p.Node("TA00000001").Lean.Solution; got != "TAOCP.S1_2_6.Ex1.solved" {
		t.Errorf("the solution is %q", got)
	}
}

func TestLeanNamesAreNotOverwritten(t *testing.T) {
	n := &Node{Kind: "exercise", Section: "1.2.6", Number: 5, Lean: Lean{Problem: "TAOCP.Mine"}}
	p := &Project{Nodes: []*Node{n}, Lean: &LeanRecord{Decls: map[string]Decl{"TAOCP.S1_2_6.Ex5.statement": {}}}}
	p.nameLean()
	if n.Lean.Problem != "TAOCP.Mine" {
		t.Errorf("the name was changed to %q", n.Lean.Problem)
	}
	if got := ExerciseLean(&Node{Kind: "exercise", Section: "MPR", Number: 1}); got != (Lean{}) {
		t.Errorf("MPR has Lean names %v", got)
	}
}

// TestStatusOfParts checks an exercise that Lean states part by part, with no statement of the whole exercise.
func TestStatusOfParts(t *testing.T) {
	std := []string{"propext", "Quot.sound"}
	decls := map[string]Decl{
		"TAOCP.S1_2_6.Ex10.a.statement": {}, "TAOCP.S1_2_6.Ex10.a.solved": {Axioms: std},
		"TAOCP.S1_2_6.Ex10.b.statement": {}, "TAOCP.S1_2_6.Ex10.b.solved": {Axioms: std},
		"TAOCP.S1_2_6.Ex11.a.statement": {}, "TAOCP.S1_2_6.Ex11.a.solved": {Axioms: std},
		"TAOCP.S1_2_6.Ex11.b.statement": {}, "TAOCP.S1_2_6.Ex11.b.solved": {Axioms: []string{"sorryAx"}},
		"TAOCP.S1_2_6.Ex12.a.statement": {},
	}
	ex := func(n int) *Node {
		return &Node{Tag: "TA0000000" + itoa(n-9), Kind: "exercise", Section: "1.2.6", Number: n}
	}
	p := &Project{Nodes: []*Node{ex(10), ex(11), ex(12)}, Lean: &LeanRecord{Decls: decls}, byTag: map[string]*Node{}}
	p.nameLean()
	for i, want := range []string{Proved, Stated, Stated} {
		n := p.Nodes[i]
		if got, why := p.own(n); got != want {
			t.Errorf("exercise %d: status %s (%s), want %s", n.Number, got, why, want)
		}
	}
	if got := len(p.Nodes[0].Parts); got != 2 {
		t.Errorf("exercise 10 has %d parts, want 2", got)
	}
}
