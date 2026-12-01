package site

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tamnd/taocp-agent/blueprint"
)

// Download is a file of a release of the handbook.
type Download struct {
	Kind string // PDF or EPUB
	Name string
	URL  string
	Size int64
}

// SizeText returns the size of the file in a form for a person.
func (d Download) SizeText() string {
	switch {
	case d.Size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(d.Size)/(1<<20))
	case d.Size >= 1<<10:
		return fmt.Sprintf("%d kB", d.Size>>10)
	case d.Size > 0:
		return fmt.Sprintf("%d bytes", d.Size)
	}
	return ""
}

// Release is the latest release of the handbook.
type Release struct {
	Tag  string
	URL  string
	Date string
}

// HChapter is a chapter of a volume of the handbook, one page of the site.
type HChapter struct {
	Dir         string
	Title       string
	Section     string // the section of TAOCP of a C chapter, such as 1.2.6, or ""
	Number      string // the number of a chapter of a P volume, such as 6 for 06-binomial-coefficients, or ""
	URL         string
	Requires    []string // the chapters and the volumes to read first, from the front matter, such as P2.6 or C1.1.2.3
	Prereqs     []Prereq
	Words       int
	Draft       bool
	SectionPage bool // the site has a page for the section of the chapter
	Volume      *HVolume
	Prev        *HChapter
	Next        *HChapter

	body string // the Markdown
}

// XSection is the set of solutions of one section of TAOCP in a Solutions volume.
type XSection struct {
	Section string
	URL     string // the study page of the section
	Chapter *HChapter
	Count   StudyCount
}

// HVolume is a volume of the handbook.
type HVolume struct {
	ID        string // c1
	Dir       string // c1-basic-concepts
	Label     string // C1
	Title     string
	Subtitle  string
	Level     string
	Requires  []string
	URL       string
	Chapters  []*HChapter
	Sections  []*XSection // for a Solutions volume
	Count     StudyCount  // the exercises of the volume of TAOCP, for a Solutions volume
	Written   int         // the exercises with a solution file, for a Solutions volume
	Files     int         // the solution files, for a Solutions volume
	Unmatched []string    // the solution files whose exercise is not in the map
	Downloads []Download
	Words     int

	intros map[string]string // the intro.md of each section of a Solutions volume, by section
}

// IsSolutions reports whether the volume is a Solutions volume.
func (v *HVolume) IsSolutions() bool { return strings.HasPrefix(v.Label, "X") }

// HandbookData is what the site knows about the handbook.
type HandbookData struct {
	Volumes []*HVolume
	Release *Release
}

// volumes returns the volumes, also for a nil handbook.
func (h *HandbookData) volumes() []*HVolume {
	if h == nil {
		return nil
	}
	return h.Volumes
}

// Volume returns the volume with the label, or nil.
func (h *HandbookData) Volume(label string) *HVolume {
	if h == nil {
		return nil
	}
	for _, v := range h.Volumes {
		if v.Label == label {
			return v
		}
	}
	return nil
}

// Chapter returns the chapter of a C volume that is about the section, or nil.
func (h *HandbookData) Chapter(section string) *HChapter {
	if h == nil {
		return nil
	}
	for _, v := range h.Volumes {
		if !strings.HasPrefix(v.Label, "C") {
			continue
		}
		for _, c := range v.Chapters {
			if c.Section == section {
				return c
			}
		}
	}
	return nil
}

var (
	volumeDirRE   = regexp.MustCompile(`^([pcx])([0-9]+)(?:-|$)`)
	volumeLabelRE = regexp.MustCompile(`^[PCX][0-9]+$`)
	sectionDirRE  = regexp.MustCompile(`^s([0-9]+(?:_[0-9]+)*)(?:-|$)`)
	chapterNumRE  = regexp.MustCompile(`^([0-9]+)-`)
)

// volumeRank orders the volumes as the handbook does: P, then C, then X.
func volumeRank(label string) int {
	n, _ := strconv.Atoi(label[1:])
	return strings.Index("PCX", label[:1])*100 + n
}

// loadHandbook reads the volumes of the handbook from a clone of tamnd/taocp-handbook. It returns nil when root is empty.
//
// A volume is a folder of content/ with a volume.yaml. The number of the volume is the key number of volume.yaml, or else the start of the folder name. A folder with no volume.yaml is a volume that is not started, and the site skips it. So a new volume or a new chapter on the main branch of the handbook shows on the site with no change to this code.
func loadHandbook(root, releases string) (*HandbookData, error) {
	if root == "" {
		return nil, nil
	}
	dir := filepath.Join(root, "content")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("handbook: %w", err)
	}
	h := &HandbookData{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name(), "volume.yaml")) // #nosec G304 -- a file of the handbook clone
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("handbook: %w", err)
		}
		var meta struct {
			Number   string   `yaml:"number"`
			Title    string   `yaml:"title"`
			Subtitle string   `yaml:"subtitle"`
			Level    string   `yaml:"level"`
			Requires []string `yaml:"requires"`
		}
		if err := yaml.Unmarshal(data, &meta); err != nil {
			return nil, fmt.Errorf("handbook: %s/volume.yaml: %w", e.Name(), err)
		}
		label := strings.ToUpper(strings.TrimSpace(meta.Number))
		if !volumeLabelRE.MatchString(label) {
			m := volumeDirRE.FindStringSubmatch(e.Name())
			if m == nil {
				continue
			}
			label = strings.ToUpper(m[1] + m[2])
		}
		if h.Volume(label) != nil {
			return nil, fmt.Errorf("handbook: two volumes have the number %s", label)
		}
		v := &HVolume{ID: strings.ToLower(label), Dir: e.Name(), Label: label}
		v.URL = "/handbook/" + v.ID + "/"
		v.Title, v.Subtitle, v.Level, v.Requires = meta.Title, strings.TrimSuffix(strings.TrimSpace(meta.Subtitle), "."), meta.Level, meta.Requires
		if v.Title == "" {
			v.Title = titleFromDir(e.Name())
		}
		if v.IsSolutions() {
			if err := loadIntros(filepath.Join(dir, e.Name()), v); err != nil {
				return nil, err
			}
		} else if err := loadChapters(filepath.Join(dir, e.Name()), v); err != nil {
			return nil, err
		}
		h.Volumes = append(h.Volumes, v)
	}
	sort.SliceStable(h.Volumes, func(i, j int) bool { return volumeRank(h.Volumes[i].Label) < volumeRank(h.Volumes[j].Label) })
	if err := loadReleases(releases, h); err != nil {
		return nil, err
	}
	return h, nil
}

// loadIntros reads the intro.md of each section of a Solutions volume: the guide to the exercises of the section.
func loadIntros(vdir string, v *HVolume) error {
	entries, err := os.ReadDir(vdir)
	if err != nil {
		return err
	}
	v.intros = map[string]string{}
	for _, e := range entries {
		m := sectionDirRE.FindStringSubmatch(e.Name())
		if !e.IsDir() || m == nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(vdir, e.Name(), "intro.md")) // #nosec G304 -- a file of the handbook clone
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, text := splitFront(string(raw))
		if _, rest, ok := cutTitle(text); ok {
			text = rest
		}
		if text = strings.TrimSpace(text); text != "" {
			v.intros[strings.ReplaceAll(m[1], "_", ".")] = text
		}
	}
	return nil
}

func loadChapters(vdir string, v *HVolume) error {
	entries, err := os.ReadDir(vdir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		c := &HChapter{Dir: e.Name(), Volume: v}
		if m := sectionDirRE.FindStringSubmatch(e.Name()); m != nil && !strings.HasPrefix(v.Label, "P") {
			c.Section = strings.ReplaceAll(m[1], "_", ".")
		} else if m := chapterNumRE.FindStringSubmatch(e.Name()); m != nil {
			n, _ := strconv.Atoi(m[1])
			c.Number = strconv.Itoa(n)
		}
		c.URL = v.URL + e.Name() + "/"
		files, err := os.ReadDir(filepath.Join(vdir, e.Name()))
		if err != nil {
			return err
		}
		var names []string
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".md") {
				names = append(names, f.Name())
			}
		}
		if len(names) == 0 {
			continue
		}
		sort.Strings(names)
		var body strings.Builder
		for _, name := range names {
			raw, err := os.ReadFile(filepath.Join(vdir, e.Name(), name)) // #nosec G304 -- a file of the handbook clone
			if err != nil {
				return err
			}
			front, text := splitFront(string(raw))
			for _, r := range strings.Split(front["requires"], "\n") {
				if r = strings.TrimSpace(r); r != "" && !slices.Contains(c.Requires, r) {
					c.Requires = append(c.Requires, r)
				}
			}
			if name == "intro.md" {
				if t, rest, ok := cutTitle(text); ok {
					c.Title = t
					text = rest
				}
			} else if front["status"] != "reviewed" {
				c.Draft = true
			}
			body.WriteString(strings.TrimSpace(text))
			body.WriteString("\n\n")
		}
		if c.Title == "" {
			c.Title = titleFromDir(e.Name())
		}
		c.body = body.String()
		c.Words = len(strings.Fields(c.body))
		v.Words += c.Words
		v.Chapters = append(v.Chapters, c)
	}
	sort.SliceStable(v.Chapters, func(i, j int) bool {
		if a, b := v.Chapters[i].Section, v.Chapters[j].Section; a != "" && b != "" {
			return blueprint.CompareSections(a, b) < 0
		}
		return v.Chapters[i].Dir < v.Chapters[j].Dir
	})
	for i, c := range v.Chapters {
		if i > 0 {
			c.Prev = v.Chapters[i-1]
		}
		if i+1 < len(v.Chapters) {
			c.Next = v.Chapters[i+1]
		}
	}
	return nil
}

// Prereq is a chapter or a volume that a reader reads first. URL is "" when the handbook does not have it yet.
type Prereq struct {
	ID    string // as the front matter names it, such as P2.6
	Text  string
	URL   string
	Draft bool
}

// plannedTitles are the titles of the volumes of spec 11 that are not on the main branch yet.
var plannedTitles = map[string]string{
	"P0": "Guide", "P1": "Proof, induction and invariants", "P2": "Concrete mathematics", "P3": "Generating functions and enumeration",
	"P4": "Discrete probability", "P5": "Asymptotics", "P6": "Algebra and number theory", "P7": "Machines and programs",
	"P8": "Graphs, Boolean functions and satisfiability",
	"C1": "Basic concepts", "C2": "Information structures", "C3": "Random numbers", "C4": "Arithmetic", "C5": "Sorting",
	"C6": "Searching", "C7": "Zeros and ones; generating all possibilities", "C8": "Backtracking, dancing links and satisfiability",
	"C9": "The living book",
}

// Prereq resolves a name of the front matter: a volume such as P1, a chapter of a P volume such as P2.6, or a chapter of a C volume such as C1.1.2.3.
func (h *HandbookData) Prereq(id string) Prereq {
	label, rest, _ := strings.Cut(id, ".")
	p := Prereq{ID: id}
	v := h.Volume(label)
	if v == nil {
		title := plannedTitles[label]
		switch {
		case rest == "" && title != "":
			p.Text = label + ". " + title
		case title != "":
			p.Text = id + ", in " + label + ". " + title
		default:
			p.Text = id
		}
		return p
	}
	if rest == "" {
		p.Text, p.URL = v.Label+". "+v.Title, v.URL
		return p
	}
	for _, c := range v.Chapters {
		if c.Section == rest || c.Number == rest {
			p.URL, p.Draft = c.URL, c.Draft
			if c.Section != "" {
				p.Text = v.Label + ", Section " + c.Section + ". " + c.Title
			} else {
				p.Text = v.Label + ", Chapter " + c.Number + ". " + c.Title
			}
			return p
		}
	}
	p.Text = id + ", in " + v.Label + ". " + v.Title
	return p
}

// Prereqs resolves a list of names of the front matter.
func (h *HandbookData) Prereqs(ids []string) []Prereq {
	if h == nil {
		return nil
	}
	out := make([]Prereq, 0, len(ids))
	for _, id := range ids {
		out = append(out, h.Prereq(id))
	}
	return out
}

func titleFromDir(dir string) string {
	if i := strings.Index(dir, "-"); i >= 0 {
		dir = dir[i+1:]
	}
	dir = strings.ReplaceAll(dir, "-", " ")
	if dir == "" {
		return dir
	}
	return strings.ToUpper(dir[:1]) + dir[1:]
}

// splitFront splits a Markdown file into the scalar keys of its front matter and its body.
func splitFront(text string) (map[string]string, string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	front := map[string]string{}
	if !strings.HasPrefix(text, "---\n") {
		return front, text
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return front, text
	}
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(text[4:4+end]), &raw); err == nil {
		for k, v := range raw {
			switch x := v.(type) {
			case string:
				front[k] = x
			case int:
				front[k] = strconv.Itoa(x)
			case []any:
				var parts []string
				for _, e := range x {
					parts = append(parts, fmt.Sprint(e))
				}
				front[k] = strings.Join(parts, "\n")
			}
		}
	}
	return front, text[4+end+5:]
}

// cutTitle removes a first line "# Title" and returns the title.
func cutTitle(text string) (string, string, bool) {
	t := strings.TrimLeft(text, "\n")
	if !strings.HasPrefix(t, "# ") {
		return "", text, false
	}
	line, rest, _ := strings.Cut(t, "\n")
	return strings.TrimSpace(line[2:]), rest, true
}

// releaseFile is the JSON that gh release view writes.
type releaseFile struct {
	Tag       string `json:"tagName"`
	URL       string `json:"url"`
	Published string `json:"publishedAt"`
	Assets    []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// loadReleases reads the file of the latest release of the handbook and puts its PDF and EPUB files on the volumes. A missing or empty file is not an error: the volumes then have no download.
func loadReleases(file string, h *HandbookData) error {
	if file == "" {
		return nil
	}
	data, err := os.ReadFile(file) // #nosec G304 -- a file that the caller names
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var rf releaseFile
	if err := json.Unmarshal(data, &rf); err != nil {
		return fmt.Errorf("handbook: %s: %w", file, err)
	}
	if rf.Tag == "" {
		return nil
	}
	h.Release = &Release{Tag: rf.Tag, URL: rf.URL, Date: shortDate(rf.Published)}
	for _, v := range h.Volumes {
		for _, a := range rf.Assets {
			for _, ext := range []string{"pdf", "epub"} {
				if strings.HasSuffix(a.Name, "."+ext) && strings.Contains(a.Name, "-"+v.Dir+"-") {
					v.Downloads = append(v.Downloads, Download{Kind: strings.ToUpper(ext), Name: a.Name, URL: a.URL, Size: a.Size})
				}
			}
		}
		sort.SliceStable(v.Downloads, func(i, j int) bool { return v.Downloads[i].Kind < v.Downloads[j].Kind })
	}
	return nil
}

func shortDate(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

var (
	nodeLineRE = regexp.MustCompile(`^Node:\s*(\S+?)(?:\s*·\s*(.*?))?\s*$`)
	filledRE   = regexp.MustCompile(`\s*·?\s*\b(?:status|literature):\s*[a-z-]+`)
	notYetRE   = regexp.MustCompile(`(?i)\s*·?\s*Lean:\s*not yet stated`)
)

// prepare rewrites the Node lines of a chapter. A Node line gets a link to the node page and the status that the site computed, so that the page never shows a status that is out of date.
func (b *builder) prepare(md string) string {
	lines := strings.Split(md, "\n")
	fence := false
	for i, ln := range lines {
		if strings.HasPrefix(ln, "```") || strings.HasPrefix(ln, "~~~") {
			fence = !fence
			continue
		}
		if fence || !strings.HasPrefix(ln, "Node:") {
			continue
		}
		m := nodeLineRE.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		n := b.proj.Node(m[1])
		if n == nil {
			n = b.proj.ByRef(m[1])
		}
		if n == nil {
			continue
		}
		rest := strings.TrimSpace(strings.Trim(notYetRE.ReplaceAllString(filledRE.ReplaceAllString(m[2], ""), ""), " ·"))
		out := "Node: [" + n.Tag + "](node:" + n.Tag + ")"
		if rest != "" {
			out += " · " + rest
		}
		lines[i] = out + " · status: " + leanState(n.Status)
	}
	return strings.Join(lines, "\n")
}

var h2RE = regexp.MustCompile(`<h2 id="([^"]+)">(.*?)</h2>`)

// Heading is an entry of the contents of a chapter.
type Heading struct{ ID, Text string }

func headings(h template.HTML) []Heading {
	var out []Heading
	for _, m := range h2RE.FindAllStringSubmatch(string(h), -1) {
		out = append(out, Heading{ID: m[1], Text: stripTags(m[2])})
	}
	return out
}

var (
	tagRE        = regexp.MustCompile(`<[^>]*>`)
	annotationRE = regexp.MustCompile(`(?s)<annotation[^>]*>.*?</annotation>`)
)

// stripTags returns the text of a piece of HTML, with no tags and no entities. The TeX source of a formula is dropped, so that the formula shows once.
func stripTags(s string) string {
	return strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(annotationRE.ReplaceAllString(s, ""), "")))
}

// chapterViews makes the pages of the handbook: the index, one page for each volume and one for each chapter.
func (b *builder) handbookViews(front *view) error {
	h := b.hb
	trail := append(home(), Crumb{Text: "Handbook", Current: true})
	idx := front
	if idx == nil {
		idx = &view{Title: "The handbook", Lead: "The volumes of the handbook, with the chapters and the downloads."}
	}
	idx.Path, idx.Section, idx.tmpl, idx.Trail, idx.HB = "handbook/", "handbook", "handbook", trail, h
	b.add(idx)
	if h == nil {
		return nil
	}
	b.fillSolutions()
	for _, v := range h.Volumes {
		b.add(&view{
			Path: strings.TrimPrefix(v.URL, "/"), Section: "handbook", tmpl: "hvolume", HVolume: v, HB: h,
			Title:       "Volume " + v.Label + ". " + v.Title,
			Description: v.Subtitle + ".",
			Lead:        v.Subtitle,
			Trail:       append(home(), Crumb{Text: "Handbook", URL: "/handbook/"}, Crumb{Text: v.Label, Current: true}),
		})
		for _, c := range v.Chapters {
			c.SectionPage = b.sections[c.Section]
			c.Prereqs = h.Prereqs(c.Requires)
			body, err := b.render(b.prepare(c.body))
			if err != nil {
				return fmt.Errorf("site: handbook %s/%s: %w", v.Dir, c.Dir, err)
			}
			b.add(&view{
				Path: strings.TrimPrefix(c.URL, "/"), Section: "handbook", tmpl: "hchapter", HChapter: c, HB: h,
				Title:       c.Title,
				Description: fmt.Sprintf("A chapter of Volume %s of the handbook, %s.", v.Label, v.Title),
				Body:        body, Contents: headings(body),
				SourceURL: HandbookRepo + "/tree/main/content/" + v.Dir + "/" + c.Dir,
				Trail:     append(home(), Crumb{Text: "Handbook", URL: "/handbook/"}, Crumb{Text: v.Label, URL: v.URL}, Crumb{Text: c.Title, Current: true}),
			})
		}
	}
	return nil
}

// solutionVolume is the volume of TAOCP that a Solutions volume covers.
var solutionVolume = map[string]string{"X1": "1", "X2": "2", "X3": "3", "X4": "4A", "X5": "4B"}

// fillSolutions counts the solutions of each section for the Solutions volumes.
func (b *builder) fillSolutions() {
	for _, v := range b.hb.Volumes {
		if !v.IsSolutions() {
			continue
		}
		for _, vd := range b.volumes {
			if vd.Volume != solutionVolume[v.Label] {
				continue
			}
			for _, sd := range vd.Sections {
				if sd.Study.Total == 0 {
					continue
				}
				v.Sections = append(v.Sections, &XSection{Section: sd.Section, URL: LearnURL(sd.Section), Chapter: sd.Chapter, Count: sd.Study})
				v.Count.plus(sd.Study)
			}
		}
		for ref, w := range b.solutions {
			if w.Volume != v.Label {
				continue
			}
			v.Files++
			if n := b.proj.ByRef(ref); n == nil || !n.IsExercise() || n.Number == 0 {
				v.Unmatched = append(v.Unmatched, w.File)
			}
		}
		sort.Strings(v.Unmatched)
		v.Written = v.Count.Written
	}
}
