package coreapi

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestEachCIFileThatCannotBeFollowedIsFoundAndIsInTheDocs: each file of the
// list is taken for another system's CI, and the docs name it.
//
// Risk: a project of that CI is told to add a workflow it does not use.
func TestEachCIFileThatCannotBeFollowedIsFoundAndIsInTheDocs(t *testing.T) {
	t.Parallel()
	docs, err := os.ReadFile("../../../docs/checks.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range unreadCIFiles() {
		at := file
		if file == ".buildkite" {
			at = file + "/pipeline.yml"
		}
		if got := unreadCI(fstest.MapFS{at: {Data: []byte("x\n")}}); got != file {
			t.Errorf("%s: found %q", file, got)
		}
		if !strings.Contains(string(docs), "| `"+file) {
			t.Errorf("docs/checks.md has no row of %s", file)
		}
	}
}

// TestTheStepThatIsMissingSaysWhichPathAWaiverTakes: a waiver that clears the
// step alone is at the path of the script that names the program.
//
// Risk: a user writes a waiver of the whole project, which clears the tool's
// own check of the rule too.
func TestTheStepThatIsMissingSaysWhichPathAWaiverTakes(t *testing.T) {
	t.Parallel()
	rows := missingStep(func(s string) string { return s }, "lint", "lint run", []model.RuleID{"a.b.1"}, ciSeen{}, project.CICalled{})
	if len(rows) != 1 || !strings.Contains(rows[0].add, "lint run") || !strings.Contains(rows[0].add, "whose path is that script") {
		t.Errorf("rows = %+v", rows)
	}
}
