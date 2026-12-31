package journeys

import (
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	testenv "github.com/birdtable/go-testkit"
)

// TestTheHandbookReadsInAnyFolder: in a folder that is neither a rulebook
// nor a project, handbook lists its chapters and prints one, plain when
// piped, and its help and its JSON are held by goldens (cli.output.1,
// cli.output.3). Risk: a handbook that asks for a repository, or colours a
// pipe.
func TestTheHandbookReadsInAnyFolder(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"handbook-help-80", []string{"handbook", "--help"}, 0},
		{"handbook-list-80", []string{"handbook"}, 0},
		{"handbook-chapter-80", []string{"handbook", "pinning-a-release"}, 0},
		{"json-handbook", []string{"handbook", "--json"}, 0},
		{"json-handbook-unknown", []string{"handbook", "none", "--json"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := run(t, dir, map[string]string{"COLUMNS": "80"}, tc.args...)
			if r.code != tc.code {
				t.Fatalf("exit %d, want %d\n%s%s", r.code, tc.code, r.stdout, r.stderr)
			}
			if strings.Contains(r.stdout+r.stderr, escape) {
				t.Errorf("a pipe holds an escape byte:\n%s%s", r.stdout, r.stderr)
			}
			got := r.stdout
			if !strings.HasPrefix(tc.name, "json-") {
				got = "$ gragas " + strings.Join(tc.args, " ") + "\n--- stdout\n" + r.stdout + "--- stderr\n" + r.stderr
			}
			uitest.Golden(t, tc.name, scrub(got, ""))
		})
	}
}
