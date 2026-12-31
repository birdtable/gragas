package main

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/scaletest"
)

// TestEveryFileForAgentsStaysWithinItsBudgetAtScale: of a book of 20,000 rules,
// the index, each rule file and a reviewer's file hold no more than their
// budgets, and the reviewer's, which cannot hold its rules, counts the rest.
func TestEveryFileForAgentsStaysWithinItsBudgetAtScale(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Rules(scaleRules)
	if err != nil {
		t.Fatal(err)
	}
	// The first load keeps the speed copy, which the second opens, as the
	// measure asks its questions.
	s, _ := copyingStore(t)
	first, err := b.Load(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	rb, err := b.Load(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	held := func(f model.AgentFile, budget int) {
		t.Helper()
		if f.Text == "" || len(f.Text) > budget {
			t.Errorf("%s holds %d bytes, want 1 to %d", f.Path, len(f.Text), budget)
		}
	}

	index, err := coreapi.AgentIndex(t.Context(), assets.New(), rb, listHarness(), coreapi.AgentSaid{})
	if err != nil {
		t.Fatal(err)
	}
	held(index, project.AgentIndexBudget)

	files, err := coreapi.AgentRules(t.Context(), assets.New(), rb, listHarness(), coreapi.AgentSaid{})
	if err != nil {
		t.Fatal(err)
	}
	// The book spreads its rules over an area's files, so none of these is full.
	// TestARuleFileStaysWithinItsBudget holds one that is.
	if len(files) == 0 {
		t.Error("no rule file")
	}
	for _, f := range files {
		held(f, project.AgentRulesBudget)
	}

	// A commit's files, the fourth question, with and without the proposed rules.
	for _, proposed := range []bool{false, true} {
		found, err := coreapi.RulesForFiles(t.Context(), assets.New(), rb, b.Committed(scaleCommitFiles), proposed)
		if err != nil {
			t.Fatalf("a commit's files, proposed %t: %v", proposed, err)
		}
		if len(found.Groups) == 0 {
			t.Errorf("a commit's files, proposed %t: no rule", proposed)
		}
	}

	// A pair of some length, so that the reviewer's file has pairs to drop.
	code := model.PairText{File: "good.ts", Text: strings.Repeat("const held = true;\n", 20)}
	pair := func(_ model.RuleID, number int) (*model.RulePair, error) {
		return &model.RulePair{Number: number, Good: code, Bad: code}, nil
	}
	review, err := coreapi.ReviewFile(t.Context(), assets.New(), rb, pair, plugin.HarnessSpec{Folder: ".harness", Index: "review.md"}, coreapi.AgentSaid{})
	if err != nil {
		t.Fatal(err)
	}
	held(review, project.ReviewFileBudget)
	head, _, _ := strings.Cut(review.Text, "\n## ")
	if !strings.HasSuffix(head, " more: `gragas query review-rules` names every rule a review holds.\n") {
		t.Errorf("the head of %s does not end in the count of the rules left out, so its budget was not reached: %q", review.Path, head)
	}
	t.Logf("%s %d bytes, %d rule files, %s %d bytes", index.Path, len(index.Text), len(files), review.Path, len(review.Text))
}
