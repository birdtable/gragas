package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitListsTheReleasesKindsBeforeItAsks: the question about kinds comes
// after the release's kinds are listed, with the line that says how one package
// narrows them; a release with no kind is asked nothing about them.
// Risk: a person asked for a word nobody showed them.
func TestInitListsTheReleasesKindsBeforeItAsks(t *testing.T) {
	t.Parallel()
	given := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0"}
	for name, c := range map[string]struct {
		tree    map[string]string
		answers []string
		listed  bool
	}{
		"kinds":    {tree: kindsTree(t), answers: []string{"", "1", "", "y"}, listed: true},
		"no kinds": {answers: []string{"", "1", "y"}},
		// none takes no tag, where an empty answer keeps the suggested ones
		"none": {tree: kindsTree(t), answers: []string{"", "1", "none", "y"}, listed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, c.tree, given...)
			j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: slices.Clone(c.answers)})
			if code := j.run(); code != exit.Done {
				t.Fatalf("exit %d, want the project made\n%s", code, j.told())
			}
			said := strings.Join(j.sc.out.Said, "\n")
			for _, want := range []string{"The release's other tags: kind:go, kind:library", "narrows its kinds with kinds:"} {
				if strings.Contains(said, want) != c.listed {
					t.Errorf("init says %q: want it %t\n%s", want, c.listed, said)
				}
			}
			if pin := j.file(pinPath); strings.Contains(pin, "kind:") || strings.Contains(pin, "none") {
				t.Errorf("no kind was chosen, and the pin is %s", pin)
			}
			if len(j.sc.out.Asked) != len(c.answers) {
				t.Errorf("init asked %q, want %d questions", j.sc.out.Asked, len(c.answers))
			}
		})
	}
}
