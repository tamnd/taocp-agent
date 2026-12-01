package site

import (
	"fmt"
	"html/template"
	"sort"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
)

// StudyCount counts the exercises of a section, a volume or the book by the work that is done on them.
type StudyCount struct {
	Total   int // the exercises
	Written int // with a solution in the handbook
	Checked int // with a solution that is checked or reviewed
	Stated  int // with a statement in Lean, proved or not
	Proved  int // with a proof in Lean
}

func (c *StudyCount) add(n *blueprint.Node, w *Written, stated bool) {
	c.Total++
	if w != nil {
		c.Written++
		if w.Status == "checked" || w.Status == "reviewed" {
			c.Checked++
		}
	}
	if stated {
		c.Stated++
	}
	switch n.Status {
	case blueprint.Proved, blueprint.ProvedNative, blueprint.ProvedMod:
		c.Proved++
	}
}

func (c *StudyCount) plus(o StudyCount) {
	c.Total += o.Total
	c.Written += o.Written
	c.Checked += o.Checked
	c.Stated += o.Stated
	c.Proved += o.Proved
}

// LearnURL is the address of the study page of a section, for example /learn/1.2.6/.
func LearnURL(section string) string { return "/learn/" + strings.ToLower(section) + "/" }

// StudySection is a section of TAOCP on the study path, and the data of its study page.
type StudySection struct {
	Section   string
	Volume    string
	Heading   string // Section 1.2.6. Binomial coefficients
	URL       string // the study page
	BookURL   string // the section page of the book, or ""
	Chapter   *HChapter
	Prereqs   []Prereq
	Guide     template.HTML // the intro of the section in the Solutions volume
	GuideURL  string
	Count     StudyCount
	Exercises []NodeLink // from the lowest rating to the highest
	Course    bool       // the section is in the one-semester course of spec 11.5
	Starts    bool       // the section is where the study path of its volume starts
	Prev      *StudySection
	Next      *StudySection

	guide string
}

// StudyVolume is a volume of TAOCP on the study path.
type StudyVolume struct {
	Volume   string
	Title    string
	Sections []*StudySection
	Count    StudyCount
	Open     bool // the volume is shown open on the page

	Ready    bool          // the volume has a written solution or a companion chapter
	Chapters int           // the sections with a companion chapter
	Solved   int           // the sections with a written solution
	Start    *StudySection // the first section with a written solution, or with a companion chapter
}

// PathStep is a step of a reading path: a volume of the handbook and some of its chapters.
type PathStep struct {
	Label    string // P2
	Title    string
	URL      string // "" when the volume is not written yet
	Which    string // the chapters in words, or "" for the whole volume
	Chapters []Prereq
}

// ReadingPath is a path of spec 11.5.
type ReadingPath struct {
	Name, For, Time string
	URL             string // /learn/paths/<slug>/
	Steps           []PathStep
}

// LearnData is the data of the page /learn/.
type LearnData struct {
	Paths    []ReadingPath
	Course   []PathStep // the volumes of the Volume 1 course to read before the sections
	Volumes  []*StudyVolume
	Count    StudyCount
	Sections int
}

// pathPart is a step of a reading path of spec 11.5: a volume and the chapters, or "" for all of it. From and To are the first and the last chapter, as numbers for a P volume and as sections for a C volume.
type pathPart struct{ Vol, From, To string }

// readingPaths are the reading paths of spec 11.5.
var readingPaths = []struct {
	Name, For, Time string
	Parts           []pathPart
}{
	{"Full", "a strong undergraduate", "four years, a course a semester", []pathPart{{"P0", "", ""}, {"P1", "", ""}, {"P2", "", ""}, {"P7", "", ""}, {"C1", "", ""}, {"C2", "", ""}, {"X1", "", ""}, {"P3", "", ""}, {"P4", "", ""}, {"P5", "", ""}, {"C3", "", ""}, {"C4", "", ""}, {"C5", "", ""}, {"C6", "", ""}, {"X2", "", ""}, {"X3", "", ""}, {"P6", "", ""}, {"P8", "", ""}, {"C7", "", ""}, {"C8", "", ""}, {"X4", "", ""}, {"X5", "", ""}}},
	{"Volume 1 course", "a one-semester course", "one semester", volume1Course},
	{"Concrete Mathematics reader", "a reader who knows Concrete Mathematics", "two years", []pathPart{{"P0", "", ""}, {"P7", "", ""}, {"C1", "", ""}, {"C2", "", ""}, {"C3", "", ""}, {"C4", "", ""}, {"C5", "", ""}, {"C6", "", ""}}},
	{"Sorting and searching", "a reader who wants Volume 3", "two semesters", []pathPart{{"P0", "", ""}, {"P2", "1", "8"}, {"P3", "1", "5"}, {"P4", "", ""}, {"P5", "1", "5"}, {"C5", "", ""}, {"C6", "", ""}}},
	{"Combinatorial algorithms", "a reader who wants Volume 4", "two semesters", []pathPart{{"P0", "", ""}, {"P2", "", ""}, {"P3", "", ""}, {"P6", "8", "8"}, {"P8", "", ""}, {"C7", "", ""}, {"C8", "", ""}}},
	{"Seminumerical", "a reader who wants Volume 2", "two semesters", []pathPart{{"P0", "", ""}, {"P2", "", ""}, {"P4", "", ""}, {"P6", "", ""}, {"C3", "", ""}, {"C4", "", ""}}},
	{"Analysis of algorithms", "a graduate student", "one semester", []pathPart{{"P3", "", ""}, {"P4", "", ""}, {"P5", "", ""}, {"C1", "1.2.9", "1.2.11.3"}, {"C5", "5.1", "5.2.2"}, {"C6", "6.3", "6.4"}}},
	{"Lean contributor", "a person who wants to write Lean for the project", "four weeks", []pathPart{{"P0", "4", "5"}, {"P7", "9", "12"}, {"C1", "1.2", "1.2.11.3"}}},
}

// volume1Course is the Volume 1 course of spec 11.5.
var volume1Course = []pathPart{{"P0", "1", "3"}, {"P2", "1", "8"}, {"P7", "1", "7"}, {"C1", "1.1", "1.3.3"}, {"C2", "2.1", "2.3.5"}}

// inCourse reports whether a section of Volume 1 is in the one-semester course: Sections 1.1 to 1.3 and 2.1 to 2.3 with their subsections.
func inCourse(section string) bool {
	for _, top := range []string{"1.1", "1.2", "1.3", "2.1", "2.2", "2.3"} {
		if section == top || strings.HasPrefix(section, top+".") {
			return true
		}
	}
	return false
}

// pathStep resolves a part of a reading path against the handbook.
func (b *builder) pathStep(p pathPart) PathStep {
	s := PathStep{Label: p.Vol, Title: plannedTitles[p.Vol]}
	if strings.HasPrefix(p.Vol, "X") {
		s.Title = "Solutions to Volume " + solutionVolume[p.Vol]
	}
	switch {
	case p.From == "":
	case p.From == p.To:
		s.Which = "Chapter " + p.From
	case strings.HasPrefix(p.Vol, "P"):
		s.Which = "Chapters " + p.From + " to " + p.To
	default:
		s.Which = "Sections " + p.From + " to " + p.To
	}
	v := b.hb.Volume(p.Vol)
	if v == nil {
		return s
	}
	s.Title, s.URL = v.Title, v.URL
	for _, c := range v.Chapters {
		in := p.From == ""
		switch {
		case in:
		case c.Number != "":
			n, f, t := atoi(c.Number), atoi(p.From), atoi(p.To)
			in = n >= f && n <= t
		case c.Section != "":
			in = blueprint.CompareSections(c.Section, p.From) >= 0 && blueprint.CompareSections(c.Section, p.To) <= 0
		}
		if in {
			s.Chapters = append(s.Chapters, b.hb.Prereq(chapterID(c)))
		}
	}
	return s
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// chapterID is the name of a chapter in the front matter of the handbook, such as P2.6 or C1.1.2.6.
func chapterID(c *HChapter) string {
	if c.Section != "" {
		return c.Volume.Label + "." + c.Section
	}
	return c.Volume.Label + "." + c.Number
}

// chapterVolume is the volume of TAOCP of a chapter of the book.
func chapterVolume(section string) string {
	switch strings.SplitN(section, ".", 2)[0] {
	case "1", "2":
		return "1"
	case "3", "4":
		return "2"
	case "5", "6":
		return "3"
	case "7":
		return "4A"
	}
	return ""
}

// studySections makes the study path: each section of the book with an exercise or a companion chapter, by volume, in the order of the book.
func (b *builder) studySections() []*StudyVolume {
	var out []*StudyVolume
	byVol := map[string]*StudyVolume{}
	for _, vd := range b.volumes {
		sv := &StudyVolume{Volume: vd.Volume, Title: vd.Title, Open: vd.Volume == "1"}
		byVol[vd.Volume] = sv
		out = append(out, sv)
		for _, sd := range vd.Sections {
			if sd.Study.Total == 0 && sd.Chapter == nil {
				continue
			}
			st := &StudySection{Section: sd.Section, Volume: vd.Volume, BookURL: sd.URL, Chapter: sd.Chapter, Count: sd.Study}
			for _, e := range sd.Exercises {
				if e.Number > 0 {
					st.Exercises = append(st.Exercises, e)
				}
			}
			sortByRating(st.Exercises)
			sv.Sections = append(sv.Sections, st)
		}
	}
	// The chapters of the companion volumes whose section has no node in the map.
	for _, v := range b.hb.volumes() {
		if !strings.HasPrefix(v.Label, "C") {
			continue
		}
		for _, c := range v.Chapters {
			sv := byVol[chapterVolume(c.Section)]
			if c.Section == "" || sv == nil || b.sections[c.Section] {
				continue
			}
			sv.Sections = append(sv.Sections, &StudySection{Section: c.Section, Volume: sv.Volume, Chapter: c})
		}
	}
	var prev *StudySection
	for _, sv := range out {
		sort.SliceStable(sv.Sections, func(i, j int) bool {
			return blueprint.CompareSections(sv.Sections[i].Section, sv.Sections[j].Section) < 0
		})
		for _, st := range sv.Sections {
			st.URL = LearnURL(st.Section)
			st.Heading = SectionTitle(st.Section)
			if st.Chapter != nil {
				st.Heading += ". " + st.Chapter.Title
				st.Prereqs = b.hb.Prereqs(st.Chapter.Requires)
			}
			st.Course = st.Volume == "1" && inCourse(st.Section)
			for _, x := range b.hb.volumes() {
				if g := x.intros[st.Section]; g != "" && solutionVolume[x.Label] == st.Volume {
					st.guide = g
					st.GuideURL = HandbookRepo + "/tree/main/content/" + x.Dir
				}
			}
			sv.Count.plus(st.Count)
			if st.Chapter != nil {
				sv.Chapters++
			}
			if st.Count.Written > 0 {
				sv.Solved++
			}
			if prev != nil {
				prev.Next, st.Prev = st, prev
			}
			prev = st
		}
	}
	for _, sv := range out {
		sv.Ready = sv.Count.Written > 0 || sv.Chapters > 0
		sv.Open = sv.Ready
		for _, st := range sv.Sections {
			if st.Count.Written > 0 {
				sv.Start = st
				break
			}
		}
		if sv.Start == nil {
			for _, st := range sv.Sections {
				if st.Chapter != nil {
					sv.Start = st
					break
				}
			}
		}
		if sv.Start != nil {
			sv.Start.Starts = true
		}
	}
	return out
}

func (b *builder) learnData(vols []*StudyVolume) *LearnData {
	d := &LearnData{Volumes: vols}
	for _, p := range readingPaths {
		rp := ReadingPath{Name: p.Name, For: p.For, Time: p.Time, URL: "/learn/paths/" + strings.ReplaceAll(strings.ToLower(p.Name), " ", "-") + "/"}
		for _, part := range p.Parts {
			rp.Steps = append(rp.Steps, b.pathStep(part))
		}
		d.Paths = append(d.Paths, rp)
	}
	for _, part := range volume1Course {
		if strings.HasPrefix(part.Vol, "P") {
			d.Course = append(d.Course, b.pathStep(part))
		}
	}
	for _, sv := range vols {
		d.Count.plus(sv.Count)
		d.Sections += len(sv.Sections)
	}
	return d
}

// Percent returns the share of part in whole, as a whole number.
func Percent(part, whole int) string {
	if whole == 0 {
		return "0%"
	}
	return fmt.Sprintf("%d%%", part*100/whole)
}

// learnViews adds the page /learn/ and one study page for each section.
func (b *builder) learnViews(front *view) error {
	vols := b.studySections()
	v := front
	if v == nil {
		v = &view{Title: "Learn", Lead: "A study path through the handbook and the exercises."}
	}
	v.Path, v.Section, v.tmpl, v.Learn = "learn/", "learn", "learn", b.learnData(vols)
	v.HB = b.hb
	v.Trail = append(home(), Crumb{Text: "Learn", Current: true})
	b.add(v)
	paths := append(home(), Crumb{Text: "Learn", URL: "/learn/"})
	b.add(&view{Path: "learn/paths/", Section: "learn", tmpl: "paths", Learn: v.Learn, Title: "Reading paths",
		Lead:  "The paths through the handbook of spec 11.5, one for each kind of reader.",
		Trail: append(paths, Crumb{Text: "Reading paths", Current: true})})
	for i := range v.Learn.Paths {
		p := &v.Learn.Paths[i]
		b.add(&view{Path: strings.TrimPrefix(p.URL, "/"), Section: "learn", tmpl: "path", ReadingPath: p, Title: "The " + p.Name + " path",
			Description: "A reading path through the handbook for " + p.For + ": the volumes and the chapters in order.",
			Trail:       append(paths, Crumb{Text: "Reading paths", URL: "/learn/paths/"}, Crumb{Text: p.Name, Current: true})})
	}
	for _, sv := range vols {
		for _, st := range sv.Sections {
			if st.guide != "" {
				h, err := b.render(st.guide)
				if err != nil {
					return fmt.Errorf("site: the guide of %s: %w", st.Section, err)
				}
				st.Guide = h
			}
			desc := fmt.Sprintf("How to study %s of Volume %s of The Art of Computer Programming: what to read first, the companion chapter, and the exercises from the lowest rating to the highest.", SectionTitle(st.Section), st.Volume)
			b.add(&view{
				Path: strings.TrimPrefix(st.URL, "/"), Section: "learn", tmpl: "study", Study: st, HB: b.hb,
				Title: "Study " + st.Heading, Description: desc,
				Trail: append(home(), Crumb{Text: "Learn", URL: "/learn/"}, Crumb{Text: "Volume " + st.Volume, URL: "/learn/#vol" + strings.ToLower(st.Volume)}, Crumb{Text: SectionLabel(st.Section), Current: true}),
			})
		}
	}
	return nil
}
