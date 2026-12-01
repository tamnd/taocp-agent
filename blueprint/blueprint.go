// Package blueprint reads the map of the taocp project: the nodes, the routes, the milestones and the record of the Lean build.
//
// The map is a directed graph with no cycle. A node is an item of the book (a definition, a theorem, an algorithm, a program, a numbered equation or an exercise) or a lemma that the project adds. An edge goes from a node to a node that it uses. The status of a node is computed from the record of the Lean build of taocp-lean and from records/fidelity.json. It is never written by hand (spec 08.3).
package blueprint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Kinds are the kinds of a node, spec 08.3.
var Kinds = []string{"definition", "theorem", "algorithm", "program", "analysis", "equation", "exercise", "exercise-part", "open", "informal", "example", "certificate", "lemma"}

// ExKinds are the kinds of an exercise, spec 06.3. A person accepts the kind. An empty kind means that the exercise is not classified yet.
var ExKinds = []string{"K1", "K2", "K3", "K4", "K5", "K6", "K7", "K8", "K9", "informal"}

// Flags are the flags of a node, spec 08.3 and 07.1.
var Flags = []string{"erratum-candidate", "erratum-confirmed", "statement-change", "ai-written", "rating-check", "draft"}

// Volumes are the volumes of the corpus, in the order of the book, spec 07.2.
var Volumes = []string{"1", "2", "3", "4A", "4B"}

// VolumeTitles are the titles of the volumes.
var VolumeTitles = map[string]string{
	"1":  "Fundamental Algorithms",
	"2":  "Seminumerical Algorithms",
	"3":  "Sorting and Searching",
	"4A": "Combinatorial Algorithms, Part 1",
	"4B": "Combinatorial Algorithms, Part 2",
}

// Status values, spec 08.3.
const (
	Unclassified = "unclassified"  // the kind of the exercise is not accepted yet
	Informal     = "informal"      // the node has no formal content, and two people accepted the reason
	Unstated     = "unstated"      // the node is formal and has no Lean statement yet
	Stated       = "stated"        // the statement builds
	Faithful     = "faithful"      // the statement passed F1 to F5, and F6 is signed
	Defined      = "defined"       // a definition that builds with no sorry
	Proved       = "proved"        // a proof with the standard axioms only, and each node it uses is proved or defined
	ProvedNative = "proved-native" // as proved, but the proof also uses Lean.ofReduceBool or Lean.trustCompiler
	ProvedMod    = "proved-mod"    // the proof is clean, and it takes a named hypothesis, or a node it uses is not proved
	Refuted      = "refuted"       // the negation of the statement is proved
	Open         = "open"          // a K9 problem; no proof is claimed
	Claimed      = "claimed"       // a result from a preprint that the project has not checked
)

// Statuses lists the status values in the order of the site.
var Statuses = []string{Proved, ProvedNative, ProvedMod, Defined, Faithful, Stated, Refuted, Open, Claimed, Informal, Unstated, Unclassified}

// StandardAxioms are the axioms that a proof may use.
var StandardAxioms = map[string]bool{"propext": true, "Classical.choice": true, "Quot.sound": true}

// NativeAxioms are the axioms of a proof by native computation, spec 06.7.
var NativeAxioms = map[string]bool{"Lean.ofReduceBool": true, "Lean.trustCompiler": true}

var (
	tagRE     = regexp.MustCompile(`^TA[0-9A-HJKMNP-TV-Z]{8}$`)
	routeRE   = regexp.MustCompile(`^R([1-9]|10)$`)
	ratingRE  = regexp.MustCompile(`^(HM|M)?([0-4][0-9]|50)$`)
	sectionRE = regexp.MustCompile(`^([1-7](\.[0-9]+)*|MPR|V[1-3]-NE)$`)
)

// Lean names the Lean declarations of a node, spec 06.8.
type Lean struct {
	Problem  string `yaml:"problem,omitempty" json:"problem,omitempty"`   // the statement, or the definition
	Answer   string `yaml:"answer,omitempty" json:"answer,omitempty"`     // the answer of an exercise that asks for a value
	Solution string `yaml:"solution,omitempty" json:"solution,omitempty"` // the proof of the statement
	Negation string `yaml:"negation,omitempty" json:"negation,omitempty"` // the proof of the negation, for a refuted node
}

// External is a link of a node to another library or database, check F7.
type External struct {
	Source string `yaml:"source" json:"source"`
	ID     string `yaml:"id,omitempty" json:"id,omitempty"`
	Decl   string `yaml:"decl,omitempty" json:"decl,omitempty"`
}

// Proposal is the kind of an exercise that the classifier role proposes, spec 06.3 and 10.3. It is never the kind of the node: the kind is ExKind, and only a person sets it (Accepted).
type Proposal struct {
	ExKind string `yaml:"exkind" json:"exkind"`
	Parts  int    `yaml:"parts,omitempty" json:"parts,omitempty"` // the number of parts when the exercise splits (06.3); 0 or 1 means no split
	Reason string `yaml:"reason" json:"reason"`                   // one or two sentences in the words of the project
	By     string `yaml:"by" json:"by"`                           // the role, the version of its prompt and the model, such as classifier@1 claude-opus-5-5
	Date   string `yaml:"date" json:"date"`
}

// Accepted records the people who accepted the kind of an exercise. The kind is ExKind when one person accepted it, or two people for informal (06.3).
type Accepted struct {
	ExKind string   `yaml:"exkind" json:"exkind"`
	By     []string `yaml:"by" json:"by"`
}

// Need is the number of people who must accept the kind k.
func Need(k string) int {
	if k == "informal" {
		return 2
	}
	return 1
}

// Node is one node of the map, one file of blueprint/nodes/.
type Node struct {
	Tag         string            `yaml:"tag" json:"tag"`
	Ref         string            `yaml:"ref" json:"ref"`                             // the book reference, for example 1.2.6-42, spec 07.5
	Aliases     []string          `yaml:"aliases,omitempty" json:"aliases,omitempty"` // the old references, after a renumbering
	Kind        string            `yaml:"kind" json:"kind"`
	ExKind      string            `yaml:"exkind,omitempty" json:"exkind,omitempty"`     // the kind that people accepted; see Accepted
	Proposal    *Proposal         `yaml:"proposal,omitempty" json:"proposal,omitempty"` // the kind that the classifier proposes, not accepted
	Accepted    *Accepted         `yaml:"accepted,omitempty" json:"accepted,omitempty"`
	Title       string            `yaml:"title" json:"title"` // in the words of the project, never the text of the book
	Volume      string            `yaml:"volume" json:"volume"`
	Section     string            `yaml:"section" json:"section"`
	Number      int               `yaml:"number,omitempty" json:"number,omitempty"`
	Letter      string            `yaml:"letter,omitempty" json:"letter,omitempty"`
	Rating      string            `yaml:"rating,omitempty" json:"rating,omitempty"`
	RatingRaw   string            `yaml:"rating_raw,omitempty" json:"rating_raw,omitempty"` // a rating string that does not parse, until a person reads it from the PDF
	Recommended bool              `yaml:"recommended,omitempty" json:"recommended,omitempty"`
	Pages       string            `yaml:"pages,omitempty" json:"pages,omitempty"`
	Printing    string            `yaml:"printing,omitempty" json:"printing,omitempty"`
	Summary     string            `yaml:"summary,omitempty" json:"summary,omitempty"` // at most two sentences in the words of the project
	Uses        []string          `yaml:"uses,omitempty" json:"uses,omitempty"`
	Hypotheses  []string          `yaml:"hypotheses,omitempty" json:"hypotheses,omitempty"`
	Lean        Lean              `yaml:"lean,omitempty" json:"lean,omitempty"`
	Route       string            `yaml:"route,omitempty" json:"route,omitempty"`
	Handbook    map[string]string `yaml:"handbook,omitempty" json:"handbook,omitempty"`
	External    []External        `yaml:"external,omitempty" json:"external,omitempty"`
	Flags       []string          `yaml:"flags,omitempty" json:"flags,omitempty"`
	Notes       string            `yaml:"notes,omitempty" json:"notes,omitempty"`

	File   string   `yaml:"-" json:"-"`
	named  bool     // the Lean names come from the layout of taocp-lean, not from the file of the node
	Parts  []Part   `yaml:"-" json:"lean_parts,omitempty"` // the Lean names of the parts, for an exercise that Lean states part by part
	Status string   `yaml:"-" json:"status"`
	Why    string   `yaml:"-" json:"why,omitempty"` // the reason for the status
	UsedBy []string `yaml:"-" json:"used_by,omitempty"`
}

// Part is a part of an exercise that Lean states on its own, such as part (b) of 1.2.6-10.
type Part struct {
	Letter string `json:"letter"`
	Lean   Lean   `json:"lean"`
}

// HasFlag reports whether the node has the flag.
func (n *Node) HasFlag(f string) bool { return contains(n.Flags, f) }

// Route is a route of spec 04.1, from blueprint/routes.yaml.
type Route struct {
	ID     string  `yaml:"id" json:"id"`
	Title  string  `yaml:"title" json:"title"`
	Weight float64 `yaml:"weight" json:"weight"`
	Scope  string  `yaml:"scope" json:"scope"`
	Exit   string  `yaml:"exit" json:"exit"`
}

// Milestone is a milestone of spec 15, from blueprint/milestones.yaml.
type Milestone struct {
	ID      string  `yaml:"id" json:"id"`
	Title   string  `yaml:"title" json:"title"`
	Target  string  `yaml:"target" json:"target"`
	Release string  `yaml:"release" json:"release"`
	Issue   int     `yaml:"issue" json:"issue"`
	Weight  float64 `yaml:"weight" json:"weight"`
}

// Decl is one declaration in the record of the Lean build.
type Decl struct {
	Kind   string   `json:"kind"`
	File   string   `json:"file,omitempty"`
	Line   int      `json:"line,omitempty"`
	Axioms []string `json:"axioms"`
	Type   string   `json:"type,omitempty"`
}

// Sorry reports whether the declaration depends on sorryAx.
func (d Decl) Sorry() bool { return contains(d.Axioms, "sorryAx") }

// Clean reports whether the declaration uses the standard axioms only.
func (d Decl) Clean() bool {
	for _, a := range d.Axioms {
		if !StandardAxioms[a] {
			return false
		}
	}
	return true
}

// Native reports whether the declaration uses the standard axioms and the axioms of native computation only, and at least one of the latter.
func (d Decl) Native() bool {
	native := false
	for _, a := range d.Axioms {
		switch {
		case StandardAxioms[a]:
		case NativeAxioms[a]:
			native = true
		default:
			return false
		}
	}
	return native
}

// LeanRecord is records/lean.json, the record of a build of taocp-lean.
type LeanRecord struct {
	Repository string          `json:"repository"`
	Commit     string          `json:"commit"`
	Toolchain  string          `json:"toolchain"`
	Mathlib    string          `json:"mathlib"`
	Built      string          `json:"built"`
	Decls      map[string]Decl `json:"decls"`
}

// Project is the whole map.
type Project struct {
	Root       string
	Nodes      []*Node
	Routes     []*Route
	Milestones []*Milestone
	Lean       *LeanRecord
	Fidelity   map[string]Fidelity // by the reference of the node
	FidelityOf *FidelityRecord     // records/fidelity.json, or nil

	byTag map[string]*Node
	byRef map[string]*Node
}

// Node returns the node with the tag, or nil.
func (p *Project) Node(tag string) *Node { return p.byTag[tag] }

// ByRef returns the node with the book reference or the alias, or nil.
func (p *Project) ByRef(ref string) *Node { return p.byRef[ref] }

// Load reads the map from the root of the content repository. It does not check it; call Check for that.
func Load(root string) (*Project, error) {
	p := &Project{Root: root, byTag: map[string]*Node{}, byRef: map[string]*Node{}}
	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	files, err := yamlFiles(filepath.Join(root, "blueprint", "nodes"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		var n Node
		if err := readYAML(f, &n); err != nil {
			return nil, err
		}
		n.File = rel(root, f)
		p.Nodes = append(p.Nodes, &n)
	}
	var routes struct {
		Routes []*Route `yaml:"routes"`
	}
	if err := readYAML(filepath.Join(root, "blueprint", "routes.yaml"), &routes); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	p.Routes = routes.Routes
	var ms struct {
		Milestones []*Milestone `yaml:"milestones"`
	}
	if err := readYAML(filepath.Join(root, "blueprint", "milestones.yaml"), &ms); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	p.Milestones = ms.Milestones
	if err := readJSON(filepath.Join(root, "records", "lean.json"), &p.Lean); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(root, "records", "fidelity.json"), &p.FidelityOf); err != nil {
		return nil, err
	}
	if p.FidelityOf != nil {
		p.Fidelity = p.FidelityOf.Nodes
	}
	SortNodes(p.Nodes)
	p.nameLean()
	for _, n := range p.Nodes {
		if _, dup := p.byTag[n.Tag]; !dup {
			p.byTag[n.Tag] = n
		}
		for _, r := range append([]string{n.Ref}, n.Aliases...) {
			if _, dup := p.byRef[r]; !dup {
				p.byRef[r] = n
			}
		}
	}
	p.link()
	p.status()
	return p, nil
}

// SortNodes sorts the nodes in the order of the book: by volume, by section, the items of the text before the exercises, and then by number and letter.
func SortNodes(nodes []*Node) {
	sort.SliceStable(nodes, func(i, j int) bool { return Less(nodes[i], nodes[j]) })
}

// Less reports whether the node a comes before the node b in the order of the book.
func Less(a, b *Node) bool {
	if va, vb := volumeIndex(a.Volume), volumeIndex(b.Volume); va != vb {
		return va < vb
	}
	if c := CompareSections(a.Section, b.Section); c != 0 {
		return c < 0
	}
	if ea, eb := a.Kind == "exercise" || a.Kind == "exercise-part", b.Kind == "exercise" || b.Kind == "exercise-part"; ea != eb {
		return eb
	}
	if a.Number != b.Number {
		return a.Number < b.Number
	}
	if a.Letter != b.Letter {
		return a.Letter < b.Letter
	}
	return a.Ref < b.Ref
}

func volumeIndex(v string) int {
	for i, x := range Volumes {
		if x == v {
			return i
		}
	}
	return len(Volumes)
}

// CompareSections compares two section numbers such as 1.2.10 and 1.2.9 by their parts. The front matter sections V1-NE, 7 and MPR come first in their volume.
func CompareSections(a, b string) int {
	if a == b {
		return 0
	}
	ka, kb := sectionKey(a), sectionKey(b)
	for i := 0; i < len(ka) && i < len(kb); i++ {
		if ka[i] != kb[i] {
			if ka[i] < kb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(ka) < len(kb):
		return -1
	case len(ka) > len(kb):
		return 1
	}
	return strings.Compare(a, b)
}

func sectionKey(s string) []int {
	switch {
	case s == "MPR":
		return []int{7, -1}
	case strings.HasSuffix(s, "-NE"):
		return []int{-1}
	}
	var out []int
	for _, p := range strings.Split(s, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 1 << 20
		}
		out = append(out, n)
	}
	return out
}

// IsExercise reports whether the node is an exercise or a part of an exercise.
func (n *Node) IsExercise() bool { return n.Kind == "exercise" || n.Kind == "exercise-part" }

// LeanModule returns the Lean namespace of the exercises of a section, for example S1_2_6 for the section 1.2.6, and "" when the section has no such name.
func LeanModule(section string) string {
	if section == "" || section == "MPR" || strings.HasSuffix(section, "-NE") {
		return ""
	}
	return "S" + strings.ReplaceAll(section, ".", "_")
}

// ExerciseLean returns the Lean names that the layout of taocp-lean gives to an exercise: the statement in TAOCP/Problems/S1_2_6/Ex42.lean is TAOCP.S1_2_6.Ex42.statement, and the proof in TAOCP/Solutions/S1_2_6/Ex42.lean is TAOCP.S1_2_6.Ex42.solved. It returns empty names for a node that is not an exercise with a number.
func ExerciseLean(n *Node) Lean {
	mod := LeanModule(n.Section)
	if l := EquationLean(n); l.Problem != "" {
		return l
	}
	if !n.IsExercise() || mod == "" || n.Number <= 0 || n.Letter != "" {
		return Lean{}
	}
	base := fmt.Sprintf("TAOCP.%s.Ex%d.", mod, n.Number)
	return Lean{Problem: base + "statement", Answer: base + "answer", Solution: base + "solved"}
}

var equationRE = regexp.MustCompile(`^[0-9.]+-\(([0-9]+)\)$`)

// EquationLean returns the Lean name that the layout of taocp-lean gives to a numbered equation: the equation (3) of Section 1.2.6 is the theorem TAOCP.S1_2_6.eq3. The statement and its proof are the same theorem.
func EquationLean(n *Node) Lean {
	m := equationRE.FindStringSubmatch(n.Ref)
	mod := LeanModule(n.Section)
	if n.Kind != "equation" || m == nil || mod == "" {
		return Lean{}
	}
	name := "TAOCP." + mod + ".eq" + m[1]
	return Lean{Problem: name, Solution: name}
}

// nameLean gives each exercise that names no Lean declaration the names of the layout of taocp-lean, when the record of the build has them. A name that the node writes is never changed.
func (p *Project) nameLean() {
	for _, n := range p.Nodes {
		if n.Lean != (Lean{}) {
			continue
		}
		l := ExerciseLean(n)
		if _, ok := p.decl(l.Problem); !ok {
			if n.IsExercise() && l.Problem != "" {
				n.Parts = p.partNames(strings.TrimSuffix(l.Problem, "statement"))
				n.named = len(n.Parts) > 0
			}
			continue
		}
		if _, ok := p.decl(l.Answer); !ok {
			l.Answer = ""
		}
		if d, ok := p.decl(l.Solution); !ok || (n.Kind == "equation" && d.Kind != "theorem") {
			l.Solution = ""
		}
		n.Lean = l
		n.named = true
	}
}

// partNames returns the Lean names of the parts a, b, c, ... of an exercise whose whole statement is not in Lean: the statement of part (b) of 1.2.6-10 is TAOCP.S1_2_6.Ex10.b.statement. The base is TAOCP.S1_2_6.Ex10. with the dot.
func (p *Project) partNames(base string) []Part {
	var out []Part
	for c := 'a'; c <= 'z'; c++ {
		pre := base + string(c) + "."
		if _, ok := p.decl(pre + "statement"); !ok {
			continue
		}
		l := Lean{Problem: pre + "statement"}
		if _, ok := p.decl(pre + "answer"); ok {
			l.Answer = pre + "answer"
		}
		if _, ok := p.decl(pre + "solved"); ok {
			l.Solution = pre + "solved"
		}
		out = append(out, Part{Letter: string(c), Lean: l})
	}
	return out
}

// partsStatus is the status of an exercise that Lean states part by part. It is proved when each part is proved, and stated otherwise.
func (p *Project) partsStatus(n *Node) (string, string) {
	native := false
	for _, pt := range n.Parts {
		d, ok := p.decl(pt.Lean.Solution)
		switch {
		case !ok:
			return Stated, "each part is stated; part (" + pt.Letter + ") has no proof yet"
		case d.Sorry():
			return Stated, "each part is stated; the proof of part (" + pt.Letter + ") has a sorry"
		case d.Clean():
		case d.Native():
			native = true
		default:
			return Stated, "each part is stated; the proof of part (" + pt.Letter + ") uses an axiom that is not standard"
		}
	}
	if native {
		return ProvedNative, "the proof of each part is in Lean, and one uses native computation"
	}
	return Proved, "the proof of each part (" + n.partLetters() + ") uses the standard axioms only"
}

func (n *Node) partLetters() string {
	var l []string
	for _, pt := range n.Parts {
		l = append(l, pt.Letter)
	}
	return strings.Join(l, ", ")
}

// link fills the used-by lists.
func (p *Project) link() {
	for _, n := range p.Nodes {
		for _, u := range n.Uses {
			if m := p.byTag[u]; m != nil {
				m.UsedBy = append(m.UsedBy, n.Tag)
			}
		}
	}
}

func (p *Project) decl(name string) (Decl, bool) {
	if p.Lean == nil || name == "" {
		return Decl{}, false
	}
	d, ok := p.Lean.Decls[name]
	return d, ok
}

// status computes the status of each node. A proof counts only when each node it uses is proved or defined; otherwise the node is proved-mod.
func (p *Project) status() {
	state := map[string]int{} // 0 not seen, 1 in progress, 2 done
	var visit func(n *Node)
	visit = func(n *Node) {
		if state[n.Tag] != 0 {
			return
		}
		state[n.Tag] = 1
		for _, u := range n.Uses {
			if m := p.byTag[u]; m != nil {
				visit(m)
			}
		}
		n.Status, n.Why = p.own(n)
		// A node whose Lean names come from the layout of taocp-lean has no list of hypotheses. The nodes that it uses come from the extraction of the book, and the kernel checks its proof on its own, so it is not downgraded when an item that it names is not proved yet.
		if (n.Status == Proved || n.Status == ProvedNative) && !n.named {
			for _, u := range n.Uses {
				m := p.byTag[u]
				if m == nil {
					continue
				}
				switch m.Status {
				case Proved, ProvedNative, Defined, Informal:
				default:
					n.Status, n.Why = ProvedMod, "the proof is complete, but the node "+m.Ref+" that it uses is "+m.Status
				}
				if n.Status == ProvedMod {
					break
				}
			}
		}
		state[n.Tag] = 2
	}
	for _, n := range p.Nodes {
		visit(n)
	}
}

// own is the status of a node from its own Lean declarations, before the nodes it uses.
func (p *Project) own(n *Node) (string, string) {
	if n.Lean.Negation != "" {
		if d, ok := p.decl(n.Lean.Negation); ok && !d.Sorry() && d.Clean() {
			return Refuted, "the negation " + n.Lean.Negation + " is proved"
		}
	}
	if n.Kind == "informal" || n.ExKind == "informal" {
		return Informal, "the node has no formal content; two people accepted the reason"
	}
	if n.Lean.Problem == "" && len(n.Parts) > 0 {
		return p.partsStatus(n)
	}
	st, ok := p.decl(n.Lean.Problem)
	if !ok {
		switch {
		case n.Lean.Problem != "":
			return Unstated, "the record of the Lean build has no declaration " + n.Lean.Problem
		case (n.Kind == "exercise" || n.Kind == "exercise-part") && n.ExKind == "":
			return Unclassified, "a person has not accepted the kind of the exercise yet"
		}
		return Unstated, "no Lean statement yet"
	}
	if n.Lean.Solution != "" {
		if d, ok := p.decl(n.Lean.Solution); ok {
			switch {
			case d.Sorry():
				return Stated, "the proof " + n.Lean.Solution + " has a sorry"
			case len(n.Hypotheses) > 0 && (d.Clean() || d.Native()):
				return ProvedMod, "the proof takes " + strings.Join(n.Hypotheses, ", ") + " as hypotheses"
			case d.Clean():
				return Proved, "the proof " + n.Lean.Solution + " uses the standard axioms only"
			case d.Native():
				return ProvedNative, "the proof " + n.Lean.Solution + " uses native computation"
			}
			return Stated, "the proof " + n.Lean.Solution + " uses an axiom that is not standard"
		}
	}
	if n.Kind == "definition" {
		if !st.Sorry() && st.Clean() {
			return Defined, "the definition builds with the standard axioms only"
		}
		return Stated, "the definition has a sorry"
	}
	if n.Kind == "open" || n.ExKind == "K9" {
		return Open, "an open problem; no proof is claimed"
	}
	if f, ok := p.Fidelity[n.Ref]; ok && f.Pass {
		return Faithful, "the statement passed the fidelity checks F1 to F6; there is no proof yet"
	}
	return Stated, "the statement builds; there is no proof yet"
}

// Counts returns the number of nodes for each status.
func (p *Project) Counts() map[string]int {
	c := map[string]int{}
	for _, n := range p.Nodes {
		c[n.Status]++
	}
	return c
}

// Check returns the problems of the map: bad tags, unknown references, cycles, duplicates and fields with a bad value.
func (p *Project) Check() []string {
	var out []string
	bad := func(file, format string, args ...any) {
		out = append(out, file+": "+fmt.Sprintf(format, args...))
	}
	tags := map[string]string{}
	refs := map[string]string{}
	for _, n := range p.Nodes {
		f := n.File
		if !tagRE.MatchString(n.Tag) {
			bad(f, "the tag %q is not TA and 8 characters of base 32", n.Tag)
		}
		if want := n.Tag + ".yaml"; filepath.Base(f) != want && f != "" {
			bad(f, "the file name is not %s", want)
		}
		if o, dup := tags[n.Tag]; dup {
			bad(f, "the tag %s is also in %s", n.Tag, o)
		}
		tags[n.Tag] = f
		if n.Ref == "" {
			bad(f, "the node has no ref")
		}
		for _, r := range append([]string{n.Ref}, n.Aliases...) {
			if o, dup := refs[r]; dup && r != "" {
				bad(f, "the reference %s is also in %s", r, o)
			}
			refs[r] = f
		}
		if !contains(Kinds, n.Kind) {
			bad(f, "the kind %q is not one of %s", n.Kind, strings.Join(Kinds, ", "))
		}
		if n.ExKind != "" && !contains(ExKinds, n.ExKind) {
			bad(f, "the exkind %q is not one of %s", n.ExKind, strings.Join(ExKinds, ", "))
		}
		if n.ExKind != "" && n.Kind != "exercise" && n.Kind != "exercise-part" {
			bad(f, "only an exercise has an exkind")
		}
		if (n.Proposal != nil || n.Accepted != nil) && n.Kind != "exercise" && n.Kind != "exercise-part" {
			bad(f, "only an exercise has a proposal or an accepted kind")
		}
		if q := n.Proposal; q != nil {
			if !contains(ExKinds, q.ExKind) {
				bad(f, "the proposal %q is not one of %s", q.ExKind, strings.Join(ExKinds, ", "))
			}
			if strings.TrimSpace(q.Reason) == "" || q.By == "" || q.Date == "" {
				bad(f, "the proposal needs a reason, a by and a date")
			}
			if strings.ContainsAny(q.Reason, "–—") {
				bad(f, "the reason of the proposal has an en dash or an em dash")
			}
		}
		if a := n.Accepted; a != nil {
			if !contains(ExKinds, a.ExKind) {
				bad(f, "the accepted kind %q is not one of %s", a.ExKind, strings.Join(ExKinds, ", "))
			}
			if len(a.By) == 0 {
				bad(f, "the accepted kind has no name")
			}
		}
		switch {
		case n.ExKind != "" && (n.Accepted == nil || n.Accepted.ExKind != n.ExKind):
			bad(f, "the exkind %s has no person who accepted it (accepted)", n.ExKind)
		case n.ExKind != "" && len(n.Accepted.By) < Need(n.ExKind):
			bad(f, "the exkind %s needs %d people who accept it; it has %d", n.ExKind, Need(n.ExKind), len(n.Accepted.By))
		case n.ExKind == "" && n.Accepted != nil && len(n.Accepted.By) >= Need(n.Accepted.ExKind):
			bad(f, "the kind %s is accepted, and the exkind is empty", n.Accepted.ExKind)
		}
		if strings.TrimSpace(n.Title) == "" {
			bad(f, "the node has no title")
		}
		if !contains(Volumes, n.Volume) {
			bad(f, "the volume %q is not one of %s", n.Volume, strings.Join(Volumes, ", "))
		}
		if !sectionRE.MatchString(n.Section) {
			bad(f, "the section %q is not a section number", n.Section)
		}
		if n.Rating != "" && !ratingRE.MatchString(n.Rating) {
			bad(f, "the rating %q is not a rating from 00 to 50 with an optional M or HM", n.Rating)
		}
		if n.RatingRaw != "" && !n.HasFlag("rating-check") {
			bad(f, "a node with a rating_raw needs the flag rating-check")
		}
		if strings.ContainsAny(n.Pages, "–—") || strings.ContainsAny(n.Title, "–—") || strings.ContainsAny(n.Summary, "–—") {
			bad(f, "the node has an en dash or an em dash")
		}
		if s := sentences(n.Summary); s > 2 {
			bad(f, "the summary has %d sentences; the limit is 2", s)
		}
		for _, fl := range n.Flags {
			if !contains(Flags, fl) {
				bad(f, "the flag %q is not one of %s", fl, strings.Join(Flags, ", "))
			}
		}
		if n.Route != "" {
			if !routeRE.MatchString(n.Route) {
				bad(f, "the route %q is not R1 to R10", n.Route)
			} else if len(p.Routes) > 0 && p.route(n.Route) == nil {
				bad(f, "the route %s is not in blueprint/routes.yaml", n.Route)
			}
		}
		seen := map[string]bool{}
		for _, u := range append(append([]string(nil), n.Uses...), n.Hypotheses...) {
			switch {
			case u == n.Tag:
				bad(f, "the node uses itself")
			case p.byTag[u] == nil:
				bad(f, "the node uses %s, which is not in the map", u)
			case seen[u]:
				bad(f, "the node lists %s twice", u)
			}
			seen[u] = true
		}
		if n.Lean.Solution != "" && n.Lean.Problem == "" {
			bad(f, "the node has a Lean solution and no Lean problem")
		}
	}
	for _, r := range p.Routes {
		if !routeRE.MatchString(r.ID) {
			bad("blueprint/routes.yaml", "the route id %q is not R1 to R10", r.ID)
		}
	}
	if c := p.cycle(); c != nil {
		out = append(out, "blueprint/nodes: the uses have a cycle: "+strings.Join(c, " -> "))
	}
	for _, ref := range sortedKeys(p.Fidelity) {
		f := p.Fidelity[ref]
		n := p.byRef[ref]
		switch {
		case n == nil:
			bad("records/fidelity.json", "the map has no node %s", ref)
		case f.Ref != ref:
			bad("records/fidelity.json", "the entry %s has the reference %s", ref, f.Ref)
		case f.Tag != "" && f.Tag != n.Tag:
			bad("records/fidelity.json", "the entry %s has the tag %s, and the node has %s", ref, f.Tag, n.Tag)
		}
		for id, c := range f.Checks {
			switch c.State {
			case CheckPass, CheckFail, CheckRead, CheckNA, CheckNotRun:
			default:
				bad("records/fidelity.json", "%s: the state %q of %s is not pass, fail, read, n/a or not run", ref, c.State, id)
			}
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// sentences counts the sentences of a summary.
func sentences(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	n := 0
	for i, r := range s {
		if (r == '.' || r == '?' || r == '!') && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\n') {
			n++
		}
	}
	return max(n, 1)
}

func (p *Project) route(id string) *Route {
	for _, r := range p.Routes {
		if r.ID == id {
			return r
		}
	}
	return nil
}

// cycle returns a cycle of the uses, or nil.
func (p *Project) cycle() []string {
	state := map[string]int{}
	var stack, found []string
	var visit func(t string) bool
	visit = func(t string) bool {
		state[t] = 1
		stack = append(stack, t)
		if n := p.byTag[t]; n != nil {
			for _, u := range n.Uses {
				if state[u] == 1 {
					for i, s := range stack {
						if s == u {
							found = append(append([]string(nil), stack[i:]...), u)
						}
					}
					return true
				}
				if state[u] == 0 && p.byTag[u] != nil && visit(u) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[t] = 2
		return false
	}
	for _, n := range p.Nodes {
		if state[n.Tag] == 0 && visit(n.Tag) {
			return found
		}
	}
	return nil
}

func yamlFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yaml") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func readYAML(path string, v any) error {
	data, err := os.ReadFile(path) // #nosec G304 -- a file of the content repository
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// readJSON reads a JSON file into v. A missing file is not an error, and v stays as it is.
func readJSON(path string, v any) error {
	data, err := os.ReadFile(path) // #nosec G304 -- a file of the content repository
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(filepath.Dir(path))+"/"+filepath.Base(path), err)
	}
	return nil
}

func rel(root, f string) string {
	r, err := filepath.Rel(root, f)
	if err != nil {
		return f
	}
	return filepath.ToSlash(r)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
