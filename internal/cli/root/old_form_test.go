package root

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestEveryCommandRefusesARulebookKeptAsYAMLWithTheWayOut: each command that
// reads a rulebook ends refused over one kept as YAML, naming the file and the
// way out, and none of them says to run init beside it.
// Risk: a command takes the old folder for one with no rulebook, and init
// writes a second one over it.
func TestEveryCommandRefusesARulebookKeptAsYAMLWithTheWayOut(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"validate"},
		{"check"},
		{"tools"},
		{"explain", "go.errors.1"},
		{"explorer", "--packaging", "standalone", "--out", "site"},
		{"docs", "--profile", "docusaurus", "--out", "site/docs"},
		{"query", "rules"},
		{"coverage"},
		{"preset"},
		{"prove"},
	} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			j := newJournal(t, map[string]string{".git": gitFile, "rulebook.yaml": "format: 3\nname: demo\n"}, args...)
			j.p.History = func(string) (port.History, error) { return nil, errors.New("no git") }
			code := Execute(t.Context(), j.p)
			said := j.sc.output() + strings.Join(j.sc.diag.Said, "\n")
			if code != codeOf(model.Refused) {
				t.Errorf("%v ends %d, want refused: %s", args, code, said)
			}
			for _, want := range []string{"rulebook.yaml", "remove", "keep the rulebook as tables"} {
				if !strings.Contains(said, want) {
					t.Errorf("%v does not say %q: %s", args, want, said)
				}
			}
			if strings.Contains(said, "gragas init") {
				t.Errorf("%v names init: %s", args, said)
			}
		})
	}
}
