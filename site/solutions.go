package site

import (
	"fmt"
	"strings"

	"github.com/tamnd/taocp-agent/blueprint"
)

// SolutionSection is a section of the page /solutions/: its exercises with a written solution, from the lowest rating to the highest.
type SolutionSection struct {
	Section   string
	Heading   string
	StudyURL  string
	Written   int
	Total     int
	Exercises []NodeLink
}

// SolutionVolume is a volume of TAOCP on the page /solutions/.
type SolutionVolume struct {
	Volume   string
	Title    string
	Label    string // the Solutions volume of the handbook, such as X2
	URL      string // the page of that volume, or ""
	Written  int
	Total    int
	Sections []*SolutionSection
}

// SolutionsData is the data of the page /solutions/.
type SolutionsData struct {
	Volumes []*SolutionVolume
	Written int
	Total   int
}

// shortMarkers is the markers of an exercise in short form: M, HM and the arrowhead of a recommended exercise.
func shortMarkers(n *blueprint.Node) string {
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
	return strings.Join(m, " ")
}

// solutionsData lists the exercises with a written solution by volume and by section, easiest first.
func (b *builder) solutionsData() *SolutionsData {
	d := &SolutionsData{}
	for _, vd := range b.volumes {
		sv := &SolutionVolume{Volume: vd.Volume, Title: vd.Title}
		for label, vol := range solutionVolume {
			if vol != vd.Volume {
				continue
			}
			sv.Label = label
			if v := b.hb.Volume(label); v != nil {
				sv.URL = v.URL
			}
		}
		for _, sd := range vd.Sections {
			sv.Total += sd.Study.Total
			if sd.Study.Written == 0 {
				continue
			}
			ss := &SolutionSection{Section: sd.Section, Heading: SectionTitle(sd.Section), StudyURL: sd.StudyURL, Written: sd.Study.Written, Total: sd.Study.Total}
			if sd.Chapter != nil {
				ss.Heading += ". " + sd.Chapter.Title
			}
			for _, e := range sd.Exercises {
				if e.Number > 0 && e.Written {
					ss.Exercises = append(ss.Exercises, e)
				}
			}
			sortByRating(ss.Exercises)
			sv.Written += ss.Written
			sv.Sections = append(sv.Sections, ss)
		}
		d.Written += sv.Written
		d.Total += sv.Total
		if len(sv.Sections) > 0 {
			d.Volumes = append(d.Volumes, sv)
		}
	}
	return d
}

// solutionsView adds the page /solutions/.
func (b *builder) solutionsView() {
	d := b.solutionsData()
	b.add(&view{
		Path: "solutions/", Section: "solutions", tmpl: "solutions", Solutions: d, HB: b.hb,
		Title:       "Solutions",
		Lead:        fmt.Sprintf("The %s exercises with a written solution in the handbook, by volume and by section, from the lowest rating to the highest.", number(d.Written)),
		Description: "The exercises of The Art of Computer Programming that have a written solution in the handbook, by volume and section, easiest first, with the rating and the markers.",
		Trail:       append(home(), Crumb{Text: "Solutions", Current: true}),
	})
}
