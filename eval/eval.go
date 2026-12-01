// Package eval holds the evaluation sets of spec 10.9 and runs them.
//
// E-state is a list of statements of taocp-lean, each pinned by the hash of its Lean text. A new version of the stater must reproduce them. An entry counts in the set only when people have signed it (F6), so the list starts with the stated exercises as candidates.
//
// E-fidelity is a list of wrong statements made on purpose: each one is a change of one problem file of taocp-lean. The fidelity battery must catch each one, and a miss is a bug in the battery. This package runs F4 on each changed file, and it finds the Lean checks of F1, F2 and F7 that read the changed declaration. When no check reads it, the battery misses the change for sure. When a check reads it, only a Lean build of the changed file can say whether the check fails, so the result waits for that build.
package eval

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tamnd/taocp-agent/fidelity"
	"go.yaml.in/yaml/v3"
)

//go:embed e-state.yaml e-fidelity.yaml
var sets embed.FS

// State is one entry of E-state.
type State struct {
	Ref    string   `yaml:"ref"`
	Kind   string   `yaml:"kind"`
	File   string   `yaml:"file"`   // the problem file, relative to the root of taocp-lean
	Hash   string   `yaml:"hash"`   // StatementHash of the file
	Signed []string `yaml:"signed"` // the people who signed the statement (F6); empty for a candidate
}

// StateSet is eval/e-state.yaml.
type StateSet struct {
	Lean  string  `yaml:"lean"` // the commit of taocp-lean that the hashes come from
	Items []State `yaml:"items"`
}

// Mutant is one entry of E-fidelity: a wrong statement made on purpose.
type Mutant struct {
	ID     string `yaml:"id"`
	Ref    string `yaml:"ref"`
	Class  string `yaml:"class"`  // one of Classes
	Decl   string `yaml:"decl"`   // the changed declaration, relative to the namespace of the exercise, such as answer or b.statement
	From   string `yaml:"from"`   // the text of the file that the change replaces; it occurs once
	To     string `yaml:"to"`     // the new text
	Expect string `yaml:"expect"` // the check that must catch it: F1 to F5
	Why    string `yaml:"why"`    // what is wrong, in a sentence
}

// FidelitySet is eval/e-fidelity.yaml.
type FidelitySet struct {
	Lean  string   `yaml:"lean"`
	Items []Mutant `yaml:"items"`
}

// Classes are the kinds of planted error of spec 10.9 and 06.9.
var Classes = []string{"off-by-one", "wrong-answer", "leaked-answer", "fixed-parameter", "fixed-byte-size", "truncated-subtraction", "too-strong-hypothesis", "vacuous-hypothesis", "wrong-model"}

// LoadState reads the embedded E-state set.
func LoadState() (*StateSet, error) {
	var s StateSet
	if err := load("e-state.yaml", &s); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, it := range s.Items {
		if seen[it.Ref] {
			return nil, fmt.Errorf("e-state.yaml: %s is listed twice", it.Ref)
		}
		seen[it.Ref] = true
		if it.File == "" || len(it.Hash) != 64 {
			return nil, fmt.Errorf("e-state.yaml: %s needs a file and a hash of 64 hex digits", it.Ref)
		}
	}
	return &s, nil
}

// LoadFidelity reads the embedded E-fidelity set.
func LoadFidelity() (*FidelitySet, error) {
	var s FidelitySet
	if err := load("e-fidelity.yaml", &s); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, m := range s.Items {
		switch {
		case seen[m.ID]:
			return nil, fmt.Errorf("e-fidelity.yaml: %s is listed twice", m.ID)
		case !contains(Classes, m.Class):
			return nil, fmt.Errorf("e-fidelity.yaml: %s: the class %q is not one of %s", m.ID, m.Class, strings.Join(Classes, ", "))
		case !regexp.MustCompile(`^F[1-5]$`).MatchString(m.Expect):
			return nil, fmt.Errorf("e-fidelity.yaml: %s: expect must be F1 to F5", m.ID)
		case m.From == "" || m.From == m.To || m.Decl == "" || m.Why == "":
			return nil, fmt.Errorf("e-fidelity.yaml: %s needs decl, from, a different to, and why", m.ID)
		}
		if _, err := fidelity.Namespace(m.Ref); err != nil {
			return nil, fmt.Errorf("e-fidelity.yaml: %s: %w", m.ID, err)
		}
		seen[m.ID] = true
	}
	return &s, nil
}

func load(name string, v any) error {
	data, err := sets.ReadFile(name)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

var (
	declStart = regexp.MustCompile(`^\s*(noncomputable\s+)?def\s+(answer|statement)\b`)
	spaceRE   = regexp.MustCompile(`\s+`)
)

// Blocks returns the text of each def answer and def statement of a Lean file, in order, each with its spaces collapsed. A block ends at a blank line or at a line that does not start with a space.
func Blocks(text string) []string {
	lines := strings.Split(text, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		if !declStart.MatchString(lines[i]) {
			continue
		}
		block := []string{lines[i]}
		for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "\t")) {
			i++
			block = append(block, lines[i])
		}
		out = append(out, strings.TrimSpace(spaceRE.ReplaceAllString(strings.Join(block, " "), " ")))
	}
	return out
}

// StatementHash is the SHA-256 of the blocks of a problem file, one per line. A change of a docstring or of the spaces does not change it.
func StatementHash(text string) string {
	sum := sha256.Sum256([]byte(strings.Join(Blocks(text), "\n")))
	return hex.EncodeToString(sum[:])
}

// StateResult is the result of one entry of E-state.
type StateResult struct {
	State
	Found      bool   // the file is in taocp-lean
	Same       bool   // the hash of the file is the pinned hash
	Candidate  string // with a candidate tree: "same", "differs" or "missing"
	Difference string // the first block that differs
}

// CheckState compares each entry with the file of taocp-lean, and with the file of the same path in the candidate tree when cand is not empty. Two statements with the same text are the same. Two with a different text may still be equal by definition; only a Lean check can say that, so the result says "differs".
func CheckState(s *StateSet, lean, cand string) ([]StateResult, error) {
	var out []StateResult
	for _, it := range s.Items {
		r := StateResult{State: it}
		data, err := os.ReadFile(filepath.Join(lean, filepath.FromSlash(it.File))) // #nosec G304 -- a file of taocp-lean
		switch {
		case err == nil:
			r.Found = true
			r.Same = StatementHash(string(data)) == it.Hash
		case !os.IsNotExist(err):
			return nil, err
		}
		if cand != "" {
			r.Candidate = "missing"
			got, err := os.ReadFile(filepath.Join(cand, filepath.FromSlash(it.File))) // #nosec G304 -- a file of the candidate tree
			switch {
			case err == nil && StatementHash(string(got)) == it.Hash:
				r.Candidate = "same"
			case err == nil:
				r.Candidate = "differs"
				if r.Found {
					r.Difference = firstDiff(Blocks(string(data)), Blocks(string(got)))
				}
			case !os.IsNotExist(err):
				return nil, err
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func firstDiff(want, got []string) string {
	for i := range max(len(want), len(got)) {
		switch {
		case i >= len(got):
			return "missing: " + want[i]
		case i >= len(want):
			return "extra: " + got[i]
		case want[i] != got[i]:
			return got[i]
		}
	}
	return ""
}

// MutantResult is the result of one entry of E-fidelity.
type MutantResult struct {
	Mutant
	F4      string   // caught, missed or n/a
	Readers []string // the Lean checks of F1, F2 and F7 that read the changed declaration
	Verdict string   // caught, missed, or "needs a Lean build"
	Note    string
}

// The verdicts of a mutant.
const (
	Caught    = "caught"
	Missed    = "missed"
	NeedBuild = "needs a Lean build"
)

// RunFidelity applies each mutant to its file of taocp-lean, runs scripts/f4.py on the changed file, and finds the Lean checks that read the changed declaration. With out not empty, it writes each changed file to out/<id>/<path> for a Lean build. tmp is a directory for the copies that f4.py reads.
func RunFidelity(s *FidelitySet, lean, python, out, tmp string) ([]MutantResult, error) {
	var res []MutantResult
	for _, m := range s.Items {
		ns, _ := fidelity.Namespace(m.Ref)
		rel := "TAOCP/Problems/" + strings.TrimPrefix(ns[:strings.LastIndex(ns, ".")], "TAOCP.") + "/" + ns[strings.LastIndex(ns, ".")+1:] + ".lean"
		data, err := os.ReadFile(filepath.Join(lean, filepath.FromSlash(rel))) // #nosec G304 -- a file of taocp-lean
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.ID, err)
		}
		if n := strings.Count(string(data), m.From); n != 1 {
			return nil, fmt.Errorf("%s: the text to change occurs %d times in %s; the set needs a new from", m.ID, n, rel)
		}
		changed := strings.Replace(string(data), m.From, m.To, 1)
		r := MutantResult{Mutant: m, F4: "n/a"}
		// F4 reads only the answers of K3 and K4, but a planted leak in any answer must be seen, so it runs on every mutant of an answer.
		if strings.HasSuffix(m.Decl, "answer") {
			dir := filepath.Join(tmp, m.ID)
			if err := write(filepath.Join(dir, filepath.FromSlash(rel)), changed); err != nil {
				return nil, err
			}
			script, err := os.ReadFile(filepath.Join(lean, "scripts", "f4.py")) // #nosec G304 -- the script of taocp-lean
			if err != nil {
				return nil, err
			}
			if err := write(filepath.Join(dir, "scripts", "f4.py"), string(script)); err != nil {
				return nil, err
			}
			f4, err := fidelity.RunF4(dir, python)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.ID, err)
			}
			r.F4 = Missed
			if len(f4.Problems[rel]) > 0 {
				r.F4 = Caught
				r.Note = f4.Problems[rel][0]
			}
		}
		r.Readers, err = readers(lean, ns, m.Decl)
		if err != nil {
			return nil, err
		}
		switch {
		case r.F4 == Caught:
			r.Verdict = Caught
		case len(r.Readers) == 0:
			r.Verdict = Missed
			r.Note = "no Lean check of F1, F2 or F7 reads " + ns + "." + m.Decl
			if r.F4 == Missed {
				r.Note = "scripts/f4.py finds nothing, and " + r.Note
			}
			if m.Expect == "F3" || m.Expect == "F5" {
				r.Verdict, r.Note = "not run", r.Note+"; "+m.Expect+" is the work of a role and has not run"
			}
		default:
			r.Verdict = NeedBuild
			r.Note = "read by " + strings.Join(r.Readers, ", ")
		}
		if out != "" {
			if err := write(filepath.Join(out, m.ID, filepath.FromSlash(rel)), changed); err != nil {
				return nil, err
			}
		}
		res = append(res, r)
	}
	return res, nil
}

// readers returns the theorems of TAOCP/Fidelity/<section>.lean whose text names the declaration, as Ex3.answer or as its full name.
func readers(lean, ns, decl string) ([]string, error) {
	i := strings.LastIndex(ns, ".")
	sec, ex := strings.TrimPrefix(ns[:i], "TAOCP."), ns[i+1:]
	data, err := os.ReadFile(filepath.Join(lean, "TAOCP", "Fidelity", sec+".lean")) // #nosec G304 -- a file of taocp-lean
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	name := regexp.MustCompile(`(^|[^A-Za-z0-9_.])(TAOCP\.` + regexp.QuoteMeta(sec) + `\.)?` + regexp.QuoteMeta(ex+"."+decl) + `($|[^A-Za-z0-9_'])`)
	thm := regexp.MustCompile(`^(theorem|lemma|def|example)\s+([A-Za-z0-9_']+)?`)
	seen := map[string]bool{}
	var out []string
	current := ""
	for _, line := range strings.Split(string(data), "\n") {
		if m := thm.FindStringSubmatch(line); m != nil {
			current = m[2]
			if m[1] == "def" {
				current = "" // a helper, such as a brute force, is not a check
			}
		}
		if name.MatchString(line) && current != "" && !seen[current] {
			seen[current] = true
			out = append(out, "TAOCP.Fidelity."+sec+"."+current)
		}
	}
	sort.Strings(out)
	return out, nil
}

func write(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o600) // #nosec G703 -- the caller chooses the output path
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
