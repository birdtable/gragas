package project_test

import (
	"io/fs"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestLefthookHolding: the tracked lefthook file that names a hook holds it,
// and one that cannot be read is said so. Risk: a hook kept in lefthook taken
// for none, so that nothing says it does not run.
func TestLefthookHolding(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"lefthook.yml":       "pre-commit:\n  commands: {}\n",
		".lefthook.yaml":     "pre-push:\n  commands: {}\n",
		"lefthook.yaml":      "- a list\n",
		"lefthook.toml":      "[pre-push]\n",
		"lefthook-local.yml": "pre-push:\n  commands: {}\n",
	}
	read := func(file string) ([]byte, error) {
		if data, ok := files[file]; ok {
			return []byte(data), nil
		}
		return nil, fs.ErrNotExist
	}
	for _, c := range []struct {
		name         string
		tracked      []string
		hook         string
		file, unread string
	}{
		{"held", []string{"lefthook.yml"}, "pre-commit", "lefthook.yml", ""},
		{"another hook alone", []string{"lefthook.yml"}, "pre-push", "", ""},
		{"not tracked", nil, "pre-commit", "", ""},
		{"held by a second file", []string{"lefthook.yml", ".lefthook.yaml"}, "pre-push", ".lefthook.yaml", ""},
		{"no mapping", []string{"lefthook.yaml"}, "pre-push", "", "lefthook.yaml cannot be read as a mapping"},
		{"a form not read", []string{"lefthook.toml"}, "pre-push", "", "lefthook.toml cannot be read as a mapping"},
		{"held beside one not read", []string{"lefthook.yaml", ".lefthook.yaml"}, "pre-push", ".lefthook.yaml", ""},
	} {
		file, unread := project.LefthookHolding(read, c.tracked, c.hook)
		if file != c.file || unread != c.unread {
			t.Errorf("%s: (%q, %q), want (%q, %q)", c.name, file, unread, c.file, c.unread)
		}
	}
}
