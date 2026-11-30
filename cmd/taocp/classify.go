package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tamnd/math2-agent/llm"
	"github.com/tamnd/math2-agent/llm/claude"
	llmcommand "github.com/tamnd/math2-agent/llm/command"
	"github.com/tamnd/taocp-agent/agent"
	"github.com/tamnd/taocp-agent/blueprint"
	"github.com/tamnd/taocp-agent/book"
)

// llmEnv is the environment variable with the client of the model: "api", or backends in the form of command.Parse, such as "claude" or "codex,claude".
const llmEnv = "TAOCP_LLM_COMMAND"

// newModel makes the model of a role. The client "api" calls the Claude API and reads the key from ANTHROPIC_API_KEY. Spec 14.6 rule 7 lets book text go only through the API of an allowed provider, so "api" is the default. The other clients are the command line programs of a subscription; use them only for text that is not from the book. A test replaces newModel.
var newModel = func(spec string) (llm.Model, error) {
	if spec == "api" {
		if os.Getenv("ANTHROPIC_API_KEY") == "" {
			return nil, errors.New("the client api needs ANTHROPIC_API_KEY")
		}
		return claude.New(), nil
	}
	b, err := llmcommand.Parse(spec)
	if err != nil {
		return nil, err
	}
	return llmcommand.New(b...), nil
}

// today is the date of a proposal. A test replaces it.
var today = func() string { return time.Now().UTC().Format("2006-01-02") }

func runClassify(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: classify needs a subcommand: propose, list or accept", errUsage)
	}
	switch args[0] {
	case "propose":
		return classifyPropose(args[1:], stdout, stderr)
	case "list":
		return classifyList(args[1:], stdout, stderr)
	case "accept":
		return classifyAccept(args[1:], stdout, stderr)
	}
	return fmt.Errorf("%w: unknown subcommand %q; use propose, list or accept", errUsage, args[0])
}

// classifyPropose runs the classifier role on the exercises of a section that have no kind and no proposal. It writes each answer to the node as a proposal, after each batch. A proposal is never the kind of the node: a person accepts it with taocp classify accept.
func classifyPropose(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp classify propose", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("book", "../taocp-book", "the root of the private book repository")
	content := fs.String("content", ".", "the root of the content repository")
	section := fs.String("section", "", "the section, with its subsections, such as 1.2")
	backends := fs.String("llm", "", "the client of the model: api (the Claude API), or a list of command line clients such as claude; the default is $"+llmEnv+", or api")
	model := fs.String("model", "claude-haiku-5-5", "the model to ask for (spec 10.6)")
	size := fs.Int("batch", 10, "the number of exercises in one request")
	jobs := fs.Int("jobs", 2, "the number of requests at the same time")
	redo := fs.Bool("redo", false, "propose again for an exercise that has a proposal")
	limit := fs.Int("limit", 0, "the largest number of exercises to classify; 0 means all")
	dry := fs.Bool("n", false, "print the exercises to classify, and ask no model")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *section == "" {
		return fmt.Errorf("%w: classify propose needs -section", errUsage)
	}
	if *size < 1 || *jobs < 1 {
		return fmt.Errorf("%w: -batch and -jobs must be at least 1", errUsage)
	}
	p, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	texts, err := book.Texts(*root, []string{*section})
	if err != nil {
		return fmt.Errorf("%s is not the book repository; classify propose runs only on a machine with tamnd/taocp-book: %w", *root, err)
	}
	var todo []*blueprint.Node
	for _, n := range p.Nodes {
		if n.Kind != "exercise" || !inSection(n.Section, *section) || n.ExKind != "" || (n.Proposal != nil && !*redo) {
			continue
		}
		if _, ok := texts[n.Ref]; !ok {
			fmt.Fprintf(stderr, "skip %s: the book has no text for it\n", n.Ref)
			continue
		}
		todo = append(todo, n)
		if *limit > 0 && len(todo) == *limit {
			break
		}
	}
	fmt.Fprintf(stdout, "%d exercises of Section %s to classify\n", len(todo), *section)
	if *dry || len(todo) == 0 {
		return nil
	}
	spec := *backends
	if spec == "" {
		spec = os.Getenv(llmEnv)
	}
	if spec == "" {
		spec = "api"
	}
	m, err := newModel(spec)
	if err != nil {
		return fmt.Errorf("%w: -llm: %v", errUsage, err)
	}
	c, err := agent.NewClassifier(m, *model)
	if err != nil {
		return err
	}
	var batches [][]*blueprint.Node
	for i := 0; i < len(todo); i += *size {
		batches = append(batches, todo[i:min(i+*size, len(todo))])
	}
	dir := filepath.Join(*content, "blueprint", "nodes")
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		total  llm.Usage
		done   int
		failed []string
	)
	work := make(chan []*blueprint.Node)
	for range *jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range work {
				in := make([]agent.Exercise, len(b))
				for i, n := range b {
					in[i] = agent.Exercise{Ref: n.Ref, Rating: n.Rating, Text: texts[n.Ref]}
				}
				out, u, err := c.Classify(context.Background(), in)
				mu.Lock()
				total = total.Add(u)
				if err != nil {
					failed = append(failed, b[0].Ref+" to "+b[len(b)-1].Ref)
					fmt.Fprintf(stderr, "batch %s to %s: %v\n", b[0].Ref, b[len(b)-1].Ref, err)
					mu.Unlock()
					continue
				}
				for i, n := range b {
					n.Proposal = &blueprint.Proposal{ExKind: out[i].ExKind, Parts: out[i].Parts, Reason: out[i].Reason, By: c.By(), Date: today()}
					if out[i].Parts <= 1 {
						n.Proposal.Parts = 0
					}
				}
				if _, err := book.Write(dir, b); err != nil {
					fmt.Fprintf(stderr, "write: %v\n", err)
					failed = append(failed, b[0].Ref)
				}
				done += len(b)
				fmt.Fprintf(stdout, "proposed %d of %d\n", done, len(todo))
				mu.Unlock()
			}
		}()
	}
	for _, b := range batches {
		work <- b
	}
	close(work)
	wg.Wait()
	fmt.Fprintf(stdout, "%d proposals written; tokens: %d in, %d out, %d from the cache\n", done, total.Input, total.Output, total.CacheRead)
	if len(failed) > 0 {
		return fmt.Errorf("%d batches failed: %s; run the command again for them", len(failed), strings.Join(failed, ", "))
	}
	return nil
}

func inSection(s, want string) bool {
	return want == "" || s == want || strings.HasPrefix(s, want+".")
}

// classifyList prints the exercises with a proposal and no accepted kind, or with -all every exercise of the section and its kind or proposal.
func classifyList(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp classify list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	content := fs.String("content", ".", "the root of the content repository")
	section := fs.String("section", "", "only the exercises of this section and its subsections")
	fs.Bool("pending", true, "the exercises that wait for a person to accept a kind (the default)")
	all := fs.Bool("all", false, "every exercise, also the ones with no proposal and the accepted ones")
	if err := parse(fs, args); err != nil {
		return err
	}
	p, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	count := map[string]int{}
	for _, n := range p.Nodes {
		if n.Kind != "exercise" && n.Kind != "exercise-part" || !inSection(n.Section, *section) {
			continue
		}
		var state, kind, note string
		switch {
		case n.ExKind != "":
			state, kind = "accepted", n.ExKind
			note = "by " + strings.Join(n.Accepted.By, ", ")
		case n.Proposal != nil:
			state, kind, note = "proposed", n.Proposal.ExKind, n.Proposal.Reason
			if a := n.Accepted; a != nil {
				note += fmt.Sprintf(" [%s accepted by %s, needs %d]", a.ExKind, strings.Join(a.By, ", "), blueprint.Need(a.ExKind))
			}
		default:
			state, kind = "none", "-"
		}
		count[state]++
		if state != "proposed" && !*all {
			continue
		}
		fmt.Fprintf(stdout, "%-12s %-9s %-8s %s\n", n.Ref, state, kind, note)
	}
	fmt.Fprintf(stdout, "%d proposed and not accepted, %d accepted, %d with no proposal\n", count["proposed"], count["accepted"], count["none"])
	return nil
}

// classifyAccept records that a person accepts a kind for an exercise. The kind becomes the kind of the node when enough people accept it: one, or two for informal (spec 06.3).
func classifyAccept(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("taocp classify accept", flag.ContinueOnError)
	fs.SetOutput(stderr)
	content := fs.String("content", ".", "the root of the content repository")
	by := fs.String("by", "", "the name of the person who accepts the kind")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	pos := fs.Args()
	if len(pos) > 2 {
		if err := parse(fs, pos[2:]); err != nil {
			return err
		}
		pos = pos[:2]
	}
	if len(pos) != 2 {
		return fmt.Errorf("%w: classify accept needs a reference and a kind, such as 1.2.6-42 K3", errUsage)
	}
	ref, kind := pos[0], pos[1]
	if strings.TrimSpace(*by) == "" {
		return fmt.Errorf("%w: classify accept needs -by with the name of a person", errUsage)
	}
	if !contains(blueprint.ExKinds, kind) {
		return fmt.Errorf("%w: the kind %q is not one of %s", errUsage, kind, strings.Join(blueprint.ExKinds, ", "))
	}
	p, err := blueprint.Load(*content)
	if err != nil {
		return err
	}
	n := p.ByRef(ref)
	if n == nil {
		return fmt.Errorf("the map has no node %s", ref)
	}
	if n.Kind != "exercise" && n.Kind != "exercise-part" {
		return fmt.Errorf("%s is a %s; only an exercise has a kind K1 to K9 or informal", ref, n.Kind)
	}
	if n.Accepted == nil || n.Accepted.ExKind != kind {
		n.Accepted = &blueprint.Accepted{ExKind: kind}
		n.ExKind = ""
	}
	if !contains(n.Accepted.By, *by) {
		n.Accepted.By = append(n.Accepted.By, *by)
	}
	need := blueprint.Need(kind)
	if len(n.Accepted.By) >= need {
		n.ExKind = kind
	}
	if _, err := book.Write(filepath.Join(*content, "blueprint", "nodes"), []*blueprint.Node{n}); err != nil {
		return err
	}
	if n.ExKind == "" {
		fmt.Fprintf(stdout, "%s: %s accepted by %s; it needs %d people\n", ref, kind, strings.Join(n.Accepted.By, ", "), need)
		return nil
	}
	fmt.Fprintf(stdout, "%s: the kind is %s, accepted by %s\n", ref, kind, strings.Join(n.Accepted.By, ", "))
	return nil
}
