package coreapi_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

const guardedRow = `{"checker_proof":"%s","checker_second_reviewer":true,"name":"mine","owners":[{"checker_publishers":false,"owner_id":"ada"},{"checker_publishers":true,"owner_id":"bob"}]}` + "\n"

// governedBranch is the gate of check over a branch that changes field of a
// rulebook with the two checker guards, by decision new and decision govern,
// and adds the files of beside. It answers the gate's findings.
func governedBranch(t *testing.T, proof model.ProofLevel, field, value string, beside map[string]string) []model.GateFinding {
	t.Helper()
	ctx := context.Background()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	w.Instant(ruleStoreAt())
	p := w.Ports()
	row := strings.Replace(guardedRow, "%s", string(proof), 1)
	base := map[string]string{"history.jsonl": "", "rulebook.json": row, rulesAt: ruleLineA}
	root := w.Seed("/book", base)
	plan, err := coreapi.PlanDecisionNew(ctx, p, model.ChangeAsk{Root: root}, "me", barred,
		model.NewDecisionRecord{Slug: "longer", Title: "Longer", Text: "A release is a week.", Rejected: []string{"keep it"}})
	ruleApplied(t, p, root, plan, err)
	plan, err = coreapi.PlanDecisionGovern(ctx, p, model.ChangeAsk{Root: root}, "me", barred,
		model.GovernRulebook{Decision: "longer", Field: field, Value: value})
	ruleApplied(t, p, root, plan, err)
	head := maps.Clone(base)
	for _, name := range []string{"history.jsonl", "rulebook.json", "decisions.jsonl"} {
		text, ok := w.File(root, name)
		if !ok {
			t.Fatalf("the commands wrote no %s", name)
		}
		head[name] = text
	}
	maps.Copy(head, beside)
	return gateOfTables(t, base, head, proof, field, value)
}

// gateOfTables runs check over base as the merge base and head as HEAD, with
// the fake store answering each rulebook.json its own book.
func gateOfTables(t *testing.T, base, head map[string]string, proof model.ProofLevel, field, value string) []model.GateFinding {
	t.Helper()
	was := model.Governance{CheckerProof: proof, CheckerSecondReviewer: true, CheckerPublishers: []string{"bob"}}
	is := was
	switch field {
	case "checker_second_reviewer":
		is.CheckerSecondReviewer = value == "true"
	case "checker_proof":
		is.CheckerProof = model.ProofLevel(value)
	case "checker_publishers":
		is.CheckerPublishers = []string{"ada", "bob"}
	}
	var seed porttesting.StoreSeed
	for _, side := range []struct {
		row  string
		book model.Book
	}{
		{base["rulebook.json"], model.Book{Identity: model.RulebookIdentity{Name: "mine", Owners: []string{"ada", "bob"}, Governance: was}}},
		{head["rulebook.json"], model.Book{Identity: model.RulebookIdentity{Name: "mine", Owners: []string{"ada", "bob"}, Governance: is}, Decisions: []model.Decision{{Slug: "longer"}}}},
	} {
		seed.HoldBook(strings.ReplaceAll(side.row, "\n", " ")+"\n", format.LoadQueries(), side.book)
	}
	w := porttesting.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.SeedStore(seed)
	w.Instant(ruleStoreAt())
	root := w.Seed(checkRepoRoot, head)
	w.SeedRepo(root, checkRepo(base, head))
	out, ref := check(t, w, root, "origin/main")
	if ref != nil {
		t.Fatalf("refused: %+v", ref)
	}
	return out.Gate
}

// loosened fails unless got is the one finding of field's loosening beside
// the file named.
func loosened(t *testing.T, got []model.GateFinding, field, file string) {
	t.Helper()
	if len(got) != 1 || got[0].Kind != model.GateLoosened || got[0].Entity != "governance."+field ||
		!strings.Contains(got[0].Msg, file) || !strings.Contains(got[0].Fix, "a pull request of its own") {
		t.Errorf("governance.%s: %+v, want its loosening beside %s", field, got, file)
	}
}

func buildScript() map[string]string {
	return map[string]string{"tools/build.sh": "go build ./check\n"}
}

// TestASecondReviewerTurnedOffBesideAnotherFileIsAFinding: the branch turns
// the guard off with its entry and changes a file that is no row and no built
// checker.
// Risk: a branch switches the second reviewer off and ships its own check in
// the same change.
func TestASecondReviewerTurnedOffBesideAnotherFileIsAFinding(t *testing.T) {
	t.Parallel()
	got := governedBranch(t, model.ProofSandboxed, "checker_second_reviewer", "false", buildScript())
	loosened(t, got, "checker_second_reviewer", "tools/build.sh")
}

// TestASecondReviewerTurnedOffAloneIsNoFinding: what decision new and
// decision govern write is the whole of the branch.
// Risk: the guard can never be loosened.
func TestASecondReviewerTurnedOffAloneIsNoFinding(t *testing.T) {
	t.Parallel()
	if got := governedBranch(t, model.ProofSandboxed, "checker_second_reviewer", "false", nil); len(got) != 0 {
		t.Errorf("alone: %+v, want nothing", got)
	}
}

// TestALowerCheckerProofBesideAnotherFileIsAFinding: sandboxed to isolated,
// and to none, are loosenings; isolated to sandboxed is stricter and goes with
// anything.
// Risk: a branch lowers the proof its own checks must reach.
func TestALowerCheckerProofBesideAnotherFileIsAFinding(t *testing.T) {
	t.Parallel()
	for _, value := range []string{string(model.ProofIsolated), ""} {
		got := governedBranch(t, model.ProofSandboxed, "checker_proof", value, buildScript())
		loosened(t, got, "checker_proof", "tools/build.sh")
	}
	if got := governedBranch(t, model.ProofIsolated, "checker_proof", string(model.ProofSandboxed), buildScript()); len(got) != 0 {
		t.Errorf("a stricter level: %+v, want nothing", got)
	}
}

// TestAPublisherAddedWithItsChecksIsNoFinding: a publisher is added with its
// entry in the change that brings the publisher's check.
// Risk: a first publisher and its checks cannot land together.
func TestAPublisherAddedWithItsChecksIsNoFinding(t *testing.T) {
	t.Parallel()
	row := map[string]string{"tools.jsonl": `{"tool_id":"golangci-lint","description":"the tool golangci-lint"}` + "\n"}
	got := governedBranch(t, model.ProofSandboxed, "checker_publishers", "bob,ada", row)
	if slices.ContainsFunc(got, func(f model.GateFinding) bool { return f.Kind == model.GateGovernance || f.Kind == model.GateLoosened }) {
		t.Errorf("a publisher added: %+v, want no governance finding", got)
	}
}
