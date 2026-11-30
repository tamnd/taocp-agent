package book

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tamnd/taocp-agent/blueprint"
)

// The fixture files are written for the test. Their text is not from the book. The word "zebrafinch" marks the text, so the test can check that no text reaches a node.
const marker = "zebrafinch"

// exercise writes an exercise file with the front matter of the corpus.
func exercise(t *testing.T, root, dir, sec, file, volume, number, rating, body string) {
	t.Helper()
	fm := "---\nsection: \"" + sec + "\"\nsection_title: \"A title\"\nchapter: 1\nvolume: " + volume +
		"\nbook_pages: \"11–20\"\nexercise: " + number + "\nexercise_occurrence: 1\nexercise_occurrence_count: 1\nrating: \"" + rating +
		"\"\ncategory: \"medium\"\nrecommended: true\n---\n"
	write(t, filepath.Join(root, "content", dir, "exercises", sec, file), fm+"**"+number+".** ["+rating+"] "+body+" "+marker+".\n")
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fixture builds a small book repository with one case for each defect of spec 07.1.
func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range Dirs {
		if err := os.MkdirAll(filepath.Join(root, "content", d.Dir, "exercises"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, "content", "vol1", "08_1_2_6_a_section.md"), "---\nsection: \"1.2.6\"\ntitle: \"A section\"\nbook_pages: \"53–74\"\nvolume: 1\n---\n"+
		"# 1.2.6. A section\n\nSome "+marker+" text.\n$$a = b \\tag{1}$$\n$$c = d \\eqno(3)$$\n$$c = d \\tag{3}$$\n"+
		"**Algorithm E** (*A name*). Steps of "+marker+".\n**Theorem A.** A claim.\n\n## Exercises\n\n$$x \\tag{9}$$\n**Theorem B.** Not an item.\n")
	write(t, filepath.Join(root, "content", "vol1", "20_2_1_other.md"), "---\nsection: \"2.1\"\nbook_pages: \"232\"\n---\n$$y \\tag{1}$$\n")
	exercise(t, root, "vol1", "1.2.1", "14.md", "1", "14", "50", "A hard one.")
	exercise(t, root, "vol1", "1.2.6", "01.md", "1", "1", "M20", "Plain.")
	exercise(t, root, "vol1", "1.2.6", "02.md", "1", "2", "10", "Use exercise 1, Eqs. (3) and (1), and Algorithm E; see also exercise 5 and Theorem 2.3Z.")
	exercise(t, root, "vol1", "1.2.6", "05.md", "1", "5", "HM46", "See the previous exercise.")
	exercise(t, root, "vol1", "frontmatter", "01.md", "1", "1", "M45", "A sample.")
	exercise(t, root, "vol2", "3.3.1", "19.md", "1", "19", `HM\\infty`, "Compare exercise 1.2.6-2 and Eq. 1.2.6-(1).")
	exercise(t, root, "vol2", "3.3.3", "26.md", "1", "26", "M91", "Bad rating.")
	exercise(t, root, "vol4a", "frontmatter", "03.md", "4", "3", "20", "Opening.")
	exercise(t, root, "vol4b", "frontmatter", "02.md", "4", "2", "M21", "See exercise 1.")
	exercise(t, root, "vol4b", "frontmatter", "01.md", "4", "1", "M10", "First.")
	return root
}

func byRef(ix *Index) map[string]*blueprint.Node {
	m := map[string]*blueprint.Node{}
	for _, n := range ix.Nodes {
		m[n.Ref] = n
	}
	return m
}

func TestRun(t *testing.T) {
	root := fixture(t)
	ix, err := Run(root, nil, Options{Text: []string{"1.2"}})
	if err != nil {
		t.Fatal(err)
	}
	m := byRef(ix)
	var refs []string
	for _, n := range ix.Nodes {
		refs = append(refs, n.Ref)
	}
	want := []string{
		"V1-NE-1", "1.2.1-14", "Theorem 1.2.6A", "Algorithm 1.2.6E", "1.2.6-(1)", "1.2.6-(2)", "1.2.6-(3)", "1.2.6-1", "1.2.6-2", "1.2.6-5",
		"3.3.1-19", "3.3.3-26", "7-3", "MPR-1", "MPR-2",
	}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("refs:\n got %q\nwant %q", refs, want)
	}

	// Defect 1: the volume comes from the directory.
	if n := m["3.3.1-19"]; n.Volume != "2" {
		t.Errorf("3.3.1-19 volume %q, want 2", n.Volume)
	}
	// Defect 2: front matter exercises.
	for ref, want := range map[string][2]string{"V1-NE-1": {"1", "V1-NE"}, "7-3": {"4A", "7"}, "MPR-2": {"4B", "MPR"}} {
		if n := m[ref]; n == nil || n.Volume != want[0] || n.Section != want[1] {
			t.Errorf("%s: %+v, want volume %s section %s", ref, n, want[0], want[1])
		}
	}
	// Defects 3 and 4: a rating that does not parse or is above 50 goes to rating_raw.
	for ref, raw := range map[string]string{"3.3.1-19": `HM\infty`, "3.3.3-26": "M91"} {
		n := m[ref]
		if n.Rating != "" || n.RatingRaw != raw || !n.HasFlag("rating-check") {
			t.Errorf("%s: rating %q raw %q flags %v", ref, n.Rating, n.RatingRaw, n.Flags)
		}
	}
	// Defect 5: a rating of 46 or more stays, with the flag.
	for _, ref := range []string{"1.2.1-14", "1.2.6-5"} {
		if n := m[ref]; n.Rating == "" || !n.HasFlag("rating-check") {
			t.Errorf("%s: rating %q flags %v", ref, n.Rating, n.Flags)
		}
	}
	if n := m["1.2.6-1"]; n.Rating != "M20" || len(n.Flags) != 0 || n.Pages != "11 to 20" || !n.Recommended || n.Printing != "V1 3rd ed." {
		t.Errorf("1.2.6-1: %+v", n)
	}
	if n := m["1.2.6-(2)"]; n.Kind != "equation" || n.Number != 2 || n.Pages != "53 to 74" {
		t.Errorf("1.2.6-(2): %+v", n)
	}

	// The uses edges go backward only, to nodes of the map.
	uses := func(ref string) []string {
		var out []string
		for _, u := range m[ref].Uses {
			for _, n := range ix.Nodes {
				if n.Tag == u {
					out = append(out, n.Ref)
				}
			}
		}
		return out
	}
	for ref, want := range map[string][]string{
		"1.2.6-2":  {"1.2.6-1", "1.2.6-(3)", "1.2.6-(1)", "Algorithm 1.2.6E"},
		"1.2.6-5":  nil,
		"3.3.1-19": {"1.2.6-2", "1.2.6-(1)"},
		"MPR-2":    {"MPR-1"},
		"V1-NE-1":  nil,
	} {
		if got := uses(ref); !reflect.DeepEqual(got, want) {
			t.Errorf("%s uses %q, want %q", ref, got, want)
		}
	}

	var defects []string
	for _, d := range ix.Defects {
		defects = append(defects, d.String())
	}
	all := strings.Join(defects, "\n")
	for _, s := range []string{
		"content/vol2/exercises/3.3.1/19.md: 3.3.1-19: the file says volume 1",
		`content/vol2/exercises/3.3.1/19.md: 3.3.1-19: the rating HM\infty is not`,
		"content/vol2/exercises/3.3.3/26.md: 3.3.3-26: the rating M91 is not",
		"content/vol1/exercises/1.2.1/14.md: 1.2.1-14: the rating 50 is 46 or more",
		"content/vol4b/exercises/frontmatter: 2 front matter exercises are mapped to MPR-n",
		"content/vol1/08_1_2_6_a_section.md: the equations (2) of Section 1.2.6",
	} {
		if !strings.Contains(all, s) {
			t.Errorf("no defect %q in\n%s", s, all)
		}
	}
	if strings.Contains(all, "vol4a/exercises/frontmatter/03.md: 7-3: the file says") {
		t.Error("volume 4 of Volume 4A is not a defect")
	}
}

func TestWriteHasNoText(t *testing.T) {
	root := fixture(t)
	ix, err := Run(root, nil, Options{Text: []string{"1.2"}})
	if err != nil {
		t.Fatal(err)
	}
	content := t.TempDir()
	dir := filepath.Join(content, "blueprint", "nodes")
	r, err := Write(dir, ix.Nodes)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != len(ix.Nodes) || r.Changed != 0 {
		t.Fatalf("first write: %+v", r)
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if s := string(b); strings.Contains(s, marker) || strings.ContainsAny(s, "–—") {
			t.Errorf("%s has text of the book or a dash:\n%s", f.Name(), s)
		}
	}
	p, err := blueprint.Load(content)
	if err != nil {
		t.Fatal(err)
	}
	if probs := p.Check(); len(probs) > 0 {
		t.Fatalf("the map has problems: %q", probs)
	}

	// A second run keeps the tags and the work of people, and writes nothing new.
	old := p.Nodes
	var ex *blueprint.Node
	for _, n := range old {
		if n.Ref == "1.2.6-1" {
			ex = n
		}
	}
	ex.Summary, ex.ExKind, ex.Title = "A sum in closed form.", "K3", "A sum"
	if _, err := Write(dir, []*blueprint.Node{ex}); err != nil {
		t.Fatal(err)
	}
	ix2, err := Run(root, old, Options{Text: []string{"1.2"}})
	if err != nil {
		t.Fatal(err)
	}
	r, err = Write(dir, ix2.Nodes)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 0 || r.Changed != 0 || r.Same != len(ix2.Nodes) {
		t.Fatalf("second write: %+v", r)
	}
	n := byRef(ix2)["1.2.6-1"]
	if n.Tag != ex.Tag || n.Summary != "A sum in closed form." || n.ExKind != "K3" || n.Title != "A sum" {
		t.Errorf("the merge lost work: %+v", n)
	}
}

func TestRunKeepsOldTag(t *testing.T) {
	root := fixture(t)
	old := []*blueprint.Node{{Tag: "TA00000001", Ref: "1.2.6-(1)"}, {Tag: Tag("1.2.6-1", 0), Ref: "a-renamed-item", Aliases: []string{"x"}}}
	ix, err := Run(root, old, Options{Text: []string{"1.2"}})
	if err != nil {
		t.Fatal(err)
	}
	m := byRef(ix)
	if m["1.2.6-(1)"].Tag != "TA00000001" {
		t.Errorf("old tag lost: %s", m["1.2.6-(1)"].Tag)
	}
	if got := m["1.2.6-1"].Tag; got != Tag("1.2.6-1", 1) {
		t.Errorf("a taken tag is not salted: %s", got)
	}
}

func TestRunRefusesADuplicate(t *testing.T) {
	root := fixture(t)
	exercise(t, root, "vol1", "1.2.6", "001.md", "1", "1", "10", "Again.")
	if _, err := Run(root, nil, Options{}); err == nil || !strings.Contains(err.Error(), "the same reference 1.2.6-1") {
		t.Fatalf("err = %v", err)
	}
}

func TestTag(t *testing.T) {
	a := Tag("1.2.6-42", 0)
	if a != Tag("1.2.6-42", 0) || a == Tag("1.2.6-42", 1) || a == Tag("1.2.6-43", 0) {
		t.Fatal("Tag is not stable or not distinct")
	}
	if len(a) != 10 || strings.ContainsAny(a[2:], "ILOU") {
		t.Fatalf("bad tag %s", a)
	}
}

func TestRefs(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"Use exercises 3, 4 and 7.", []string{"1.2-3", "1.2-4", "1.2-7"}},
		{"See exercises 3–5.", []string{"1.2-3", "1.2-4", "1.2-5"}},
		{"See exercise 2.3.4.4–21 or exercise MPR-61.", []string{"2.3.4.4-21", "MPR-61"}},
		{"As in exercise 1.2.3, nothing.", nil},
		{"The previous two exercises.", []string{"1.2-9", "1.2-8"}},
		{"Prove Eqs. (21) and (19), not P(1). Eq. 1.2.6--(5).", []string{"1.2-(21)", "1.2-(19)", "1.2.6-(5)"}},
		{"Modify Algorithm T and Algorithm 1.1E; Theorem A.", []string{"Algorithm 1.2T", "Algorithm 1.1E", "Theorem 1.2A"}},
	} {
		if got := Refs(c.text, "1.2", 10); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Refs(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

func TestPages(t *testing.T) {
	for in, want := range map[string]string{"11–20": "11 to 20", "i–xviii": "i to xviii", "232": "232", "5--7": "5 to 7"} {
		if got := pages(in); got != want {
			t.Errorf("pages(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunUnnumberedAndLaws(t *testing.T) {
	root := fixture(t)
	write(t, filepath.Join(root, "content", "vol1", "06_1_2_4_laws.md"), "---\nsection: \"1.2.4\"\nbook_pages: \"39–50\"\n---\n"+
		"**Law A.** A rule of "+marker+".\n**Law B.** Another.\n\n## Exercises\n")
	exercise(t, root, "vol1", "1.2.4", "17.md", "1", "17", "M15", "Prove Law A and half of Law 1.2.4B.")
	opt := Options{Text: []string{"1.2"}, Unnumbered: []Unnumbered{
		{Ref: "1.2.6-def-coefficient", Title: "The binomial coefficient", Summary: "A definition in our words."},
		{Ref: "1.2.6-anal-algE", Title: "The cost of Algorithm 1.2.6E", Uses: []string{"Algorithm 1.2.6E", "1.2.6-(1)"}},
		{Ref: "2.1-ex-sample", Title: "A sample of Section 2.1"},
	}}
	ix, err := Run(root, nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	m := byRef(ix)
	for ref, kind := range map[string]string{"Law 1.2.4A": "theorem", "Law 1.2.4B": "theorem", "1.2.6-def-coefficient": "definition", "1.2.6-anal-algE": "analysis", "2.1-ex-sample": "example"} {
		if n := m[ref]; n == nil || n.Kind != kind {
			t.Errorf("%s: %+v, want kind %s", ref, n, kind)
		}
	}
	if n := m["1.2.6-def-coefficient"]; n.Volume != "1" || n.Section != "1.2.6" || n.Pages != "53 to 74" || n.Summary == "" || n.Printing != "V1 3rd ed." {
		t.Errorf("1.2.6-def-coefficient: %+v", n)
	}
	if n := m["2.1-ex-sample"]; n.Section != "2.1" || n.Pages != "232" {
		t.Errorf("2.1-ex-sample: %+v", n)
	}
	if got, want := m["1.2.6-anal-algE"].Uses, []string{m["Algorithm 1.2.6E"].Tag, m["1.2.6-(1)"].Tag}; !reflect.DeepEqual(got, want) {
		t.Errorf("1.2.6-anal-algE uses %v, want %v", got, want)
	}
	if got, want := m["1.2.4-17"].Uses, []string{m["Law 1.2.4A"].Tag, m["Law 1.2.4B"].Tag}; !reflect.DeepEqual(got, want) {
		t.Errorf("1.2.4-17 uses %v, want %v", got, want)
	}

	for _, bad := range []Unnumbered{
		{Ref: "1.2.6-lemma-x", Title: "A short kind that is not in the list"},
		{Ref: "1.2.6-def-coefficient", Title: ""},
		{Ref: "9.9-def-x", Title: "A section with no file"},
		{Ref: "1.2.6-thm-x", Title: "A use that is not in the map", Uses: []string{"Theorem 1.2.6Z"}},
	} {
		if _, err := Run(root, nil, Options{Text: []string{"1.2"}, Unnumbered: []Unnumbered{bad}}); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
}

func TestLoadUnnumbered(t *testing.T) {
	dir := t.TempDir()
	if list, err := LoadUnnumbered(filepath.Join(dir, "none.yaml")); err != nil || list != nil {
		t.Fatalf("a missing file: %v %v", list, err)
	}
	p := filepath.Join(dir, "unnumbered.yaml")
	write(t, p, "- ref: 1.1-def-algorithm\n  title: The definition of an algorithm\n  uses: [Algorithm 1.1E]\n")
	list, err := LoadUnnumbered(p)
	if err != nil || len(list) != 1 || list[0].Ref != "1.1-def-algorithm" || len(list[0].Uses) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	write(t, p, "- ref: 1.1-def-algorithm\n  kind: definition\n")
	if _, err := LoadUnnumbered(p); err == nil {
		t.Error("an unknown key is not an error")
	}
}

func TestTexts(t *testing.T) {
	root := fixture(t)
	m, err := Texts(root, []string{"1.2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 4 || !strings.Contains(m["1.2.6-2"], "Use exercise 1") || m["3.3.1-19"] != "" {
		t.Errorf("%v", m)
	}
}
