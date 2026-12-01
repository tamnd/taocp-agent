package site

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
)

// kindWords says in a few words what an exercise of each kind asks, as in spec 06.
var kindWords = map[string]string{
	"K1":       "prove: show that a stated fact is true",
	"K2":       "decide: say whether a claim holds",
	"K3":       "find a value: compute a number, a set or a closed form",
	"K4":       "find an estimate: give an asymptotic form or a bound",
	"K5":       "design an algorithm: give a method for a task, often with a cost bound",
	"K6":       "write a program: write a MIX or MMIX program",
	"K7":       "analyze: find the mean, the variance or the distribution of a cost",
	"K8":       "compute by machine: find a number or an object by a large computation",
	"K9":       "research: an open problem, so no proof is claimed",
	"informal": "informal: the exercise has no formal statement, so Lean does not state it",
}

// KindText is the kind of an exercise with its meaning, for example "K3, find a value: compute a number, a set or a closed form".
func KindText(kind string) string {
	w, ok := kindWords[kind]
	if !ok {
		return kind
	}
	if kind == "informal" {
		return "Informal: " + strings.TrimPrefix(w, "informal: ")
	}
	return kind + ", " + w
}

// kindLineRE finds the kind in the docstring of a problem file of taocp-lean: "Kind: K3." or "Kind: K1 for each part."
var kindLineRE = regexp.MustCompile(`(?m)^Kind:[^\n]*?\b(K[1-9]|informal)\b`)

// leanKind returns the kind that the problem file of the statement declares, or "".
func (b *builder) leanKind(n *blueprint.Node) string {
	if b.opt.Lean == "" || b.proj.Lean == nil {
		return ""
	}
	name := n.Lean.Problem
	if name == "" && len(n.Parts) > 0 {
		name = n.Parts[0].Lean.Problem
	}
	d, ok := b.proj.Lean.Decls[name]
	if !ok || d.File == "" {
		return ""
	}
	if k, ok := b.kinds[d.File]; ok {
		return k
	}
	if b.kinds == nil {
		b.kinds = map[string]string{}
	}
	k := ""
	data, err := os.ReadFile(filepath.Join(b.opt.Lean, filepath.FromSlash(d.File))) // #nosec G304 -- a file of the taocp-lean clone
	if err == nil {
		if m := kindLineRE.FindSubmatch(data); m != nil {
			k = string(m[1])
		}
	}
	b.kinds[d.File] = k
	return k
}

// kindOf returns the kind of an exercise and where it comes from: the kind that people accepted in the map, then the Kind line of the Lean problem file, then the front matter of the solution in the handbook.
func (b *builder) kindOf(n *blueprint.Node) (kind, source string) {
	if n.ExKind != "" {
		return n.ExKind, "accepted in the map"
	}
	if k := b.leanKind(n); k != "" {
		return k, "from the Lean problem file"
	}
	if w := b.solutions[n.Ref]; w != nil && w.Kind != "" {
		return w.Kind, "from the written solution"
	}
	return "", ""
}
