package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestAPairOfSeveralFilesIsSaidOnlyOfACaseThatRuns: a run held to named rules
// says that a plugin takes no pair of several files for the case it runs, and
// nothing of a case it leaves.
//
// Risk: a person who named one rule is told of another's pair.
func TestAPairOfSeveralFilesIsSaidOnlyOfACaseThatRuns(t *testing.T) {
	t.Parallel()
	tree := func(rule model.RuleID, left bool) proof.Case {
		return proof.Case{Rule: rule, Left: left, Binding: model.Binding{Rung: 3, Pair: 1, PairPath: "a"},
			Pair: proof.Pair{Good: proof.Example{Files: []model.File{{}}}}}
	}
	var said []string
	w := proveWriting{ask: ProveAsk{Hint: func(s string) { said = append(said, s) }},
		planned: proof.Planned{Jobs: []proof.Job{{Tool: "lint", Cases: []proof.Case{tree("go.a.1", false), tree("go.b.1", true)}}}}}
	w.sayOneFile()
	if len(said) != 1 || !strings.Contains(said[0], "go.a.1") {
		t.Errorf("said %q, want go.a.1's pair alone", said)
	}
}
