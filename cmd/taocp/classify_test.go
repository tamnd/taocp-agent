package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tamnd/math2-agent/llm"
	"github.com/tamnd/math2-agent/llm/llmtest"
	"github.com/tamnd/taocp-agent/blueprint"
)

// classifyFixture makes a book repository with two exercises of Section 1.2.1 and one of 2.1, and a content repository with their nodes. The text is written for the test.
func classifyFixture(t *testing.T) (string, string) {
	t.Helper()
	bookDir := t.TempDir()
	for _, v := range []string{"vol1", "vol2", "vol3", "vol4a", "vol4b"} {
		if err := os.MkdirAll(filepath.Join(bookDir, "content", v, "exercises"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	ex := func(sec, n, rating string) {
		p := filepath.Join(bookDir, "content", "vol1", "exercises", sec, n+".md")
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		fm := "---\nsection: \"" + sec + "\"\nexercise: " + n + "\nrating: \"" + rating + "\"\n---\n**" + n + ".** A test exercise zebrafinch.\n"
		if err := os.WriteFile(p, []byte(fm), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ex("1.2.1", "1", "05")
	ex("1.2.1", "2", "M50")
	ex("2.1", "3", "10")
	content := t.TempDir()
	nodes := filepath.Join(content, "blueprint", "nodes")
	if err := os.MkdirAll(nodes, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, n := range [][3]string{{"TA00000001", "1.2.1-1", "1.2.1"}, {"TA00000002", "1.2.1-2", "1.2.1"}, {"TA00000003", "2.1-3", "2.1"}} {
		y := "tag: " + n[0] + "\nref: " + n[1] + "\nkind: exercise\ntitle: Exercise " + n[1] + "\nvolume: \"1\"\nsection: \"" + n[2] + "\"\n"
		if err := os.WriteFile(filepath.Join(nodes, n[0]+".yaml"), []byte(y), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return bookDir, content
}

func TestClassify(t *testing.T) {
	bookDir, content := classifyFixture(t)
	script := llmtest.New(llmtest.Say(`{"items": [{"ref": "1.2.1-1", "exkind": "K1", "parts": 1, "reason": "It asks for a proof."}, {"ref": "1.2.1-2", "exkind": "informal", "reason": "No formal content."}]}`, llm.Usage{Input: 7}))
	newModel = func(string) (llm.Model, error) { return script, nil }
	today = func() string { return "2026-11-30" }
	var out, errb bytes.Buffer
	if code := run([]string{"classify", "propose", "-book", bookDir, "-content", content, "-section", "1.2", "-model", "m"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "2 exercises of Section 1.2 to classify") || !strings.Contains(out.String(), "2 proposals written") {
		t.Errorf("stdout: %s", out.String())
	}
	p, err := blueprint.Load(content)
	if err != nil {
		t.Fatal(err)
	}
	n := p.ByRef("1.2.1-1")
	if n.ExKind != "" || n.Proposal == nil || n.Proposal.ExKind != "K1" || n.Proposal.By != "classifier@1 m" || n.Proposal.Date != "2026-11-30" || n.Status != blueprint.Unclassified {
		t.Errorf("1.2.1-1: %+v %+v", n, n.Proposal)
	}
	if p.ByRef("2.1-3").Proposal != nil {
		t.Error("an exercise of another section has a proposal")
	}
	data, _ := os.ReadFile(filepath.Join(content, "blueprint", "nodes", "TA00000001.yaml"))
	if strings.Contains(string(data), "zebrafinch") {
		t.Errorf("the node has the text of the exercise:\n%s", data)
	}
	if probs := p.Check(); len(probs) > 0 {
		t.Errorf("check: %v", probs)
	}

	// A second run asks no model: each exercise has a proposal.
	out.Reset()
	if code := run([]string{"classify", "propose", "-book", bookDir, "-content", content, "-section", "1.2"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "0 exercises") {
		t.Errorf("second run: exit %d %s", code, out.String())
	}

	out.Reset()
	if code := run([]string{"classify", "list", "-content", content}, &out, &errb); code != 0 || !strings.Contains(out.String(), "1.2.1-2") || !strings.Contains(out.String(), "2 proposed and not accepted, 0 accepted, 1 with no proposal") {
		t.Errorf("list: exit %d %s", code, out.String())
	}

	// One person accepts K1. Informal needs two.
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"1.2.1-1", "K1", "-by", "ann"}, "the kind is K1, accepted by ann"},
		{[]string{"-by", "ann", "1.2.1-2", "informal"}, "it needs 2 people"},
		{[]string{"1.2.1-2", "informal", "-by", "bob"}, "the kind is informal, accepted by ann, bob"},
	} {
		out.Reset()
		if code := run(append([]string{"classify", "accept", "-content", content}, c.args...), &out, &errb); code != 0 || !strings.Contains(out.String(), c.want) {
			t.Errorf("accept %v: exit %d %s %s", c.args, code, out.String(), errb.String())
		}
	}
	p, _ = blueprint.Load(content)
	if probs := p.Check(); len(probs) > 0 {
		t.Errorf("check: %v", probs)
	}
	if n := p.ByRef("1.2.1-2"); n.ExKind != "informal" || n.Status != blueprint.Informal {
		t.Errorf("1.2.1-2: %s %s", n.ExKind, n.Status)
	}

	for _, args := range [][]string{
		{"classify"},
		{"classify", "propose", "-content", content},
		{"classify", "accept", "-content", content, "1.2.1-1", "K1"},
		{"classify", "accept", "-content", content, "1.2.1-1", "K10", "-by", "ann"},
	} {
		if code := run(args, &out, &errb); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
