// Package site builds taocp.tamnd.com from the content repository tamnd/taocp.
//
// The site has the main page, the pages of site/, the book with one page for each volume and each section, the map, one page for each node, the trust report and a search page. People read the HTML. Agents read the same text as Markdown next to each page, the JSON in api/ and llms.txt. The style is the style of Math 2.0. The build renders the math to MathML with the katex package of math2-agent, so a page shows its math with JavaScript off.
//
// The site has no text of the book. A node page shows the reference, the title and the summary in the words of the project, the rating and the Lean names.
package site

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tamnd/math2-agent/katex"
	"github.com/tamnd/math2-agent/markup"
	"go.yaml.in/yaml/v3"

	"github.com/tamnd/taocp-agent/blueprint"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed all:assets
var assetFS embed.FS

// Repositories of the project.
const (
	ContentRepo  = "https://github.com/tamnd/taocp"
	LeanRepo     = "https://github.com/tamnd/taocp-lean"
	AgentRepo    = "https://github.com/tamnd/taocp-agent"
	HandbookRepo = "https://github.com/tamnd/taocp-handbook"
)

// DefaultURL is the public address of the site.
const DefaultURL = "https://taocp.tamnd.com"

// Options are the inputs of Build.
type Options struct {
	Content string // the root of the content repository
	Out     string // the output directory; Build empties it first
	URL     string // the public address of the site
	Commit  string // the commit of the content repository, or ""
	Date    string // the build date, or ""
	Version string // the version of taocp

	Handbook string // a clone of tamnd/taocp-handbook, or "" for a site with no handbook pages
	Releases string // the JSON of the latest release of the handbook (gh release view --json), or ""
	Lean     string // a clone of tamnd/taocp-lean, or ""; the build reads the Kind line of each problem file
}

// MenuItem is an entry of the main menu. Question is the question that the section answers.
type MenuItem struct {
	Path     string
	Section  string
	Question string
	Text     string
}

// Menu is the main menu.
var Menu = []MenuItem{
	{Path: "book/", Section: "book", Question: "Which items of the book are stated and proved?", Text: "Book"},
	{Path: "map/", Section: "map", Question: "What is stated and what is proved?", Text: "Map"},
	{Path: "learn/", Section: "learn", Question: "Where do I start?", Text: "Learn"},
	{Path: "solutions/", Section: "solutions", Question: "Which exercises have a written solution?", Text: "Solutions"},
	{Path: "handbook/", Section: "handbook", Question: "Where are the explanations and the solutions?", Text: "Handbook"},
	{Path: "code/", Section: "code", Question: "How is the Lean code built?", Text: "Code"},
	{Path: "trust/", Section: "trust", Question: "What is checked?", Text: "Trust"},
}

// Info is the data of the site that each page shows.
type Info struct {
	Name        string
	URL         string
	Menu        []MenuItem
	Trust       Trust
	Counts      []Count
	Nodes       int
	ContentRepo string
	LeanRepo    string
	AgentRepo   string
	HandbookRep string
	LeanCommit  string
	Version     string
	Commit      string
	Built       string
	Exercises   StudyCount
}

// Canonical returns the public address of a page.
func (i *Info) Canonical(p string) string { return strings.TrimSuffix(i.URL, "/") + "/" + p }

// Count is the number of nodes with one status, or of one kind.
type Count struct {
	Status string
	N      int
}

// Crumb is a step of the trail at the top of a page.
type Crumb struct {
	Text    string
	URL     string
	Current bool
}

// Door is an entry point on the home page.
type Door struct {
	Title string `yaml:"title"`
	Path  string `yaml:"path"`
	Text  string `yaml:"text"`
}

// Front is the front matter of a page of site/.
type Front struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Lead        string `yaml:"lead"`
	Eyebrow     string `yaml:"eyebrow"`
	Doors       []Door `yaml:"doors"`
}

// Trust is records/trust.json.
type Trust struct {
	Updated string       `json:"updated,omitempty"`
	Checks  []TrustCheck `json:"checks"`
}

// TrustCheck is one row of the trust report, spec 14.
type TrustCheck struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	State    string `json:"state"` // yes, no, open or "not run"
	Note     string `json:"note,omitempty"`
}

// Class returns the CSS class of the state.
func (c TrustCheck) Class() string {
	switch c.State {
	case "yes", "no", "open":
		return c.State
	}
	return ""
}

// NodeLink is a link to a node, for lists.
type NodeLink struct {
	Tag, Ref, Title, Status, Kind, ExKind, Rating, URL string
	Recommended                                        bool
	Written                                            bool   // the handbook has a solution
	DocStatus                                          string // the status of the solution: drafted, checked or reviewed
	Stated                                             bool   // the Lean build has the statement
	Marks                                              string // the markers of an exercise in short form
	Number                                             int    // the number of an exercise
	Letter                                             string
}

// Progress is the number of nodes of a volume or a section in each group of statuses.
type Progress struct {
	Nodes, Exercises, Proved, Stated, Open, Unstated, Unclassified, Other int
}

func (p *Progress) add(n *blueprint.Node) {
	p.Nodes++
	if n.Kind == "exercise" || n.Kind == "exercise-part" {
		p.Exercises++
	}
	switch n.Status {
	case blueprint.Proved, blueprint.ProvedNative, blueprint.Defined:
		p.Proved++
	case blueprint.Stated, blueprint.Faithful, blueprint.ProvedMod:
		p.Stated++
	case blueprint.Open:
		p.Open++
	case blueprint.Unstated:
		p.Unstated++
	case blueprint.Unclassified:
		p.Unclassified++
	default:
		p.Other++
	}
}

// SectionData is the data of a section page and of a row of a volume page.
type SectionData struct {
	Volume    string
	Section   string
	URL       string
	Progress  Progress
	Text      []NodeLink // the definitions, theorems, algorithms, programs and equations
	Exercises []NodeLink
	Study     StudyCount
	StudyURL  string // the study page of the section, or "" when it has none
	Chapter   *HChapter
}

// VolumeData is the data of a volume page and of a row of the book page.
type VolumeData struct {
	Volume   string
	Title    string
	URL      string
	Progress Progress
	Sections []*SectionData
}

// MapData is the data of the map page.
type MapData struct {
	Kinds   []Count
	Volumes []*VolumeData
	Routes  []RouteRow
}

// RouteRow is a route and the number of its nodes.
type RouteRow struct {
	Route *blueprint.Route
	Nodes int
}

// NodeData is the data of a node page.
type NodeData struct {
	Node     *blueprint.Node
	Summary  template.HTML
	Notes    template.HTML
	Uses     []NodeLink
	UsedBy   []NodeLink
	Hyps     []NodeLink
	Lean     []LeanLink
	Route    *blueprint.Route
	Handbook []Pair
	Section  string
	ExURL    string
}

// Pair is a name and a value.
type Pair struct{ Name, Value string }

// LeanLink is a Lean declaration of a node.
type LeanLink struct {
	Role, Name, URL, Axioms string
	Found                   bool
}

// view is the data of one page for the templates.
type view struct {
	Site        *Info
	Path        string
	Title       string
	Description string
	Lead        string
	LeadHTML    template.HTML
	Section     string
	Trail       []Crumb
	Home        *Front
	Volumes     []*VolumeData
	Volume      *VolumeData
	BookSection *SectionData
	Map         *MapData
	Node        *NodeData
	Body        template.HTML
	HB          *HandbookData
	HVolume     *HVolume
	HChapter    *HChapter
	Contents    []Heading
	Ex          *ExData
	Learn       *LearnData
	Solutions   *SolutionsData
	Study       *StudySection
	ReadingPath *ReadingPath
	Content     template.HTML
	SourceURL   string
	MarkdownURL string

	tmpl     string
	markdown string
}

type builder struct {
	opt     Options
	info    *Info
	proj    *blueprint.Project
	tmpl    *template.Template
	md      *markup.Markdown
	tex     *katex.Renderer
	views   []*view
	volumes []*VolumeData

	hb        *HandbookData
	sections  map[string]bool // the sections that have a page
	solutions map[string]*Written
	kinds     map[string]string // the Kind line of each problem file of taocp-lean, by file
}

// Result tells what Build wrote.
type Result struct {
	Pages int
	Files int
	Bytes int64
}

// Build builds the site in opt.Out.
func Build(ctx context.Context, opt Options) (*Result, error) {
	if opt.Content == "" || opt.Out == "" {
		return nil, errors.New("site: the content directory and the output directory are necessary")
	}
	if opt.URL == "" {
		opt.URL = DefaultURL
	}
	if opt.Version == "" {
		opt.Version = "dev"
	}
	proj, err := blueprint.Load(opt.Content)
	if err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}
	if probs := proj.Check(); len(probs) > 0 {
		return nil, fmt.Errorf("site: the map has %d problems; run taocp check. The first: %s", len(probs), probs[0])
	}
	trust, err := readTrust(opt.Content)
	if err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}
	b := &builder{opt: opt, proj: proj}
	if b.hb, err = loadHandbook(opt.Handbook, opt.Releases); err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}
	if b.solutions, err = loadSolutions(opt.Handbook, b.hb); err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}
	b.info = &Info{
		Name: "taocp", URL: strings.TrimSuffix(opt.URL, "/"), Menu: Menu, Trust: trust, Nodes: len(proj.Nodes),
		ContentRepo: ContentRepo, LeanRepo: LeanRepo, AgentRepo: AgentRepo, HandbookRep: HandbookRepo,
		Version: opt.Version, Commit: opt.Commit, Built: opt.Date,
	}
	if proj.Lean != nil {
		b.info.LeanCommit = proj.Lean.Commit
	}
	counts := proj.Counts()
	for _, s := range blueprint.Statuses {
		if counts[s] > 0 {
			b.info.Counts = append(b.info.Counts, Count{Status: s, N: counts[s]})
		}
	}
	b.tmpl, err = template.New("").Funcs(template.FuncMap{
		"url":        func(p string) string { return "/" + p },
		"mark":       markClass,
		"short":      func(s string) string { return shortText(s, 7) },
		"join":       strings.Join,
		"num":        number,
		"sectionURL": SectionURL,
		"state":      leanState,
		"sentence":   leanSentence,
		"percent":    Percent,
		"inc":        func(i int) int { return i + 1 },
		"learnURL":   LearnURL,
		"kindText":   KindText,
		"lower":      strings.ToLower,
		"label":      SectionLabel,
		"title":      SectionTitle,
	}).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("site: templates: %w", err)
	}
	if b.tex, err = katex.New(macros); err != nil {
		return nil, fmt.Errorf("site: katex: %w", err)
	}
	b.md = markup.New(b.math)
	if err := b.collect(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return b.write()
}

// macros are the TeX macros of the site.
var macros = map[string]string{
	`\N`: `\mathbb{N}`,
	`\Z`: `\mathbb{Z}`,
	`\Q`: `\mathbb{Q}`,
	`\R`: `\mathbb{R}`,
	`\C`: `\mathbb{C}`,
}

func shortText(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// number writes an integer with a comma for each group of three digits, as the pages of site/ do.
func number(n int) string {
	s := fmt.Sprint(n)
	if n < 1000 {
		return s
	}
	var out []byte
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// markClass is the CSS class of a status mark.
func markClass(status string) string {
	switch status {
	case blueprint.Proved, blueprint.ProvedNative, blueprint.Defined:
		return "yes"
	case blueprint.Refuted:
		return "no"
	case blueprint.Open, blueprint.ProvedMod:
		return "open"
	}
	return ""
}

// math returns the MathML of a formula. A formula that KaTeX cannot parse shows as its TeX source, with the error as the title.
func (b *builder) math(tex string, display bool) string {
	out, err := b.tex.Render(tex, display)
	if err != nil {
		return `<code class="tex-error" title="` + html.EscapeString(err.Error()) + `">` + html.EscapeString(tex) + `</code>`
	}
	if m := katex.MathML(out); m != "" {
		if display {
			return `<span class="katex-display"><span class="katex">` + m + `</span></span>`
		}
		return `<span class="katex">` + m + `</span>`
	}
	return out
}

// link resolves a link of the Markdown. node:TAG goes to a node page, ref:1.2.6-42 to the node with the reference, and lean:Path/File.lean#L4 to taocp-lean.
func (b *builder) link(dest string) (markup.Target, bool) {
	switch {
	case strings.HasPrefix(dest, "node:"):
		tag := strings.TrimPrefix(dest, "node:")
		if n := b.proj.Node(tag); n != nil {
			return markup.Target{Dest: NodeURL(tag), Title: n.Title}, true
		}
		return markup.Target{Dest: "/map/"}, false
	case strings.HasPrefix(dest, "ref:"):
		if n := b.proj.ByRef(strings.TrimPrefix(dest, "ref:")); n != nil {
			return markup.Target{Dest: NodeURL(n.Tag), Title: n.Title}, true
		}
		return markup.Target{Dest: "/book/"}, false
	case strings.HasPrefix(dest, "lean:"):
		return markup.Target{Dest: b.leanURL(strings.TrimPrefix(dest, "lean:")), Class: "lean"}, true
	}
	return markup.Target{Dest: dest}, true
}

func (b *builder) leanURL(file string) string {
	ref := "main"
	if b.info.LeanCommit != "" {
		ref = b.info.LeanCommit
	}
	return LeanRepo + "/blob/" + ref + "/" + strings.TrimPrefix(file, "/")
}

func (b *builder) render(src string) (template.HTML, error) {
	out, err := b.md.Render(src, b.link)
	if err != nil {
		return "", err
	}
	return template.HTML(out), nil // #nosec G203 -- the content repository is reviewed
}

func (b *builder) inline(src string) (template.HTML, error) {
	h, err := b.render(src)
	return inline(h), err
}

// NodeURL is the address of a node page.
func NodeURL(tag string) string { return "/node/" + tag + "/" }

// SectionURL is the address of the page of a section of the book.
func SectionURL(section string) string { return "/book/" + strings.ToLower(section) + "/" }

// VolumeURL is the address of the page of a volume.
func VolumeURL(vol string) string { return "/book/vol" + strings.ToLower(vol) + "/" }

func (b *builder) nodeLink(tag string) NodeLink {
	n := b.proj.Node(tag)
	if n == nil {
		return NodeLink{Tag: tag, Title: tag, URL: "/map/"}
	}
	return NodeLink{Tag: tag, Ref: n.Ref, Title: n.Title, Status: n.Status, Kind: n.Kind, ExKind: n.ExKind, Rating: n.Rating, Recommended: n.Recommended, URL: NodeURL(tag), Stated: b.hasStatement(n)}
}

func (b *builder) nodeLinks(tags []string) []NodeLink {
	var out []NodeLink
	for _, t := range tags {
		out = append(out, b.nodeLink(t))
	}
	return out
}

func home() []Crumb { return []Crumb{{Text: "Home", URL: "/"}} }

// book groups the nodes by volume and by section, in the order of the book.
func (b *builder) book() []*VolumeData {
	b.sections = map[string]bool{}
	byVol := map[string]*VolumeData{}
	bySec := map[string]*SectionData{}
	var out []*VolumeData
	for _, v := range blueprint.Volumes {
		vd := &VolumeData{Volume: v, Title: blueprint.VolumeTitles[v], URL: VolumeURL(v)}
		byVol[v] = vd
		out = append(out, vd)
	}
	for _, n := range b.proj.Nodes {
		vd := byVol[n.Volume]
		if vd == nil {
			continue
		}
		vd.Progress.add(n)
		sd := bySec[n.Section]
		if sd == nil {
			sd = &SectionData{Volume: n.Volume, Section: n.Section, URL: SectionURL(n.Section)}
			bySec[n.Section] = sd
			vd.Sections = append(vd.Sections, sd)
		}
		sd.Progress.add(n)
		b.sections[n.Section] = true
		sd.Chapter = b.hb.Chapter(n.Section)
		if n.IsExercise() && n.Number > 0 {
			l := b.exLink(n)
			l.Stated = b.hasStatement(n)
			sd.Exercises = append(sd.Exercises, l)
			sd.Study.add(n, b.solutions[n.Ref], l.Stated)
			b.info.Exercises.add(n, b.solutions[n.Ref], l.Stated)
		} else if n.IsExercise() {
			sd.Exercises = append(sd.Exercises, b.nodeLink(n.Tag))
		} else {
			sd.Text = append(sd.Text, b.nodeLink(n.Tag))
		}
	}
	for _, sd := range bySec {
		if sd.Study.Total > 0 || sd.Chapter != nil {
			sd.StudyURL = LearnURL(sd.Section)
		}
	}
	return out
}

// collect reads the content and makes the views.
func (b *builder) collect() error {
	pages, err := sitePages(b.opt.Content)
	if err != nil {
		return fmt.Errorf("site: %w", err)
	}
	b.volumes = b.book()
	hasBook, hasMap := false, false
	var hbFront, learnFront *view
	for _, rel := range pages {
		front, body, err := readDoc(b.opt.Content, rel)
		if err != nil {
			return fmt.Errorf("site: %w", err)
		}
		name := strings.TrimSuffix(path.Base(rel), ".md")
		v := &view{Title: front.Title, Description: front.Description, Lead: front.Lead, markdown: body, SourceURL: ContentRepo + "/blob/main/" + rel}
		switch name {
		case "home":
			v.tmpl = "home"
			v.Home = &front
		case "trust":
			v.Path, v.Section, v.tmpl = "trust/", "trust", "trust"
			v.markdown += b.fidelityTable()
			v.Trail = append(home(), Crumb{Text: front.Title, Current: true})
		case "map":
			v.Path, v.Section, v.tmpl = "map/", "map", "map"
			v.Trail = append(home(), Crumb{Text: "Map", Current: true})
			v.Map = b.mapData()
			hasMap = true
		case "handbook":
			hbFront = v
			continue
		case "learn":
			learnFront = v
			continue
		case "book":
			v.Path, v.Section, v.tmpl = "book/", "book", "book"
			v.Trail = append(home(), Crumb{Text: "Book", Current: true})
			v.Volumes = b.volumes
			hasBook = true
		default:
			v.Path, v.Section, v.tmpl = name+"/", name, "page"
			v.Trail = append(home(), Crumb{Text: front.Title, Current: true})
		}
		b.add(v)
	}
	if !hasBook {
		b.add(&view{Path: "book/", Section: "book", tmpl: "book", Title: "The book", Volumes: b.volumes,
			Lead:  "The volumes and the sections of The Art of Computer Programming, with the status of their nodes.",
			Trail: append(home(), Crumb{Text: "Book", Current: true})})
	}
	if !hasMap {
		b.add(&view{Path: "map/", Section: "map", tmpl: "map", Title: "The map", Map: b.mapData(),
			Lead:  "The nodes of the map by status, by kind, by volume and by route.",
			Trail: append(home(), Crumb{Text: "Map", Current: true})})
	}
	b.bookViews()
	if err := b.nodeViews(); err != nil {
		return err
	}
	if err := b.exerciseViews(); err != nil {
		return err
	}
	if err := b.handbookViews(hbFront); err != nil {
		return err
	}
	if err := b.learnViews(learnFront); err != nil {
		return err
	}
	b.solutionsView()
	b.add(&view{Path: "search/", Title: "Search", Description: "Search the nodes and the pages of taocp.", Section: "search", tmpl: "search"})
	b.add(&view{Path: "404.html", Title: "Page not found", Description: "This page does not exist.", tmpl: "notfound"})
	return b.unique()
}

func (b *builder) mapData() *MapData {
	d := &MapData{Volumes: b.volumes}
	kinds := map[string]int{}
	routes := map[string]int{}
	for _, n := range b.proj.Nodes {
		kinds[n.Kind]++
		if n.Route != "" {
			routes[n.Route]++
		}
	}
	for _, k := range blueprint.Kinds {
		if kinds[k] > 0 {
			d.Kinds = append(d.Kinds, Count{Status: k, N: kinds[k]})
		}
	}
	for _, r := range b.proj.Routes {
		d.Routes = append(d.Routes, RouteRow{Route: r, Nodes: routes[r.ID]})
	}
	return d
}

func (b *builder) bookViews() {
	for _, vd := range b.volumes {
		b.add(&view{
			Path: strings.TrimPrefix(vd.URL, "/"), Section: "book", tmpl: "volume", Volume: vd,
			Title:       "Volume " + vd.Volume + ". " + vd.Title,
			Description: fmt.Sprintf("The sections of Volume %s of The Art of Computer Programming, with %d nodes and their status.", vd.Volume, vd.Progress.Nodes),
			Trail:       append(home(), Crumb{Text: "Book", URL: "/book/"}, Crumb{Text: "Volume " + vd.Volume, Current: true}),
		})
		for _, sd := range vd.Sections {
			b.add(&view{
				Path: strings.TrimPrefix(sd.URL, "/"), Section: "book", tmpl: "section", BookSection: sd,
				Title:       SectionTitle(sd.Section),
				Description: fmt.Sprintf("%s of Volume %s of The Art of Computer Programming: %d nodes, %d of them exercises, with the status of each.", SectionTitle(sd.Section), sd.Volume, sd.Progress.Nodes, sd.Progress.Exercises),
				Trail:       append(home(), Crumb{Text: "Book", URL: "/book/"}, Crumb{Text: "Volume " + sd.Volume, URL: VolumeURL(sd.Volume)}, Crumb{Text: SectionLabel(sd.Section), Current: true}),
			})
		}
	}
}

// SectionTitle is the name of a section on the site, in the words of the project.
func SectionTitle(section string) string {
	switch {
	case section == "MPR":
		return "Mathematical Preliminaries Redux"
	case strings.HasSuffix(section, "-NE"):
		return "The notes on the exercises of Volume " + strings.TrimSuffix(strings.TrimPrefix(section, "V"), "-NE")
	case !strings.Contains(section, "."):
		return "Chapter " + section
	}
	return "Section " + section
}

// SectionLabel is the short name of a section in tables and links: the
// section number, or "Notes" for the notes on the exercises of a volume.
func SectionLabel(section string) string {
	if strings.HasSuffix(section, "-NE") {
		return "Notes"
	}
	return section
}

func (b *builder) nodeViews() error {
	for _, n := range b.proj.Nodes {
		d := &NodeData{Node: n, Uses: b.nodeLinks(n.Uses), UsedBy: b.nodeLinks(n.UsedBy), Hyps: b.nodeLinks(n.Hypotheses), Section: SectionTitle(n.Section)}
		var err error
		if n.Summary != "" {
			if d.Summary, err = b.render(n.Summary); err != nil {
				return fmt.Errorf("site: %s: %w", n.File, err)
			}
		}
		if n.Notes != "" {
			if d.Notes, err = b.render(n.Notes); err != nil {
				return fmt.Errorf("site: %s: %w", n.File, err)
			}
		}
		type named struct{ role, name string }
		list := []named{{"Problem", n.Lean.Problem}, {"Answer", n.Lean.Answer}, {"Solution", n.Lean.Solution}, {"Negation", n.Lean.Negation}}
		for _, p := range n.Parts {
			list = append(list, named{"Problem (" + p.Letter + ")", p.Lean.Problem}, named{"Answer (" + p.Letter + ")", p.Lean.Answer}, named{"Solution (" + p.Letter + ")", p.Lean.Solution})
		}
		for _, l := range list {
			if l.name == "" {
				continue
			}
			ll := LeanLink{Role: l.role, Name: l.name, URL: LeanRepo}
			if b.proj.Lean != nil {
				if decl, ok := b.proj.Lean.Decls[l.name]; ok {
					ll.Found = true
					if decl.File != "" {
						ll.URL = b.leanURL(decl.File)
						if decl.Line > 0 {
							ll.URL += fmt.Sprintf("#L%d", decl.Line)
						}
					}
					ll.Axioms = strings.Join(decl.Axioms, ", ")
					if ll.Axioms == "" {
						ll.Axioms = "none"
					}
				}
			}
			d.Lean = append(d.Lean, ll)
		}
		if n.IsExercise() && n.Number > 0 {
			d.ExURL = ExURL(n)
		}
		for _, r := range b.proj.Routes {
			if r.ID == n.Route {
				d.Route = r
			}
		}
		keys := make([]string, 0, len(n.Handbook))
		for k := range n.Handbook {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			d.Handbook = append(d.Handbook, Pair{Name: k, Value: n.Handbook[k]})
		}
		desc := fmt.Sprintf("%s %s of Volume %s of The Art of Computer Programming. Status: %s.", article(n.Kind), n.Kind, n.Volume, n.Status)
		b.add(&view{
			Path: strings.TrimPrefix(NodeURL(n.Tag), "/"), Title: n.Title, Section: "map", tmpl: "node", Node: d,
			Description: desc,
			SourceURL:   ContentRepo + "/blob/main/" + n.File,
			Trail:       append(home(), Crumb{Text: "Book", URL: "/book/"}, Crumb{Text: SectionLabel(n.Section), URL: SectionURL(n.Section)}, Crumb{Text: n.Ref, Current: true}),
			markdown:    n.Summary,
		})
	}
	return nil
}

func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "An"
	}
	return "A"
}

func (b *builder) add(v *view) {
	v.Site = b.info
	if v.Description == "" {
		v.Description = strings.ReplaceAll(v.Lead, "`", "")
	}
	if strings.ContainsAny(v.Lead, "`$*[") {
		if h, err := b.inline(v.Lead); err == nil {
			v.LeadHTML = h
		}
	}
	if v.markdown != "" && !strings.HasSuffix(v.Path, ".html") {
		v.MarkdownURL = "/" + v.Path + "index.md"
	}
	b.views = append(b.views, v)
}

func (b *builder) unique() error {
	seen := map[string]bool{}
	for _, v := range b.views {
		if seen[v.Path] {
			return fmt.Errorf("site: two pages have the path /%s", v.Path)
		}
		seen[v.Path] = true
	}
	if !seen[""] {
		return errors.New("site: the content has no site/home.md")
	}
	return nil
}

// write empties the output directory and writes the site.
func (b *builder) write() (*Result, error) {
	out := b.opt.Out
	if err := os.RemoveAll(out); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(out)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	w := &writer{root: root}
	for _, v := range b.views {
		if v.markdown != "" && v.tmpl != "node" {
			body, err := b.render(v.markdown)
			if err != nil {
				return nil, fmt.Errorf("site: /%s: %w", v.Path, err)
			}
			v.Body = body
		}
		var inner bytes.Buffer
		if err := b.tmpl.ExecuteTemplate(&inner, v.tmpl, v); err != nil {
			return nil, fmt.Errorf("site: /%s: %w", v.Path, err)
		}
		v.Content = template.HTML(inner.String()) // #nosec G203 -- the output of a template
		var page bytes.Buffer
		if err := b.tmpl.ExecuteTemplate(&page, "layout", v); err != nil {
			return nil, fmt.Errorf("site: /%s: %w", v.Path, err)
		}
		file := v.Path
		if file == "" || strings.HasSuffix(file, "/") {
			file += "index.html"
		}
		w.file(file, page.Bytes())
		if v.MarkdownURL != "" {
			w.file(strings.TrimPrefix(v.MarkdownURL, "/"), []byte("# "+v.Title+"\n\n"+strings.TrimLeft(v.markdown, "\n")))
		}
	}
	if err := fs.WalkDir(assetFS, "assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".md") {
			return err
		}
		data, err := assetFS.ReadFile(p)
		if err != nil {
			return err
		}
		w.file(p, data)
		return nil
	}); err != nil {
		return nil, err
	}
	b.machine(w)
	if w.err != nil {
		return nil, fmt.Errorf("site: %w", w.err)
	}
	return &Result{Pages: len(b.views), Files: w.files, Bytes: w.bytes}, nil
}

// inline removes the paragraph around a short text.
func inline(h template.HTML) template.HTML {
	s := strings.TrimSpace(string(h))
	if strings.HasPrefix(s, "<p>") && strings.HasSuffix(s, "</p>") && strings.Count(s, "<p>") == 1 {
		s = s[3 : len(s)-4]
	}
	return template.HTML(s) // #nosec G203 -- the output of the Markdown renderer
}

// PageRecord is an entry of api/pages.json.
type PageRecord struct {
	Path        string `json:"path"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Section     string `json:"section,omitempty"`
	Markdown    string `json:"markdown,omitempty"`
}

// searchEntry is an entry of api/search.json, in the form that site.js of Math 2.0 reads.
type searchEntry struct {
	T string   `json:"t"`
	N string   `json:"n"`
	K string   `json:"k"`
	U string   `json:"u"`
	A []string `json:"a,omitempty"`
	M []string `json:"m,omitempty"`
}

var wordRE = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]+`)

// machine writes the files for agents and for the host: the JSON in api/, llms.txt, the sitemap, robots.txt and _headers.
func (b *builder) machine(w *writer) {
	var pages []PageRecord
	var search []searchEntry
	for _, v := range b.views {
		if strings.HasSuffix(v.Path, ".html") {
			continue
		}
		pages = append(pages, PageRecord{Path: "/" + v.Path, URL: b.info.Canonical(v.Path), Title: v.Title, Description: v.Description, Section: v.Section, Markdown: v.MarkdownURL})
		switch {
		case v.Ex != nil:
			continue
		case v.Node != nil:
			n := v.Node.Node
			a := []string{n.Status, "Volume " + n.Volume}
			if n.Rating != "" {
				a = append(a, "rating "+n.Rating)
			}
			var m []string
			for _, s := range []string{n.Lean.Problem, n.Lean.Solution} {
				if s != "" {
					m = append(m, s)
				}
			}
			search = append(search, searchEntry{T: n.Ref, N: n.Title, K: n.Kind, U: v.Path, A: a, M: m})
		default:
			kind := v.Section
			if kind == "" {
				kind = "page"
			}
			var a []string
			if v.Lead != "" {
				a = []string{strings.Join(wordRE.FindAllString(v.Lead, -1), " ")}
			}
			search = append(search, searchEntry{T: v.Path, N: v.Title, K: kind, U: v.Path, A: a})
		}
	}
	status := map[string]string{}
	for _, n := range b.proj.Nodes {
		status[n.Tag] = n.Status
	}
	w.json("api/pages.json", map[string]any{"name": "taocp", "commit": b.opt.Commit, "built": b.opt.Date, "pages": pages})
	w.json("api/search.json", search)
	w.json("api/trust.json", b.info.Trust)
	if b.proj.FidelityOf != nil {
		w.json("api/fidelity.json", b.proj.FidelityOf)
	}
	w.json("api/nodes.json", map[string]any{"lean": b.proj.Lean, "nodes": b.proj.Nodes})
	w.json("api/status.json", status)
	w.json("api/routes.json", b.proj.Routes)
	w.json("api/milestones.json", b.proj.Milestones)

	var l strings.Builder
	l.WriteString("# taocp\n\n> The Art of Computer Programming in Lean 4, in public. The project states each definition, theorem, algorithm, program and exercise of Volumes 1 to 4B in Lean, proves the items with a known answer, and marks the research problems as open. The site has no text of the book. Each status on this site comes from the Lean build of taocp-lean.\n\n")
	l.WriteString("Each page has a Markdown copy at index.md next to it, when the page has text. The JSON is in /api/: nodes.json has the map with the computed status of each node, and status.json has the status of each node by tag.\n\n## Pages\n\n")
	for _, p := range pages {
		if strings.HasPrefix(p.Path, "/node/") || strings.HasPrefix(p.Path, "/ex/") || strings.Count(p.Path, "/") > 2 && strings.HasPrefix(p.Path, "/book/") && !strings.HasPrefix(p.Path, "/book/vol") {
			continue
		}
		u := p.URL
		if p.Markdown != "" {
			u = b.info.Canonical(strings.TrimPrefix(p.Markdown, "/"))
		}
		fmt.Fprintf(&l, "- [%s](%s)", p.Title, u)
		if p.Description != "" {
			fmt.Fprintf(&l, ": %s", p.Description)
		}
		l.WriteString("\n")
	}
	fmt.Fprintf(&l, "\n## Data\n\n- [The map](%s)\n- [The status of each node](%s)\n- [The trust report](%s)\n- [The Lean source](%s)\n", b.info.Canonical("api/nodes.json"), b.info.Canonical("api/status.json"), b.info.Canonical("api/trust.json"), LeanRepo)
	w.file("llms.txt", []byte(l.String()))

	var s strings.Builder
	s.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range pages {
		if p.Path == "/search/" {
			continue
		}
		fmt.Fprintf(&s, "<url><loc>%s</loc></url>\n", html.EscapeString(p.URL))
	}
	s.WriteString("</urlset>\n")
	w.file("sitemap.xml", []byte(s.String()))
	w.file("robots.txt", []byte("User-agent: *\nAllow: /\n\nSitemap: "+b.info.Canonical("sitemap.xml")+"\n"))
	w.file("_headers", []byte(headers))
}

// headers are the HTTP headers of the _headers file, which Cloudflare static assets read.
const headers = `/*
  X-Content-Type-Options: nosniff
  Referrer-Policy: strict-origin-when-cross-origin
  X-Frame-Options: DENY
  Permissions-Policy: interest-cohort=()

/assets/fonts/*
  Cache-Control: public, max-age=31536000, immutable

/*.md
  Content-Type: text/markdown; charset=utf-8

/llms.txt
  Content-Type: text/plain; charset=utf-8
`

// writer writes files under a root and keeps the first error.
type writer struct {
	root  *os.Root
	files int
	bytes int64
	err   error
}

func (w *writer) file(name string, data []byte) {
	if w.err != nil {
		return
	}
	if dir := path.Dir(name); dir != "." {
		if err := w.root.MkdirAll(dir, 0o750); err != nil {
			w.err = err
			return
		}
	}
	if err := w.root.WriteFile(name, data, 0o644); err != nil { // #nosec G306 -- the files of a public site
		w.err = err
		return
	}
	w.files++
	w.bytes += int64(len(data))
}

func (w *writer) json(name string, v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		w.err = err
		return
	}
	w.file(name, append(data, '\n'))
}

// fidelityTable returns the section of the trust page with the checks F1, F2 and F4 of each node of records/fidelity.json, in Markdown, in the order of the book.
func (b *builder) fidelityTable() string {
	rec := b.proj.FidelityOf
	if rec == nil || len(rec.Nodes) == 0 {
		return ""
	}
	var t strings.Builder
	short := rec.Lean.Commit
	if len(short) > 7 {
		short = short[:7]
	}
	fmt.Fprintf(&t, "\n\n## The fidelity checks of each statement\n\n`taocp fidelity run` checks F1, F2 and F4 of spec 06.6 on the build of taocp-lean at [%s](%s/commit/%s). F1 and F2 pass when each Lean theorem that the check names builds with no `sorry`. A check marked read is an argument in words that a person must accept, and no tool checks it. F4 is `scripts/f4.py` on the answers of K3 and K4. F3 and F5 are the work of roles, and F6 is the signature of a person. A statement is faithful when F1 to F5 pass and F6 is signed. The data is [api/fidelity.json](/api/fidelity.json).\n\n", short, LeanRepo, rec.Lean.Commit)
	t.WriteString("| Node | Kind | F1 | F2 | F4 | Faithful |\n|---|---|---|---|---|---|\n")
	cell := func(c blueprint.Check) string {
		if c.State == "" {
			return blueprint.CheckNotRun
		}
		return c.State
	}
	for _, n := range b.proj.Nodes {
		f, ok := rec.Nodes[n.Ref]
		if !ok {
			continue
		}
		faithful := "no"
		if f.Pass {
			faithful = "yes"
		}
		fmt.Fprintf(&t, "| [%s](%s) | %s | %s | %s | %s | %s |\n", n.Ref, NodeURL(n.Tag), f.Kind, cell(f.Checks["F1"]), cell(f.Checks["F2"]), cell(f.Checks["F4"]), faithful)
	}
	return t.String()
}

// DefaultTrust is the trust report before any check runs. The rows are those of spec 14.
func DefaultTrust() Trust {
	return Trust{Checks: []TrustCheck{
		{ID: "Q0", Question: "Is the source the one that the site describes?", State: "not run"},
		{ID: "Q1", Question: "Does it build?", State: "not run"},
		{ID: "Q2", Question: "Which axioms does each solution use?", State: "not run"},
		{ID: "Q3", Question: "Do two more kernels accept it?", State: "not run"},
		{ID: "Q4", Question: "Does each solution prove the pinned statement?", State: "not run"},
		{ID: "Q5", Question: "Does the statement say what the book says?", State: "not run"},
		{ID: "Q6", Question: "Which published results are still hypotheses?", State: "not run"},
		{ID: "Q7", Question: "Has a person read the solution?", State: "not run"},
		{ID: "Q8", Question: "Has someone outside the project reproduced Q1 to Q4?", State: "not run"},
		{ID: "Q9", Question: "For a proof by compiled evaluation: has an independent program recomputed the result?", State: "not run"},
		{ID: "Q10", Question: "Does the answer agree with the answer of the book, and if not, what is the state?", State: "not run"},
	}}
}

func readTrust(root string) (Trust, error) {
	data, err := os.ReadFile(filepath.Join(root, "records", "trust.json")) // #nosec G304 -- a file of the content repository
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultTrust(), nil
	}
	if err != nil {
		return Trust{}, err
	}
	var t Trust
	if err := json.Unmarshal(data, &t); err != nil {
		return Trust{}, fmt.Errorf("records/trust.json: %w", err)
	}
	return t, nil
}

// sitePages lists the Markdown files in site/ of the content repository, sorted.
func sitePages(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "site"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			out = append(out, "site/"+e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

func readDoc(root, rel string) (Front, string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) // #nosec G304 -- a file of the content repository
	if err != nil {
		return Front{}, "", err
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	var f Front
	body := string(data)
	if bytes.HasPrefix(data, []byte("---\n")) {
		rest := data[4:]
		end := bytes.Index(rest, []byte("\n---\n"))
		if end < 0 {
			return Front{}, "", fmt.Errorf("%s: the front matter has no end line ---", rel)
		}
		dec := yaml.NewDecoder(bytes.NewReader(rest[:end]))
		dec.KnownFields(true)
		if err := dec.Decode(&f); err != nil {
			return Front{}, "", fmt.Errorf("%s: front matter: %w", rel, err)
		}
		body = string(rest[end+5:])
	}
	if f.Title == "" {
		return Front{}, "", fmt.Errorf("%s: the front matter has no title", rel)
	}
	return f, body, nil
}
