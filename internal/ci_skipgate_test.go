package internal

import (
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// skipGateBridgeProblems is what is left of a bridge for go-testkit's Modes reason in the test
// counts step: the reason now ends naming the systems it is for, so the list rule reads it and
// the step holds no entry of its own for it.
func skipGateBridgeProblems(run string, env map[string]string) []string {
	var out []string
	if _, ok := env["MODES_SKIP"]; ok {
		out = append(out, "the counts step sets MODES_SKIP, a bridge the list rule makes needless")
	}
	if strings.Contains(run, "$modes") || strings.Contains(run, "MODES_SKIP") {
		out = append(out, "the counts step reads the Modes reason by name, a bridge the list rule makes needless")
	}
	return out
}

// TestTheSkipGateHoldsNoBridgeForTheModesReason holds the test counts step free of the entry it
// had for go-testkit's Modes reason, which names its systems since v0.14.0 and so is read as a
// list (ci_skipgate_list_test.go plants it). Planted failures: the env value and the clause
// put back, and a Modes reason that names no system. Risk: a second way to excuse a skip that the
// list rule does not judge.
func TestTheSkipGateHoldsNoBridgeForTheModesReason(t *testing.T) {
	t.Parallel()
	counts := stepOf(t, readTestWorkflow(t).Jobs["test"], "test counts")
	for _, p := range skipGateBridgeProblems(counts.Run, counts.Env) {
		t.Error(p)
	}
	if !strings.HasSuffix(testenv.NoModes, " alone") {
		t.Errorf("go-testkit's Modes reason %q does not end naming its systems, so the list rule cannot read it", testenv.NoModes)
	}
	if len(skipGateBridgeProblems(counts.Run+` --arg modes "$MODES_SKIP"`, counts.Env)) == 0 {
		t.Error("plant: a clause that reads the Modes reason is judged sound")
	}
	if len(skipGateBridgeProblems(counts.Run, map[string]string{"MODES_SKIP": testenv.NoModes})) == 0 {
		t.Error("plant: MODES_SKIP is judged sound")
	}
}
