// Package book indexes the private book repository tamnd/taocp-book and makes the nodes of the map, spec 07.1 and 08.4 flow 1.
//
// The indexer reads the front matter of the exercise files and the markers of the section files: the equation numbers, and the headings of the algorithms and theorems. It writes no text of the book. A node holds a reference, a kind, a title in the words of the project, the volume, the section, the number, the rating, the pages and the uses edges that it finds by pattern (spec 03.8).
package book

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
	"go.yaml.in/yaml/v3"
)

// Dirs are the volume directories of content/ in the book repository, with the volume of the map. Fascicle 6 (vol4f6) is not indexed: its sections are also in Volume 4B, and an exercise is a node once (spec 07.5 rule 5).
var Dirs = []struct{ Dir, Volume string }{
	{"vol1", "1"}, {"vol2", "2"}, {"vol3", "3"}, {"vol4a", "4A"}, {"vol4b", "4B"},
}

// Printings are the editions of the volumes, spec 07.3. The printing of each PDF is not read yet (Q-10).
var Printings = map[string]string{
	"1":  "V1 3rd ed.",
	"2":  "V2 3rd ed.",
	"3":  "V3 2nd ed.",
	"4A": "V4A 1st ed.",
	"4B": "V4B 1st ed.",
}

// Defect is a defect of the corpus. The indexer fixes it or flags the node, and prints the file path.
type Defect struct {
	Path string // the path of the file, relative to the book repository
	Ref  string
	Text string
}

func (d Defect) String() string {
	if d.Ref == "" {
		return d.Path + ": " + d.Text
	}
	return d.Path + ": " + d.Ref + ": " + d.Text
}

// Index is the result of a run: the nodes in the order of the book, and the defects.
type Index struct {
	Nodes   []*blueprint.Node
	Defects []Defect

	secs map[string]secInfo // the section files of the book, by section number
}

// secInfo is what the indexer knows of a section file: the volume, the pages and the path.
type secInfo struct {
	volume, pages, path string
}

// Options are the options of a run.
type Options struct {
	// Text lists the sections whose text items (equations, algorithms, theorems, laws) are indexed, with their subsections. An empty list indexes no text item.
	Text []string
	// Unnumbered lists the items that the book does not number, spec 07.5: definitions, named principles, analyses and examples. A person writes the list in the words of the project, in blueprint/unnumbered.yaml of the content repository.
	Unnumbered []Unnumbered
	// UnnumberedPath is the path of the list, for the messages.
	UnnumberedPath string
}

// Unnumbered is one item that the book does not number. Its reference is <section>-<short kind>-<name>, spec 07.5.
type Unnumbered struct {
	Ref     string   `yaml:"ref"`
	Title   string   `yaml:"title"`
	Summary string   `yaml:"summary,omitempty"`
	Uses    []string `yaml:"uses,omitempty"` // references of the map, such as Algorithm 1.1E
}

// ShortKinds are the short kinds of the reference of an item that the book does not number, with the kind of its node, spec 07.5.
var ShortKinds = map[string]string{"def": "definition", "thm": "theorem", "anal": "analysis", "ex": "example"}

// UnnumberedRE is the form of the reference of an item that the book does not number: the section, the short kind and a name of letters, digits and hyphens.
var UnnumberedRE = regexp.MustCompile(`^([1-7](?:\.[0-9]+)*)-(def|thm|anal|ex)-([A-Za-z0-9]+(?:-[A-Za-z0-9]+)*)$`)

// LoadUnnumbered reads the list of the items that the book does not number. A missing file is an empty list.
func LoadUnnumbered(path string) ([]Unnumbered, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- a file of the content repository
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Unnumbered
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&list); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return list, nil
}

var (
	ratingRE     = regexp.MustCompile(`^(HM|M)?([0-4][0-9]|50)$`)
	tagRE        = regexp.MustCompile(`\\tag\{([0-9]+)\}`)
	eqnoRE       = regexp.MustCompile(`\\eqno\s*\{?\(([0-9]+)\)\}?`)
	headingRE    = regexp.MustCompile(`^\*\*(Algorithm|Program|Theorem|Lemma|Corollary|Law) ([A-Z])\b`)
	exercisesRE  = regexp.MustCompile(`(?i)^#+\s*exercises\s*$`)
	sectionFile  = regexp.MustCompile(`^[0-9]+_.*\.md$`)
	exerciseFile = regexp.MustCompile(`^[0-9]+\.md$`)
)

// Run reads the book repository at root and returns the nodes and the defects. old are the nodes of the map today: a node keeps its tag, and the fields that a person wrote.
func Run(root string, old []*blueprint.Node, opt Options) (*Index, error) {
	ix := &Index{secs: map[string]secInfo{}}
	var items []*item
	for _, d := range Dirs {
		dir := filepath.Join(root, "content", d.Dir)
		if _, err := os.Stat(dir); err != nil {
			return nil, err
		}
		ex, err := ix.exercises(root, d.Dir, d.Volume)
		if err != nil {
			return nil, err
		}
		items = append(items, ex...)
		tx, err := ix.text(root, d.Dir, d.Volume, opt.Text)
		if err != nil {
			return nil, err
		}
		items = append(items, tx...)
	}
	un, err := ix.unnumbered(opt)
	if err != nil {
		return nil, err
	}
	items = append(items, un...)
	byRef := map[string]*item{}
	for _, it := range items {
		if o, dup := byRef[it.node.Ref]; dup {
			return nil, fmt.Errorf("%s and %s have the same reference %s; an item is a node once", o.path, it.path, it.node.Ref)
		}
		byRef[it.node.Ref] = it
	}
	ix.tags(items, old)
	if err := ix.uses(items, byRef); err != nil {
		return nil, err
	}
	ix.merge(items, old)
	for _, it := range items {
		ix.Nodes = append(ix.Nodes, it.node)
	}
	blueprint.SortNodes(ix.Nodes)
	return ix, nil
}

// item is a node with the private facts that the indexer needs: the file it came from and the text it scans for references. The text never leaves this package.
type item struct {
	node *blueprint.Node
	path string
	text string
	uses []string // the references that a person listed, for an item that the book does not number
}

func (ix *Index) defect(path, ref, format string, args ...any) {
	ix.Defects = append(ix.Defects, Defect{Path: path, Ref: ref, Text: fmt.Sprintf(format, args...)})
}

// exercises reads content/<dir>/exercises/<section>/<n>.md.
func (ix *Index) exercises(root, dir, volume string) ([]*item, error) {
	base := filepath.Join(root, "content", dir, "exercises")
	secs, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var out []*item
	for _, s := range secs {
		if !s.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(base, s.Name()))
		if err != nil {
			return nil, err
		}
		count := 0
		for _, f := range files {
			if f.IsDir() || !exerciseFile.MatchString(f.Name()) {
				continue
			}
			p := filepath.Join(base, s.Name(), f.Name())
			rel, _ := filepath.Rel(root, p)
			it, err := ix.exercise(p, filepath.ToSlash(rel), volume)
			if err != nil {
				return nil, err
			}
			out = append(out, it)
			count++
		}
		if s.Name() == "frontmatter" && count > 0 {
			prefix := frontPrefix(volume)
			ix.defect(filepath.ToSlash(filepath.Join("content", dir, "exercises", "frontmatter")), "", "%d front matter exercises are mapped to %s-n", count, prefix)
		}
	}
	return out, nil
}

// frontPrefix is the reference prefix of the front matter exercises of a volume, spec 07.1 defect 2 and 07.5.
func frontPrefix(volume string) string {
	switch volume {
	case "4A":
		return "7"
	case "4B":
		return "MPR"
	}
	return "V" + volume + "-NE"
}

func (ix *Index) exercise(path, rel, volume string) (*item, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- a file of the private book repository
	if err != nil {
		return nil, err
	}
	fm, body, ok := front(string(data))
	if !ok {
		return nil, fmt.Errorf("%s: no front matter", rel)
	}
	num, err := strconv.Atoi(fm["exercise"])
	if err != nil || num <= 0 {
		return nil, fmt.Errorf("%s: the exercise number %q is not a positive number", rel, fm["exercise"])
	}
	section := fm["section"]
	if section == "frontmatter" {
		section = frontPrefix(volume)
	}
	n := &blueprint.Node{
		Ref:         section + "-" + strconv.Itoa(num),
		Kind:        "exercise",
		Volume:      volume,
		Section:     section,
		Number:      num,
		Recommended: fm["recommended"] == "true",
		Pages:       pages(fm["book_pages"]),
		Printing:    Printings[volume],
	}
	n.Title = "Exercise " + n.Ref
	if strings.HasSuffix(section, "-NE") {
		n.Title = "Sample exercise " + strconv.Itoa(num) + " of the notes on the exercises of Volume " + volume
	}
	if v := fm["volume"]; v != "" && v != volume && v != strings.TrimRight(volume, "AB") {
		ix.defect(rel, n.Ref, "the file says volume %s; the volume is %s, from the directory", v, volume)
	}
	ix.rating(rel, n, fm["rating"])
	return &item{node: n, path: rel, text: body}, nil
}

// rating sets the rating of an exercise, spec 07.1 defects 3 to 5. A rating that does not parse, or that is above 50, goes to rating_raw. A rating of 46 or more is kept, and it is read again. Each of these gets the flag rating-check.
func (ix *Index) rating(rel string, n *blueprint.Node, r string) {
	if r == "" {
		ix.defect(rel, n.Ref, "the exercise has no rating")
		n.RatingRaw = "none"
		n.Flags = append(n.Flags, "rating-check")
		return
	}
	m := ratingRE.FindStringSubmatch(r)
	if m == nil {
		ix.defect(rel, n.Ref, "the rating %s is not a rating from 00 to 50; it is read again from the PDF", r)
		n.RatingRaw = r
		n.Flags = append(n.Flags, "rating-check")
		return
	}
	n.Rating = r
	if v, _ := strconv.Atoi(m[2]); v >= 46 {
		ix.defect(rel, n.Ref, "the rating %s is 46 or more; it is read again from the PDF before the node gets kind K9", r)
		n.Flags = append(n.Flags, "rating-check")
	}
}

// pages writes a page range with "to", not with a dash.
func pages(s string) string {
	s = strings.TrimSpace(s)
	for _, d := range []string{"–", "—", "--", "-"} {
		if a, b, ok := strings.Cut(s, d); ok {
			return strings.TrimSpace(a) + " to " + strings.TrimSpace(b)
		}
	}
	return s
}

// text reads the section files content/<dir>/NN_<section>.md of the sections in want, and makes a node for each numbered equation, algorithm, program and theorem before the exercises.
func (ix *Index) text(root, dir, volume string, want []string) ([]*item, error) {
	base := filepath.Join(root, "content", dir)
	files, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var out []*item
	for _, f := range files {
		if f.IsDir() || !sectionFile.MatchString(f.Name()) {
			continue
		}
		p := filepath.Join(base, f.Name())
		data, err := os.ReadFile(p) // #nosec G304 -- a file of the private book repository
		if err != nil {
			return nil, err
		}
		fm, body, ok := front(string(data))
		if !ok {
			continue
		}
		rel := filepath.ToSlash(filepath.Join("content", dir, f.Name()))
		if sec := fm["section"]; sec != "" {
			if _, dup := ix.secs[sec]; !dup {
				ix.secs[sec] = secInfo{volume: volume, pages: pages(fm["book_pages"]), path: rel}
			}
		}
		if !inSections(fm["section"], want) {
			continue
		}
		out = append(out, ix.items(rel, volume, fm, body)...)
	}
	return out, nil
}

func inSections(s string, want []string) bool {
	for _, w := range want {
		if s == w || strings.HasPrefix(s, w+".") {
			return true
		}
	}
	return false
}

func (ix *Index) items(rel, volume string, fm map[string]string, body string) []*item {
	sec := fm["section"]
	pg := pages(fm["book_pages"])
	var out []*item
	add := func(n *blueprint.Node) {
		n.Volume, n.Section, n.Pages, n.Printing = volume, sec, pg, Printings[volume]
		out = append(out, &item{node: n, path: rel})
	}
	eqs := map[int]bool{}
	maxEq := 0
	letters := map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		if exercisesRE.MatchString(strings.TrimSpace(line)) {
			break
		}
		if m := headingRE.FindStringSubmatch(line); m != nil {
			word, letter := m[1], m[2]
			ref := word + " " + sec + letter
			if letters[ref] {
				continue
			}
			letters[ref] = true
			kind := strings.ToLower(word)
			if word == "Lemma" || word == "Corollary" || word == "Law" {
				kind = "theorem"
			}
			add(&blueprint.Node{Ref: ref, Kind: kind, Letter: letter, Title: ref})
		}
		for _, re := range []*regexp.Regexp{tagRE, eqnoRE} {
			for _, m := range re.FindAllStringSubmatch(line, -1) {
				k, _ := strconv.Atoi(m[1])
				if k <= 0 || eqs[k] {
					continue
				}
				eqs[k] = true
				maxEq = max(maxEq, k)
			}
		}
	}
	// Knuth numbers the equations of a section from 1 with no gap. A number with no marker in the text is an OCR loss, and the equation is still a node.
	var lost []string
	for k := 1; k <= maxEq; k++ {
		if !eqs[k] {
			lost = append(lost, "("+strconv.Itoa(k)+")")
		}
		add(&blueprint.Node{Ref: sec + "-(" + strconv.Itoa(k) + ")", Kind: "equation", Number: k, Title: "Equation (" + strconv.Itoa(k) + ") of Section " + sec})
	}
	if len(lost) > 0 {
		ix.defect(rel, "", "the equations %s of Section %s have no number marker in the text; the nodes are made from the numbering", strings.Join(lost, ", "), sec)
	}
	return out
}

// unnumbered makes a node for each item of the list of the items that the book does not number. The section must have a file in the book. The node has the volume and the pages of the section file, and the title, the summary and the uses of the list.
func (ix *Index) unnumbered(opt Options) ([]*item, error) {
	var out []*item
	path := opt.UnnumberedPath
	if path == "" {
		path = "blueprint/unnumbered.yaml"
	}
	for i, u := range opt.Unnumbered {
		m := UnnumberedRE.FindStringSubmatch(u.Ref)
		if m == nil {
			return nil, fmt.Errorf("%s: item %d: the reference %q is not <section>-<short kind>-<name> with a short kind def, thm, anal or ex (spec 07.5)", path, i+1, u.Ref)
		}
		if strings.TrimSpace(u.Title) == "" {
			return nil, fmt.Errorf("%s: %s has no title", path, u.Ref)
		}
		sec := m[1]
		info, ok := ix.secs[sec]
		if !ok {
			return nil, fmt.Errorf("%s: %s: the book has no file for Section %s", path, u.Ref, sec)
		}
		n := &blueprint.Node{
			Ref:      u.Ref,
			Kind:     ShortKinds[m[2]],
			Title:    u.Title,
			Volume:   info.volume,
			Section:  sec,
			Pages:    info.pages,
			Printing: Printings[info.volume],
			Summary:  u.Summary,
		}
		out = append(out, &item{node: n, path: path, uses: u.Uses})
	}
	return out, nil
}

// front splits a Markdown file into its front matter, as a map of strings, and its body.
func front(s string) (map[string]string, string, bool) {
	s = strings.TrimPrefix(s, "\uFEFF")
	if !strings.HasPrefix(s, "---\n") {
		return nil, "", false
	}
	head, body, ok := strings.Cut(s[4:], "\n---\n")
	if !ok {
		return nil, "", false
	}
	fm := map[string]string{}
	for _, line := range strings.Split(head, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		fm[strings.TrimSpace(k)] = strings.ReplaceAll(v, `\\`, `\`)
	}
	return fm, body, true
}

// crockford is the base 32 alphabet of the tags: digits and letters with no I, L, O or U.
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// Tag derives the tag of a reference: TA and the first 40 bits of the SHA-256 of the reference, in base 32. The salt n is 0, or a small number when two references give the same tag.
func Tag(ref string, n int) string {
	src := "taocp/" + ref
	if n > 0 {
		src += "#" + strconv.Itoa(n)
	}
	sum := sha256.Sum256([]byte(src))
	var v uint64
	for _, b := range sum[:5] {
		v = v<<8 | uint64(b)
	}
	out := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		out[i] = crockford[v&31]
		v >>= 5
	}
	return "TA" + string(out)
}

// tags gives each item its tag. An item whose reference or alias is in the map keeps its tag. A new item gets the derived tag, with a salt if the tag is taken.
func (ix *Index) tags(items []*item, old []*blueprint.Node) {
	byRef := map[string]string{}
	taken := map[string]bool{}
	for _, n := range old {
		taken[n.Tag] = true
		for _, r := range append([]string{n.Ref}, n.Aliases...) {
			byRef[r] = n.Tag
		}
	}
	sorted := append([]*item(nil), items...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].node.Ref < sorted[j].node.Ref })
	for _, it := range sorted {
		if t, ok := byRef[it.node.Ref]; ok {
			it.node.Tag = t
		}
	}
	for _, it := range sorted {
		if it.node.Tag != "" {
			continue
		}
		for n := 0; ; n++ {
			if t := Tag(it.node.Ref, n); !taken[t] {
				it.node.Tag = t
				taken[t] = true
				break
			}
		}
	}
}

// merge keeps the work of people. For a node that is in the map, a field that is set stays as it is, the uses are joined, and the flags are kept.
func (ix *Index) merge(items []*item, old []*blueprint.Node) {
	byTag := map[string]*blueprint.Node{}
	for _, n := range old {
		byTag[n.Tag] = n
	}
	for _, it := range items {
		o := byTag[it.node.Tag]
		if o == nil {
			continue
		}
		n := it.node
		m := *o
		m.File, m.Status, m.Why, m.UsedBy = "", "", "", nil
		fill(&m.Kind, n.Kind)
		fill(&m.Title, n.Title)
		fill(&m.Summary, n.Summary)
		fill(&m.Volume, n.Volume)
		fill(&m.Section, n.Section)
		if m.Number == 0 {
			m.Number = n.Number
		}
		fill(&m.Letter, n.Letter)
		if m.Rating == "" && m.RatingRaw == "" {
			m.Rating, m.RatingRaw = n.Rating, n.RatingRaw
			for _, f := range n.Flags {
				if !m.HasFlag(f) {
					m.Flags = append(m.Flags, f)
				}
			}
		}
		if !m.Recommended {
			m.Recommended = n.Recommended
		}
		fill(&m.Pages, n.Pages)
		fill(&m.Printing, n.Printing)
		for _, u := range n.Uses {
			if !has(m.Uses, u) {
				m.Uses = append(m.Uses, u)
			}
		}
		it.node = &m
	}
}

func fill(dst *string, v string) {
	if *dst == "" {
		*dst = v
	}
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Result counts the files that Write made, changed and left as they were.
type Result struct {
	Added, Changed, Same int
}

// Write writes each node to dir/<tag>.yaml. A file with the same content is not written again, so a second run changes nothing.
func Write(dir string, nodes []*blueprint.Node) (Result, error) {
	var r Result
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return r, err
	}
	for _, n := range nodes {
		data, err := Marshal(n)
		if err != nil {
			return r, err
		}
		p := filepath.Join(dir, n.Tag+".yaml")
		old, err := os.ReadFile(p) // #nosec G304 -- a node file of the content repository
		switch {
		case err == nil && string(old) == string(data):
			r.Same++
			continue
		case err == nil:
			r.Changed++
		default:
			r.Added++
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return r, err
		}
	}
	return r, nil
}

// Marshal writes a node as YAML, in the order of the fields of blueprint.Node.
func Marshal(n *blueprint.Node) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Texts returns the private text of each exercise of the sections in want, with their subsections, by reference. The text is for a role that reads the book on the machine of the run (spec 14.6). It never goes into the map.
func Texts(root string, want []string) (map[string]string, error) {
	ix := &Index{secs: map[string]secInfo{}}
	out := map[string]string{}
	for _, d := range Dirs {
		items, err := ix.exercises(root, d.Dir, d.Volume)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if inSections(it.node.Section, want) {
				out[it.node.Ref] = it.text
			}
		}
	}
	return out, nil
}
