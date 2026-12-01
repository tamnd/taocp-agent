package site

import (
	"fmt"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
)

// StudyCount counts the exercises of a section, a volume or the book by the work that is done on them.
type StudyCount struct {
	Total   int // the exercises
	Written int // with a solution in the handbook
	Stated  int // with a statement in Lean, proved or not
	Proved  int // with a proof in Lean
}

func (c *StudyCount) add(n *blueprint.Node, written, stated bool) {
	c.Total++
	if written {
		c.Written++
	}
	if stated {
		c.Stated++
	}
	switch n.Status {
	case blueprint.Proved, blueprint.ProvedNative, blueprint.ProvedMod:
		c.Proved++
	}
}

// LearnStep is one section on the study path.
type LearnStep struct {
	Section   string
	Volume    string
	Heading   string
	URL       string
	Chapter   *HChapter
	Count     StudyCount
	Exercises []NodeLink
}

// LearnData is the study path of the page /learn/.
type LearnData struct {
	Foundation []*HVolume
	Steps      []*LearnStep
	Count      StudyCount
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

// studyCount counts the exercises of the sections that the list names.
func (b *builder) learnData() *LearnData {
	d := &LearnData{}
	for _, label := range []string{"P0", "P2"} {
		if v := b.hb.Volume(label); v != nil {
			d.Foundation = append(d.Foundation, v)
		}
	}
	for _, vd := range b.volumes {
		for _, sd := range vd.Sections {
			if len(sd.Exercises) == 0 {
				continue
			}
			st := &LearnStep{Section: sd.Section, Volume: vd.Volume, URL: sd.URL, Chapter: b.hb.Chapter(sd.Section), Count: sd.Study}
			st.Heading = SectionTitle(sd.Section)
			if st.Chapter != nil {
				st.Heading += ". " + st.Chapter.Title
			}
			st.Exercises = append(st.Exercises, sd.Exercises...)
			sortByRating(st.Exercises, b.proj.Node)
			d.Steps = append(d.Steps, st)
			d.Count.Total += sd.Study.Total
			d.Count.Written += sd.Study.Written
			d.Count.Stated += sd.Study.Stated
			d.Count.Proved += sd.Study.Proved
		}
	}
	b.addChapterSteps(d)
	return d
}

// addChapterSteps puts the chapters of the handbook whose section has no exercise on the path, at the place of their section.
func (b *builder) addChapterSteps(d *LearnData) {
	have := map[string]bool{}
	for _, s := range d.Steps {
		have[s.Section] = true
	}
	first := func(sec string) string { return strings.SplitN(sec, ".", 2)[0] }
	for _, v := range b.hb.volumes() {
		if !strings.HasPrefix(v.Label, "C") {
			continue
		}
		for _, c := range v.Chapters {
			if c.Section == "" || have[c.Section] {
				continue
			}
			st := &LearnStep{Section: c.Section, Volume: first(c.Section), URL: SectionURL(c.Section), Chapter: c, Heading: SectionTitle(c.Section) + ". " + c.Title}
			if !c.SectionPage {
				st.URL = ""
			}
			at := len(d.Steps)
			for i, o := range d.Steps {
				if f := first(o.Section); f < first(c.Section) {
					continue
				}
				if f := first(o.Section); f > first(c.Section) || blueprint.CompareSections(o.Section, c.Section) > 0 {
					at = i
					break
				}
			}
			d.Steps = append(d.Steps, nil)
			copy(d.Steps[at+1:], d.Steps[at:])
			d.Steps[at] = st
		}
	}
}

// Percent returns the share of part in whole, as a whole number.
func Percent(part, whole int) string {
	if whole == 0 {
		return "0%"
	}
	return fmt.Sprintf("%d%%", part*100/whole)
}

// learnView adds the page /learn/.
func (b *builder) learnView(front *view) {
	v := front
	if v == nil {
		v = &view{Title: "Learn", Lead: "A study path through the handbook and the exercises."}
	}
	v.Path, v.Section, v.tmpl, v.Learn = "learn/", "learn", "learn", b.learnData()
	v.HB = b.hb
	v.Trail = append(home(), Crumb{Text: "Learn", Current: true})
	b.add(v)
}
