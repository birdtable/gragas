package coreapi

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWriteIsSaidByItsStepWhereverItsReasonIs: the tier contract shows the
// reason whole, and a must rule's missing step is mended at the step.
// Risk: the way out reads as a login and is hidden, or the fix asks for a step
// that is there. Planted failure: the fix of a missing step for a spoiled one.
func TestAWriteIsSaidByItsStepWhereverItsReasonIs(t *testing.T) {
	t.Parallel()
	const flow = "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - env: {TO: \"${{ github.path }}\"}\n        run: echo x\n      - run: gragas check\n"
	run := ShippedWords().read.ReadCIRun("ci.yml", []byte(flow), "gragas check", ".")
	if !strings.Contains(run.Fault, "its step 1 writes to GITHUB_ENV or GITHUB_PATH in its env TO") || run.After != "step 1 of the job a" {
		t.Fatalf("an unnamed step: %+v", run)
	}
	if got := whyShown(&format.Names{}, run.Fault, "gragas check"); got != run.Fault {
		t.Errorf("the reason as the tier contract shows it: %q", got)
	}
	// a step with no run writes by a value of its env as one with a run does
	used := strings.Replace(flow, "      - env:", "      - uses: a/b@v1\n        env:", 1)
	used = strings.Replace(used, "\n        run: echo x", "", 1)
	if got := ShippedWords().read.ReadCIRun("ci.yml", []byte(used), "gragas check", "."); got.Held || got.After != "step 1 of the job a" {
		t.Errorf("after a uses step: %+v", got)
	}
	seen := ciSeen{fault: run.Fault, spoiled: "in ci.yml, change step 1"}
	rows := missingStep(strings.Clone, "lint", "lint ./...", []model.RuleID{"a.b.1"}, seen, project.CICalled{})
	if len(rows) != 1 || !strings.HasPrefix(rows[0].add, seen.spoiled+"; or, ") {
		t.Errorf("the rows = %+v", rows)
	}
	seen = seeCI(ShippedWords().read, fstest.MapFS{".github/workflows/ci.yml": {Data: []byte(flow)}}, "", []string{".github/workflows/*.yml"}, "gragas check")
	if !strings.Contains(seen.spoiled, "change step 1 of the job a") {
		t.Errorf("what mends the workflow as read = %q", seen.spoiled)
	}
}
