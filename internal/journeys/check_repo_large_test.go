package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckHoldsAChangedFileLargerThanOneRead: a counted file that git hands
// back no copy of at the merge base, as it is past what one read holds, ends
// the run not ready where it changed and still holds a counted line, and ends
// it done with a row where it was deleted. Risk: a large file that halts every
// run, or one whose new directive passes.
func TestCheckHoldsAChangedFileLargerThanOneRead(t *testing.T) {
	t.Parallel()
	dir, env := repoProject(t)
	large := "package p\n\n//nolint:errcheck\nvar x = 1\n\n// " + strings.Repeat("a", 5<<20) + "\n"
	put(t, dir, map[string]string{"large.go": large})
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", "-f", gateBase)
	const row = "too large to be read at the merge base"
	put(t, dir, map[string]string{"large.go": large + "\nvar y = 2\n"})
	commitAll(t, dir, env)
	if r := run(t, dir, env, "check", "--json"); r.code == 0 || !strings.Contains(r.stdout, row) {
		t.Errorf("changed: exit %d, want not ready with the row\n%s%s", r.code, r.stdout, r.stderr)
	}
	if err := os.Remove(filepath.Join(dir, "large.go")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, dir, env)
	if r := run(t, dir, env, "check", "--json"); r.code != 0 || !strings.Contains(r.stdout, row) {
		t.Errorf("deleted: exit %d, want done with the row\n%s%s", r.code, r.stdout, r.stderr)
	}
}
