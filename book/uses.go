package book

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
)

// The patterns of the references in the text of an exercise, spec 03.8. A dash is a hyphen, an en dash or two hyphens.
var (
	exerciseKey = regexp.MustCompile(`(?i)\bexercises?\s+`)
	exerciseRef = regexp.MustCompile(`^(?:(MPR|[0-9]+(?:\.[0-9]+)+)\s*(?:--|–|-)\s*)?([0-9]+)(?:\s*(?:--|–|-)\s*([0-9]+))?`)
	previousRE  = regexp.MustCompile(`(?i)\b(?:previous|preceding) (two |three )?exercises?\b`)
	equationKey = regexp.MustCompile(`(?:\bEqs?\.|(?i:\bequations?|\bformulas?|\bidentit(?:y|ies)|\brelations?))\s*`)
	equationRef = regexp.MustCompile(`^(?:([0-9]+(?:\.[0-9]+)+)\s*(?:--|–|-)\s*)?\(([0-9]+)\)`)
	crossEqRE   = regexp.MustCompile(`\b([0-9]+(?:\.[0-9]+)+)\s*(?:--|–|-)\s*\(([0-9]+)\)`)
	headRefRE   = regexp.MustCompile(`\b(Algorithm|Program|Theorem|Lemma|Corollary|Law)\s+([0-9]+(?:\.[0-9]+)*)?([A-Z])\b`)
	separator   = regexp.MustCompile(`^\s*(?:,\s*(?:and|or)\s+|,\s*|and\s+|or\s+)`)
)

// uses adds the uses edges of each exercise. An edge goes only backward, to a node that comes earlier in the book, so the map has no cycle. A reference to an item that is not in the map is dropped. An item that the book does not number gets the edges of its list, and a reference of the list that is not in the map is an error.
func (ix *Index) uses(items []*item, byRef map[string]*item) error {
	for _, it := range items {
		for _, ref := range it.uses {
			t := byRef[ref]
			if t == nil || t == it {
				return fmt.Errorf("%s: %s uses %s, which is not an item of the book", it.path, it.node.Ref, ref)
			}
			if !has(it.node.Uses, t.node.Tag) {
				it.node.Uses = append(it.node.Uses, t.node.Tag)
			}
		}
	}
	for _, it := range items {
		n := it.node
		if n.Kind != "exercise" || it.text == "" || strings.HasSuffix(n.Section, "-NE") {
			continue
		}
		for _, ref := range Refs(it.text, n.Section, n.Number) {
			t := byRef[ref]
			if t == nil || t == it || !blueprint.Less(t.node, n) || has(n.Uses, t.node.Tag) {
				continue
			}
			n.Uses = append(n.Uses, t.node.Tag)
		}
	}
	return nil
}

// Refs returns the references that the text of exercise number of section sec cites, in the order of the text. Each one is a reference of the map: "1.2.6-42", "1.2.6-(21)", "Algorithm 1.2.1E".
func Refs(text, sec string, number int) []string {
	var out []string
	add := func(r string) {
		for _, o := range out {
			if o == r {
				return
			}
		}
		out = append(out, r)
	}
	exRef := func(s string, k int) string {
		if s == "" {
			s = sec
		}
		return s + "-" + strconv.Itoa(k)
	}
	for _, m := range exerciseKey.FindAllStringIndex(text, -1) {
		list(text[m[1]:], exerciseRef, func(g []string) {
			a, _ := strconv.Atoi(g[2])
			if g[3] == "" {
				add(exRef(g[1], a))
				return
			}
			b, _ := strconv.Atoi(g[3])
			if g[1] == "" && a < b && b-a <= 20 {
				for k := a; k <= b; k++ {
					add(exRef("", k))
				}
			}
		})
	}
	for _, m := range previousRE.FindAllStringSubmatch(text, -1) {
		k := 1
		switch strings.TrimSpace(m[1]) {
		case "two":
			k = 2
		case "three":
			k = 3
		}
		for i := 1; i <= k && number-i > 0; i++ {
			add(exRef("", number-i))
		}
	}
	eqRef := func(s, k string) string {
		if s == "" {
			s = sec
		}
		return s + "-(" + k + ")"
	}
	for _, m := range equationKey.FindAllStringIndex(text, -1) {
		list(text[m[1]:], equationRef, func(g []string) { add(eqRef(g[1], g[2])) })
	}
	for _, g := range crossEqRE.FindAllStringSubmatch(text, -1) {
		add(eqRef(g[1], g[2]))
	}
	for _, g := range headRefRE.FindAllStringSubmatch(text, -1) {
		s := g[2]
		if s == "" {
			s = sec
		}
		add(g[1] + " " + s + g[3])
	}
	return out
}

// list reads a list of references at the start of s, such as "3, 4 and 7" or "(21) and (19)", and calls f with the groups of each one.
func list(s string, re *regexp.Regexp, f func([]string)) {
	for {
		g := re.FindStringSubmatchIndex(s)
		if g == nil {
			return
		}
		end := g[1]
		// A number followed by a dot and a digit is a section number with no item, such as "exercise 1.2.3" with no dash.
		if end+1 < len(s) && s[end] == '.' && s[end+1] >= '0' && s[end+1] <= '9' {
			return
		}
		groups := make([]string, len(g)/2)
		for i := range groups {
			if g[2*i] >= 0 {
				groups[i] = s[g[2*i]:g[2*i+1]]
			}
		}
		f(groups)
		s = s[end:]
		sep := separator.FindStringIndex(s)
		if sep == nil {
			return
		}
		s = s[sep[1]:]
	}
}
