package root

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestExplainOfAPathTypedWithTheSystemsSeparators: explain reads a path typed
// with the system's separators as the same path with slashes: a file in a
// folder, a folder with its closing separator, and one above the project.
//
// On Linux and macOS the system's separator is the slash, so the test is green
// there with or without the command's edge turning it: only on Windows is it
// red without that.
//
// Risk: the rules said for a path are those of another file.
func TestExplainOfAPathTypedWithTheSystemsSeparators(t *testing.T) {
	t.Parallel()
	j := project(t)
	j.sc.out.Seed("sub", map[string]string{"main.go": "package sub\n"})
	for _, c := range []struct {
		typed string
		code  int
		says  []string
	}{
		{filepath.FromSlash("sub/main.go"), exit.Done, []string{`"asked": "sub/main.go"`, `"subject": "path"`}},
		{filepath.FromSlash("sub/"), exit.Done, []string{`"asked": "sub/"`, `"subject": "path"`}},
		{filepath.FromSlash("../x.go"), exit.Usage, []string{"no rule, path or tool entry ../x.go in this project"}},
	} {
		var out strings.Builder
		j.p.Stdout, j.p.Args = &out, []string{"explain", c.typed, "--json"}
		if code := j.run(); code != c.code {
			t.Errorf("explain %q: exit %d, want %d:\n%s", c.typed, code, c.code, out.String())
		}
		for _, want := range c.says {
			if !strings.Contains(out.String(), want) {
				t.Errorf("explain %q does not say %s:\n%s", c.typed, want, out.String())
			}
		}
	}
}
