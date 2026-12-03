package lifecycle_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

func divergedFindings(fs []model.GateFinding) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range fs {
		if f.Kind == model.GateDiverged {
			out = append(out, f)
		}
	}
	return out
}

// TestTwoMovesFromOneValueOnTwoBranchesAreListed (A38): one rule promoted on
// one side of a merge and retired on the other, both lines kept, is one
// finding that names the rule, both entries by command, number and line, and
// both moves, with the way through as its fix.
// Planted failure: a gate that lists only one change made twice passes it.
func TestTwoMovesFromOneValueOnTwoBranchesAreListed(t *testing.T) {
	t.Parallel()
	_, ds := twiceBase(t)
	parent := string(ds[1])
	in := twiceGate(t,
		entry{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent},
		entry{kind: "retire", entity: "rule:go.errors.2", before: model.Proposed, status: model.Retired, number: 3, previous: parent})
	got := lifecycle.Gate(in)
	if len(got) != 1 || got[0].Kind != model.GateDiverged {
		t.Fatalf("a promote on one side and a retire on the other: %+v, want one %q", got, model.GateDiverged)
	}
	f := got[0]
	for _, want := range []string{"rule:go.errors.2",
		"the promote entry 3 (line 3) makes status proposed to active",
		"the retire entry 3 (line 4) makes status proposed to retired"} {
		if !strings.Contains(f.Msg, want) {
			t.Errorf("the finding does not say %q: %s", want, f.Msg)
		}
	}
	for _, want := range []string{"abort the merge", "drop one side's commit", "merge again", "on the merge"} {
		if !strings.Contains(f.Fix, want) {
			t.Errorf("the fix does not say %q: %s", want, f.Fix)
		}
	}
	if f.Entity != "rule:go.errors.2" || f.File != "history.jsonl" || f.Line != 4 {
		t.Errorf("the finding is not placed at the second entry: %+v", f)
	}
}

// TestMovesThatDoNotDisagreeAreNotListed: the controls of the finding above.
// A promote then a retire on one branch; a promote, a demote and a retire on
// one branch, where the retire finds the value the promote found and its
// chain reaches the promote; two rules moved one on each side; and one move
// made on both sides, which is the change made twice and not this.
func TestMovesThatDoNotDisagreeAreNotListed(t *testing.T) {
	t.Parallel()
	_, ds := twiceBase(t)
	parent := string(ds[1])
	for name, sides := range map[string][]entry{
		"promote then retire on one branch": {
			{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active},
			{kind: "retire", entity: "rule:go.errors.2", before: model.Active, status: model.Retired},
		},
		"promote, demote, retire on one branch": {
			{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active},
			{kind: "demote", entity: "rule:go.errors.2", before: model.Active, status: model.Proposed},
			{kind: "retire", entity: "rule:go.errors.2", before: model.Proposed, status: model.Retired},
		},
		"two rules, one on each side": {
			{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent},
			{kind: "retire", entity: "rule:go.errors.3", before: model.Proposed, status: model.Retired, number: 3, previous: parent},
		},
		"one move on both sides": {
			{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent},
			{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent},
		},
	} {
		if got := divergedFindings(lifecycle.Gate(twiceGate(t, sides...))); len(got) != 0 {
			t.Errorf("%s: %+v, want no %q", name, got, model.GateDiverged)
		}
	}
}
