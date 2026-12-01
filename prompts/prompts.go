// Package prompts holds the prompts of the roles of spec 10.3. Each prompt is a Markdown file with front matter that gives the role and the version.
package prompts

import (
	"embed"
	"fmt"
	"strings"
)

// FS holds the prompt files of the roles.
//
//go:embed *.md
var FS embed.FS

// Role is the prompt of a role.
type Role struct {
	Name    string
	Version string
	System  string // the system prompt, the file after the front matter
}

// ID is the role and its version, such as classifier@1.
func (r Role) ID() string { return r.Name + "@" + r.Version }

// Load reads the prompt of the role name.
func Load(name string) (Role, error) {
	data, err := FS.ReadFile(name + ".md")
	if err != nil {
		return Role{}, fmt.Errorf("no prompt for the role %s: %w", name, err)
	}
	s := string(data)
	if !strings.HasPrefix(s, "---\n") {
		return Role{}, fmt.Errorf("%s.md: no front matter", name)
	}
	fm, body, ok := strings.Cut(s[4:], "\n---\n")
	if !ok {
		return Role{}, fmt.Errorf("%s.md: the front matter has no end", name)
	}
	r := Role{System: strings.TrimSpace(body)}
	for _, line := range strings.Split(fm, "\n") {
		k, v, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(k) {
		case "role":
			r.Name = strings.TrimSpace(v)
		case "version":
			r.Version = strings.TrimSpace(v)
		}
	}
	if r.Name != name || r.Version == "" {
		return Role{}, fmt.Errorf("%s.md: the front matter needs role: %s and a version", name, name)
	}
	return r, nil
}
