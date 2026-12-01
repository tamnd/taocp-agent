package site

import (
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
)

// ExURL is the address of the page of an exercise, for example /ex/1.2.6/42/.
func ExURL(n *blueprint.Node) string {
	return "/ex/" + strings.ToLower(n.Section) + "/" + strconv.Itoa(n.Number) + strings.ToLower(n.Letter) + "/"
}

// Written is the text of a solution of the Solutions volumes, in parts.
type Written struct {
	File     string // the path in the handbook repository
	Volume   string // the label of the Solutions volume, such as X1
	Ref      string // the reference of the exercise, such as 1.2.6-42
	Status   string // drafted, checked or reviewed
	Kind     string // the exkind of the front matter, such as K3
	Markers  string
	Task     string
	Hints    []string
	Solution string
	Check    string
	Remarks  string
}

// partNames maps a heading of a solution file to the part that it starts.
var partNames = map[string]string{
	"the task": "task", "task": "task",
	"hints": "hints", "hint": "hints",
	"solution": "solution", "the solution": "solution", "discussion": "solution", "the state of the problem": "solution",
	"check": "check", "the check": "check",
	"lean": "lean", "in lean": "lean", "the lean statement": "lean",
	"remarks": "remarks", "remark": "remarks",
}

var (
	partHeadRE = regexp.MustCompile(`^#{2,4}\s+(.*?)\s*$`)
	itemRE     = regexp.MustCompile(`^\s*(?:[0-9]+[.)]|[-*+])\s+`)
)

// parseSolution reads one file of a Solutions volume.
func parseSolution(text string) *Written {
	front, body := splitFront(text)
	w := &Written{Status: front["status"], Kind: front["exkind"], Markers: markerText(strings.Split(front["markers"], "\n"))}
	parts := map[string]*strings.Builder{}
	var cur *strings.Builder
	fence := false
	for _, ln := range strings.Split(body, "\n") {
		if strings.HasPrefix(ln, "```") || strings.HasPrefix(ln, "~~~") {
			fence = !fence
		}
		if m := partHeadRE.FindStringSubmatch(ln); m != nil && !fence {
			if name, ok := partNames[strings.ToLower(strings.TrimRight(m[1], ".:"))]; ok {
				if parts[name] == nil {
					parts[name] = &strings.Builder{}
				}
				cur = parts[name]
				continue
			}
		}
		if cur != nil {
			cur.WriteString(ln)
			cur.WriteString("\n")
		}
	}
	get := func(k string) string {
		if p := parts[k]; p != nil {
			return strings.TrimSpace(p.String())
		}
		return ""
	}
	w.Task, w.Solution, w.Check, w.Remarks = get("task"), get("solution"), get("check"), get("remarks")
	w.Hints = splitHints(get("hints"))
	if hs := front["hints"]; len(w.Hints) == 0 && hs != "" {
		if _, err := strconv.Atoi(hs); err != nil {
			w.Hints = strings.Split(hs, "\n")
		}
	}
	return w
}

// splitHints splits the Hints part into one text for each hint: the items of a list, or else the paragraphs.
func splitHints(text string) []string {
	if text == "" {
		return nil
	}
	var out []string
	var cur []string
	flush := func() {
		if s := strings.TrimSpace(strings.Join(cur, "\n")); s != "" {
			out = append(out, s)
		}
		cur = nil
	}
	lines := strings.Split(text, "\n")
	list := false
	for _, ln := range lines {
		if itemRE.MatchString(ln) {
			list = true
			break
		}
	}
	for _, ln := range lines {
		switch {
		case list && itemRE.MatchString(ln):
			flush()
			cur = append(cur, itemRE.ReplaceAllString(ln, ""))
		case !list && strings.TrimSpace(ln) == "":
			flush()
		default:
			cur = append(cur, strings.TrimPrefix(ln, "   "))
		}
	}
	flush()
	return out
}

// loadSolutions reads the files of the Solutions volumes of the handbook, by the reference of the exercise.
func loadSolutions(root string, h *HandbookData) (map[string]*Written, error) {
	out := map[string]*Written{}
	if h == nil {
		return out, nil
	}
	for _, v := range h.Volumes {
		if !v.IsSolutions() {
			continue
		}
		vdir := filepath.Join(root, "content", v.Dir)
		entries, err := os.ReadDir(vdir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			m := sectionDirRE.FindStringSubmatch(e.Name())
			if !e.IsDir() || m == nil {
				continue
			}
			section := strings.ReplaceAll(m[1], "_", ".")
			files, err := os.ReadDir(filepath.Join(vdir, e.Name()))
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				num, ok := strings.CutSuffix(f.Name(), ".md")
				if !ok || f.IsDir() || num == "intro" {
					continue
				}
				raw, err := os.ReadFile(filepath.Join(vdir, e.Name(), f.Name())) // #nosec G304 -- a file of the handbook clone
				if err != nil {
					return nil, err
				}
				w := parseSolution(string(raw))
				w.File = "content/" + v.Dir + "/" + e.Name() + "/" + f.Name()
				ref := section + "-" + num
				if fm, _ := splitFront(string(raw)); fm["ref"] != "" {
					ref = fm["ref"]
				}
				w.Volume, w.Ref = v.Label, ref
				out[ref] = w
			}
		}
	}
	return out, nil
}

// LeanFile is a file of taocp-lean that an exercise page links to.
type LeanFile struct {
	Role, Name, URL, Axioms string
}

// ExData is the data of the page of an exercise.
type ExData struct {
	Node        *blueprint.Node
	Ref         string
	SectionName string
	SectionURL  string
	StudyURL    string // the study page of the section
	Chapter     *HChapter
	Rating      string
	Markers     string
	Kind        string // K1 to K9 or informal, or "" when no source gives it
	KindText    string // the kind with its meaning
	KindSource  string
	State       string // the Lean state in words for a student
	Sentence    string // what the Lean state means
	Task        template.HTML
	TaskIsBrief bool // the task is the summary of the map, not a text of the handbook
	Hints       []template.HTML
	Solution    template.HTML
	Check       template.HTML
	Remarks     template.HTML
	Written     bool
	DocStatus   string
	DocURL      string
	Files       []LeanFile
	Prev, Next  *NodeLink
}

// leanState is the status of a node in the words of a student.
func leanState(status string) string {
	switch status {
	case blueprint.Proved:
		return "proved"
	case blueprint.ProvedNative:
		return "proved by computation"
	case blueprint.ProvedMod:
		return "proved with hypotheses"
	case blueprint.Stated, blueprint.Faithful:
		return "stated"
	case blueprint.Unstated, blueprint.Unclassified, "":
		return "not stated yet"
	}
	return status
}

// leanSentence says what the status means.
func leanSentence(status string) string {
	switch status {
	case blueprint.Proved:
		return "The statement and its proof are in Lean. The kernel accepts the proof, and it uses the standard axioms only."
	case blueprint.ProvedNative:
		return "The statement and its proof are in Lean. The proof uses compiled evaluation, so it trusts the compiler."
	case blueprint.ProvedMod:
		return "The proof is in Lean, and it takes named hypotheses."
	case blueprint.Stated, blueprint.Faithful:
		return "The statement is in Lean and it builds. The proof is not in Lean yet."
	case blueprint.Refuted:
		return "The statement as stated is refuted in Lean."
	case blueprint.Open:
		return "The statement is in Lean. The problem is open, so no proof is claimed."
	case blueprint.Informal:
		return "The exercise has no formal content."
	}
	return "The exercise is not stated in Lean yet."
}

// markersOf derives the markers of an exercise from its rating, for an exercise that has no solution file.
func markersOf(n *blueprint.Node) string {
	var m []string
	switch {
	case strings.HasPrefix(n.Rating, "HM"):
		m = append(m, "HM")
	case strings.HasPrefix(n.Rating, "M"):
		m = append(m, "M")
	}
	if n.Recommended {
		m = append(m, "▶")
	}
	return markerText(m)
}

// markerText says what the markers of an exercise mean.
func markerText(markers []string) string {
	var out []string
	for _, m := range markers {
		switch strings.TrimSpace(m) {
		case "":
		case "M":
			out = append(out, "M (mathematical)")
		case "HM":
			out = append(out, "HM (needs higher mathematics)")
		case "▶":
			out = append(out, "recommended")
		default:
			out = append(out, strings.TrimSpace(m))
		}
	}
	return strings.Join(out, ", ")
}

// RatingValue is the number part of a rating, or 100 for an exercise with no rating, so that it sorts last.
func RatingValue(r string) int {
	r = strings.TrimLeft(r, "HM")
	v, err := strconv.Atoi(r)
	if err != nil {
		return 100
	}
	return v
}

// leanFiles returns the links to the problem file and the solution file of an exercise in taocp-lean.
func (b *builder) leanFiles(n *blueprint.Node) []LeanFile {
	type named struct{ role, name string }
	list := []named{{"Problem", n.Lean.Problem}, {"Solution", n.Lean.Solution}}
	for _, p := range n.Parts {
		list = append(list, named{"Problem (" + p.Letter + ")", p.Lean.Problem}, named{"Solution (" + p.Letter + ")", p.Lean.Solution})
	}
	var out []LeanFile
	for _, l := range list {
		if l.name == "" || b.proj.Lean == nil {
			continue
		}
		d, ok := b.proj.Lean.Decls[l.name]
		if !ok || d.File == "" {
			continue
		}
		f := LeanFile{Role: l.role, Name: l.name, URL: b.leanURL(d.File), Axioms: strings.Join(d.Axioms, ", ")}
		if d.Line > 0 {
			f.URL += fmt.Sprintf("#L%d", d.Line)
		}
		if f.Axioms == "" {
			f.Axioms = "none"
		}
		out = append(out, f)
	}
	return out
}

// exerciseViews makes one page for each exercise node of the map.
func (b *builder) exerciseViews() error {
	// The exercises of each volume in the order of the book, so that the next exercise after the last of a section is the first of the next section.
	byVolume := map[string][]*blueprint.Node{}
	for _, n := range b.proj.Nodes {
		if n.IsExercise() && n.Number > 0 {
			byVolume[n.Volume] = append(byVolume[n.Volume], n)
		}
	}
	for _, list := range byVolume {
		sort.SliceStable(list, func(i, j int) bool {
			if c := blueprint.CompareSections(list[i].Section, list[j].Section); c != 0 {
				return c < 0
			}
			if list[i].Number != list[j].Number {
				return list[i].Number < list[j].Number
			}
			return list[i].Letter < list[j].Letter
		})
		for i, n := range list {
			d := &ExData{Node: n, Ref: n.Ref, SectionName: SectionTitle(n.Section), SectionURL: SectionURL(n.Section), StudyURL: LearnURL(n.Section),
				Rating: n.Rating, State: leanState(n.Status), Sentence: leanSentence(n.Status), Markers: markersOf(n), Files: b.leanFiles(n)}
			d.Kind, d.KindSource = b.kindOf(n)
			d.KindText = KindText(d.Kind)
			if d.Kind == "K9" && n.Status != blueprint.Proved && n.Status != blueprint.ProvedNative {
				d.Sentence += " The exercise is a research problem, so the project claims no proof."
			}
			if len(n.Parts) > 0 {
				d.Sentence += " Lean states the parts one by one."
			}
			d.Chapter = b.hb.Chapter(n.Section)
			if i > 0 {
				l := b.exLink(list[i-1])
				d.Prev = &l
			}
			if i+1 < len(list) {
				l := b.exLink(list[i+1])
				d.Next = &l
			}
			if n.Summary != "" {
				h, err := b.render(n.Summary)
				if err != nil {
					return fmt.Errorf("site: %s: %w", n.File, err)
				}
				d.Task, d.TaskIsBrief = h, true
			}
			if w := b.solutions[n.Ref]; w != nil {
				if err := b.fillWritten(d, w); err != nil {
					return fmt.Errorf("site: %s: %w", w.File, err)
				}
			}
			desc := fmt.Sprintf("Exercise %s of The Art of Computer Programming. Rating %s. Lean: %s.", n.Ref, n.Rating, d.State)
			b.add(&view{
				Path: strings.TrimPrefix(ExURL(n), "/"), Section: "book", tmpl: "exercise", Ex: d,
				Title: "Exercise " + n.Ref, Description: desc,
				Trail: append(home(), Crumb{Text: "Book", URL: "/book/"}, Crumb{Text: SectionLabel(n.Section), URL: SectionURL(n.Section)}, Crumb{Text: "Exercise " + strconv.Itoa(n.Number) + n.Letter, Current: true}),
			})
		}
	}
	return nil
}

func (b *builder) fillWritten(d *ExData, w *Written) error {
	d.Written = true
	d.DocStatus = w.Status
	d.DocURL = HandbookRepo + "/blob/main/" + w.File
	if w.Markers != "" {
		d.Markers = w.Markers
	}
	var err error
	r := func(s string) template.HTML {
		if s == "" || err != nil {
			return ""
		}
		var h template.HTML
		h, err = b.render(s)
		return h
	}
	if w.Task != "" {
		d.Task, d.TaskIsBrief = r(w.Task), false
	}
	for _, h := range w.Hints {
		d.Hints = append(d.Hints, r(h))
	}
	d.Solution, d.Check, d.Remarks = r(w.Solution), r(w.Check), r(w.Remarks)
	return err
}

func (b *builder) exLink(n *blueprint.Node) NodeLink {
	l := b.nodeLink(n.Tag)
	l.URL = ExURL(n)
	l.Number, l.Letter = n.Number, n.Letter
	l.Marks = shortMarkers(n)
	if w := b.solutions[n.Ref]; w != nil {
		l.Written, l.DocStatus = true, w.Status
	}
	l.ExKind, _ = b.kindOf(n)
	return l
}

// sortByRating sorts exercises from the lowest rating to the highest, then by number.
func sortByRating(list []NodeLink) {
	sort.SliceStable(list, func(i, j int) bool {
		a, c := RatingValue(list[i].Rating), RatingValue(list[j].Rating)
		if a != c {
			return a < c
		}
		if list[i].Number != list[j].Number {
			return list[i].Number < list[j].Number
		}
		return list[i].Letter < list[j].Letter
	})
}

// hasStatement reports whether the record of the Lean build has the statement of the node.
func (b *builder) hasStatement(n *blueprint.Node) bool {
	if b.proj.Lean == nil {
		return false
	}
	if n.Lean.Problem == "" {
		return len(n.Parts) > 0
	}
	_, ok := b.proj.Lean.Decls[n.Lean.Problem]
	return ok
}
