package prompts

import (
	"io/fs"
	"strings"
	"testing"
)

func TestLoadAll(t *testing.T) {
	files, err := fs.Glob(FS, "*.md")
	if err != nil || len(files) == 0 {
		t.Fatalf("no prompt: %v", err)
	}
	for _, f := range files {
		r, err := Load(strings.TrimSuffix(f, ".md"))
		if err != nil {
			t.Fatal(err)
		}
		if r.System == "" || strings.ContainsAny(r.System, "–—") {
			t.Errorf("%s: the prompt is empty or has an en dash or an em dash", f)
		}
	}
	if _, err := Load("nobody"); err == nil {
		t.Error("a role with no prompt loads")
	}
}
