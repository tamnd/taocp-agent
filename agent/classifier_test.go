package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/tamnd/math2-agent/llm"
	"github.com/tamnd/math2-agent/llm/llmtest"
)

func TestClassify(t *testing.T) {
	batch := []Exercise{{Ref: "1.2.1-1", Rating: "05", Text: "A test exercise."}, {Ref: "1.2.1-2", Rating: "M50", Text: "Another one."}}
	m := llmtest.New(llmtest.Say(`Here: {"items": [{"ref": "1.2.1-2", "exkind": "K9", "parts": 1, "reason": "Rated 50 — an open problem."}, {"ref": "1.2.1-1", "exkind": "K1", "reason": "It asks for a proof."}]}`, llm.Usage{Input: 10, Output: 5}))
	c, err := NewClassifier(m, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	out, u, err := c.Classify(context.Background(), batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Ref != "1.2.1-1" || out[0].ExKind != "K1" || out[1].ExKind != "K9" || out[1].Reason != "Rated 50, an open problem." {
		t.Errorf("%+v", out)
	}
	if u.Input != 10 || c.By() != "classifier@1 test-model" {
		t.Errorf("usage %+v by %s", u, c.By())
	}
	req := m.Requests()[0]
	if !strings.Contains(req.System, "# The kinds") || !strings.Contains(req.Messages[0].Content[0].Text, "## Exercise 1.2.1-2 (rating M50)") {
		t.Errorf("request: %+v", req)
	}
}

func TestParseClassesRefuses(t *testing.T) {
	batch := []Exercise{{Ref: "1.2.1-1"}}
	for _, s := range []string{
		`no json`,
		`{"items": []}`,
		`{"items": [{"ref": "1.2.1-1", "exkind": "K10", "reason": "r"}]}`,
		`{"items": [{"ref": "1.2.1-1", "exkind": "K1", "reason": " "}]}`,
		`{"items": [{"ref": "1.2.1-1", "exkind": "K1", "reason": "r"}, {"ref": "1.2.1-1", "exkind": "K1", "reason": "r"}]}`,
		`{"items": [{"ref": "1.2.1-1", "exkind": "K1", "reason": "r"}, {"ref": "1.2.1-9", "exkind": "K1", "reason": "r"}]}`,
	} {
		if _, err := parseClasses(s, batch); err == nil {
			t.Errorf("%s: no error", s)
		}
	}
}
