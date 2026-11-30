// Package fidelity runs the checks of spec 06.6 that a tool can do: F1, F2 and F4, and F7 where a bridge theorem exists.
//
// The input is the fidelity files of taocp-lean, fidelity/<section>.yaml, with one entry for each stated exercise, and the record of the Lean build. An entry names the Lean theorems that do each check. A check passes when each theorem that it names is in the record of the build and does not depend on sorry. A check that names no theorem is the argument of a person in words, and its state is read. F4 is the result of scripts/f4.py of taocp-lean on the answers of the entry. F3 and F5 are the work of roles, and F6 is the signature of a person, so this package marks them not run.
package fidelity

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
	"go.yaml.in/yaml/v3"
)

// File is one fidelity file of taocp-lean.
type File struct {
	Section string    `yaml:"section"`
	Skipped []Skipped `yaml:"skipped"`
	Items   []Item    `yaml:"items"`
}

// Skipped is an exercise of the section that is not stated, with the reason.
type Skipped struct {
	ID     string `yaml:"id"`
	Reason string `yaml:"reason"`
}

// Item is the entry of one stated exercise. Checks has the keys F1 to F7; the value "n/a", or a value that starts with "n/a,", means that the check does not apply.
type Item struct {
	ID     string
	Kind   string
	Name   string
	Checks map[string]string
}

// UnmarshalYAML reads an item: the fields id, kind and name, and the checks F1 to F7.
func (it *Item) UnmarshalYAML(n *yaml.Node) error {
	var m map[string]string
	if err := n.Decode(&m); err != nil {
		return err
	}
	it.Checks = map[string]string{}
	for k, v := range m {
		switch {
		case k == "id":
			it.ID = v
		case k == "kind":
			it.Kind = v
		case k == "name":
			it.Name = v
		case checkRE.MatchString(k):
			it.Checks[k] = v
		default:
			return fmt.Errorf("line %d: unknown field %q", n.Line, k)
		}
	}
	if it.ID == "" {
		return fmt.Errorf("line %d: an item has no id", n.Line)
	}
	return nil
}

var (
	checkRE = regexp.MustCompile(`^F[1-7]$`)
	refRE   = regexp.MustCompile(`^([1-7](?:\.[0-9]+)*)-([0-9]+)$`)
	wordRE  = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_']*`)
	// A word that looks like the name of a check, such as ex2_f1 or ex8a_f2. It must be in the record of the build.
	checkNameRE = regexp.MustCompile(`^ex[0-9]+[a-z]?_[A-Za-z0-9_']+$`)
	f4LineRE    = regexp.MustCompile(`^(TAOCP/[^:]+\.lean):([0-9]+): (.*)$`)
)

// ReadFiles reads the fidelity files of the root of taocp-lean.
func ReadFiles(lean string) ([]File, error) {
	paths, err := filepath.Glob(filepath.Join(lean, "fidelity", "*.yaml"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%s has no fidelity/*.yaml", lean)
	}
	sort.Strings(paths)
	var out []File
	for _, p := range paths {
		data, err := os.ReadFile(p) // #nosec G304 -- a file of taocp-lean
		if err != nil {
			return nil, err
		}
		var f File
		if err := yaml.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		out = append(out, f)
	}
	return out, nil
}

// F4 is the result of scripts/f4.py.
type F4 struct {
	Summary  string              // the last line, such as "f4: 12 answers read, 0 problems"
	Problems map[string][]string // by file, relative to the root of taocp-lean
}

// RunF4 runs scripts/f4.py in the root of taocp-lean. The script exits with 1 when it finds a problem; that is a result, not an error.
func RunF4(lean, python string) (*F4, error) {
	script := filepath.Join("scripts", "f4.py")
	if _, err := os.Stat(filepath.Join(lean, script)); err != nil {
		return nil, err
	}
	cmd := exec.Command(python, "-I", script) // #nosec G204 -- the script of taocp-lean
	cmd.Dir = lean
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return nil, fmt.Errorf("scripts/f4.py: %v: %s", err, strings.TrimSpace(errb.String()))
	}
	r := &F4{Problems: map[string][]string{}}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if m := f4LineRE.FindStringSubmatch(line); m != nil {
			r.Problems[m[1]] = append(r.Problems[m[1]], m[3])
			continue
		}
		if strings.HasPrefix(line, "f4: ") {
			r.Summary = line
		}
	}
	if r.Summary == "" {
		return nil, fmt.Errorf("scripts/f4.py printed no summary line")
	}
	if err != nil && len(r.Problems) == 0 {
		return nil, fmt.Errorf("scripts/f4.py failed with no problem line: %s", strings.TrimSpace(errb.String()))
	}
	return r, nil
}

// Namespace returns the Lean namespace of an exercise (spec 06.8): TAOCP.S1_2_6.Ex42 for 1.2.6-42.
func Namespace(ref string) (string, error) {
	m := refRE.FindStringSubmatch(ref)
	if m == nil {
		return "", fmt.Errorf("the id %q is not the reference of an exercise, such as 1.2.6-42", ref)
	}
	return "TAOCP.S" + strings.ReplaceAll(m[1], ".", "_") + ".Ex" + m[2], nil
}

// Section returns the section of a reference: 1.2.6 for 1.2.6-42.
func Section(ref string) string {
	s, _, _ := strings.Cut(ref, "-")
	return s
}

// Kinds returns the kinds of an item: "K1, K2, K3" gives K1, K2 and K3.
func Kinds(kind string) []string {
	var out []string
	for _, k := range strings.Split(kind, ",") {
		if k = strings.TrimSpace(k); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// Run computes the checks of one item from the record of the build and the result of scripts/f4.py.
func Run(it Item, rec *blueprint.LeanRecord, f4 *F4) (blueprint.Fidelity, error) {
	ns, err := Namespace(it.ID)
	if err != nil {
		return blueprint.Fidelity{}, err
	}
	fns := "TAOCP.Fidelity." + strings.TrimPrefix(ns[:strings.LastIndex(ns, ".")], "TAOCP.")
	f := blueprint.Fidelity{Ref: it.ID, Kind: it.Kind, Lean: under(rec, ns, ".statement"), Checks: map[string]blueprint.Check{}}
	for _, id := range blueprint.FidelityChecks {
		f.Checks[id] = blueprint.Check{State: blueprint.CheckNotRun}
	}
	// F1: the statements build with no sorry, and the witnesses that the entry names are theorems of the build.
	f.Checks["F1"] = named(it.Checks["F1"], rec, fns)
	if len(f.Lean) == 0 {
		f.Checks["F1"] = blueprint.Check{State: blueprint.CheckFail, By: "lean", Note: "the record of the build has no statement " + ns + ".statement"}
	} else if bad := sorried(rec, f.Lean); len(bad) > 0 {
		f.Checks["F1"] = blueprint.Check{State: blueprint.CheckFail, By: "lean", Note: "the statement depends on sorry: " + strings.Join(bad, ", ")}
	} else if c := f.Checks["F1"]; c.State == blueprint.CheckRead {
		c.Note = "the statement builds with no sorry; the rest is an argument in words: " + c.Note
		f.Checks["F1"] = c
	} else if c.State == blueprint.CheckNA {
		// A statement with no hypotheses: the build is the check.
		f.Checks["F1"] = blueprint.Check{State: blueprint.CheckPass, By: "lean", Note: strings.TrimSpace("the statement builds with no sorry. " + c.Note)}
	}
	for _, id := range []string{"F2", "F7"} {
		if v, ok := it.Checks[id]; ok {
			f.Checks[id] = named(v, rec, fns)
		}
	}
	if _, ok := it.Checks["F7"]; !ok {
		f.Checks["F7"] = blueprint.Check{State: blueprint.CheckNA}
	}
	f.Checks["F4"] = closedForm(it, rec, ns, f4)
	f.Pass = f.Passed()
	return f, nil
}

// named reads the value of a check that the entry gives: n/a, the names of Lean theorems with a note, or a note alone.
func named(v string, rec *blueprint.LeanRecord, fns string) blueprint.Check {
	v = strings.TrimSpace(v)
	if v == "" {
		return blueprint.Check{State: blueprint.CheckNotRun}
	}
	if v == "n/a" || strings.HasPrefix(v, "n/a,") || strings.HasPrefix(v, "n/a ") {
		return blueprint.Check{State: blueprint.CheckNA, Note: strings.TrimSpace(strings.TrimLeft(strings.TrimPrefix(v, "n/a"), ","))}
	}
	var found, missing, sorry []string
	seen := map[string]bool{}
	for _, w := range wordRE.FindAllString(v, -1) {
		if seen[w] {
			continue
		}
		seen[w] = true
		d, ok := rec.Decls[fns+"."+w]
		switch {
		case ok && d.Sorry():
			sorry = append(sorry, fns+"."+w)
		case ok:
			found = append(found, fns+"."+w)
		case checkNameRE.MatchString(w):
			missing = append(missing, fns+"."+w)
		}
	}
	switch {
	case len(missing) > 0:
		return blueprint.Check{State: blueprint.CheckFail, By: "lean", Lean: found, Note: "the record of the build has no " + strings.Join(missing, ", ")}
	case len(sorry) > 0:
		return blueprint.Check{State: blueprint.CheckFail, By: "lean", Lean: append(found, sorry...), Note: "depends on sorry: " + strings.Join(sorry, ", ")}
	case len(found) > 0:
		return blueprint.Check{State: blueprint.CheckPass, By: "lean", Lean: found, Note: v}
	}
	return blueprint.Check{State: blueprint.CheckRead, By: "reader", Note: v}
}

// closedForm is F4. It applies to K3 and K4 (spec 06.6). It passes when the item has an answer and scripts/f4.py finds no problem in the file of the answer.
func closedForm(it Item, rec *blueprint.LeanRecord, ns string, f4 *F4) blueprint.Check {
	applies := false
	for _, k := range Kinds(it.Kind) {
		if k == "K3" || k == "K4" {
			applies = true
		}
	}
	if !applies {
		note := strings.TrimSpace(strings.TrimLeft(strings.TrimPrefix(strings.TrimSpace(it.Checks["F4"]), "n/a"), ","))
		if note == "" {
			note = "F4 applies to K3 and K4"
		}
		return blueprint.Check{State: blueprint.CheckNA, Note: note}
	}
	answers := under(rec, ns, ".answer")
	if len(answers) == 0 {
		return blueprint.Check{State: blueprint.CheckFail, By: "f4.py", Note: "the item is " + it.Kind + " and the record of the build has no " + ns + ".answer"}
	}
	var problems []string
	for _, a := range answers {
		for _, p := range f4.Problems[rec.Decls[a].File] {
			problems = append(problems, rec.Decls[a].File+": "+p)
		}
	}
	if len(problems) > 0 {
		return blueprint.Check{State: blueprint.CheckFail, By: "f4.py", Lean: answers, Note: strings.Join(dedupe(problems), "; ")}
	}
	return blueprint.Check{State: blueprint.CheckPass, By: "f4.py", Lean: answers, Note: strings.TrimSpace(it.Checks["F4"])}
}

// under returns the declarations ns+suffix and ns.<part>+suffix of the record, sorted.
func under(rec *blueprint.LeanRecord, ns, suffix string) []string {
	var out []string
	for name := range rec.Decls {
		if name == ns+suffix || strings.HasPrefix(name, ns+".") && strings.HasSuffix(name, suffix) && !strings.Contains(strings.TrimSuffix(strings.TrimPrefix(name, ns+"."), suffix), ".") {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func sorried(rec *blueprint.LeanRecord, names []string) []string {
	var out []string
	for _, n := range names {
		if rec.Decls[n].Sorry() {
			out = append(out, n)
		}
	}
	return out
}

func dedupe(s []string) []string {
	sort.Strings(s)
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
