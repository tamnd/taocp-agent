// Package agent has the drivers of the roles of spec 10.3. A driver builds the request of its role from the prompt in prompts/, sends it to a model and checks the answer. The model is an llm.Model, so a test can use a scripted model.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tamnd/math2-agent/llm"
	"github.com/tamnd/taocp-agent/blueprint"
	"github.com/tamnd/taocp-agent/prompts"
)

// Exercise is the input of the classifier for one exercise: its reference, its rating and its private text. The text never goes into the map.
type Exercise struct {
	Ref    string
	Rating string
	Text   string
}

// Class is the answer of the classifier for one exercise.
type Class struct {
	Ref    string `json:"ref"`
	ExKind string `json:"exkind"`
	Parts  int    `json:"parts"`
	Reason string `json:"reason"`
}

// Classifier proposes the kinds of exercises, spec 06.3 and 10.3.
type Classifier struct {
	Model llm.Model
	Name  string // the model to ask for, such as claude-opus-5-5
	Role  prompts.Role
}

// NewClassifier returns a classifier with the prompt prompts/classifier.md.
func NewClassifier(m llm.Model, name string) (*Classifier, error) {
	r, err := prompts.Load("classifier")
	if err != nil {
		return nil, err
	}
	return &Classifier{Model: m, Name: name, Role: r}, nil
}

// By is the value of the field by of a proposal: the role, its version and the model.
func (c *Classifier) By() string { return c.Role.ID() + " " + c.Name }

// Classify asks the model for the kinds of a batch of exercises. It returns one class for each exercise, in the order of the input. An answer that lacks an exercise, names an exercise twice, names an exercise that is not in the batch or gives a kind that is not known is an error.
func (c *Classifier) Classify(ctx context.Context, batch []Exercise) ([]Class, llm.Usage, error) {
	var b strings.Builder
	b.WriteString("Classify these exercises. The text of each exercise is private: use it to decide, and never copy it into your answer.\n")
	for _, e := range batch {
		fmt.Fprintf(&b, "\n## Exercise %s", e.Ref)
		if e.Rating != "" {
			fmt.Fprintf(&b, " (rating %s)", e.Rating)
		}
		fmt.Fprintf(&b, "\n\n%s\n", strings.TrimSpace(e.Text))
	}
	req := &llm.Request{
		Model:     c.Name,
		System:    c.Role.System,
		Messages:  []llm.Message{{Role: llm.User, Content: []llm.Block{llm.TextBlock(b.String())}}},
		MaxTokens: 400 + 120*len(batch),
	}
	resp, err := c.Model.Complete(ctx, req)
	if err != nil {
		return nil, llm.Usage{}, err
	}
	out, err := parseClasses(resp.Text(), batch)
	return out, resp.Usage, err
}

// parseClasses reads the JSON object of the answer and checks it against the batch.
func parseClasses(text string, batch []Exercise) ([]Class, error) {
	i, j := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if i < 0 || j < i {
		return nil, fmt.Errorf("the answer of the classifier has no JSON object")
	}
	var a struct {
		Items []Class `json:"items"`
	}
	if err := json.Unmarshal([]byte(text[i:j+1]), &a); err != nil {
		return nil, fmt.Errorf("the answer of the classifier is not the JSON of the prompt: %w", err)
	}
	got := map[string]Class{}
	for _, c := range a.Items {
		if _, dup := got[c.Ref]; dup {
			return nil, fmt.Errorf("the classifier names %s twice", c.Ref)
		}
		if !contains(blueprint.ExKinds, c.ExKind) {
			return nil, fmt.Errorf("the classifier gives %s the kind %q", c.Ref, c.ExKind)
		}
		c.Reason = clean(c.Reason)
		if c.Reason == "" {
			return nil, fmt.Errorf("the classifier gives %s no reason", c.Ref)
		}
		if c.Parts < 0 {
			c.Parts = 0
		}
		got[c.Ref] = c
	}
	out := make([]Class, 0, len(batch))
	for _, e := range batch {
		c, ok := got[e.Ref]
		if !ok {
			return nil, fmt.Errorf("the classifier gives no kind for %s", e.Ref)
		}
		out = append(out, c)
		delete(got, e.Ref)
	}
	for r := range got {
		return nil, fmt.Errorf("the classifier names %s, which is not in the batch", r)
	}
	return out, nil
}

// clean puts a reason on one line, with no en dash or em dash.
func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.NewReplacer(" — ", ", ", " – ", ", ", "—", ", ", "–", " to ").Replace(s)
	return s
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
