package coreapi_test

import (
	"encoding/json"
	"os"
	"testing"

	mc "github.com/birdtable/gragas/internal/model/contract"
)

// releaseFacts is what the tests take from the contract fixture's release: the
// versions and the release it was made with, the rulebooks it maps toward, its
// proof grid and tested set, and each rule's standing and marks.
type releaseFacts struct {
	Contract  mc.Contract        `json:"contract"`
	Versions  mc.Versions        `json:"versions"`
	Release   mc.Release         `json:"release"`
	RuleMap   []mc.RuleMap       `json:"rule_map"`
	TestedSet mc.TestedSet       `json:"tested_set"`
	ProofGrid []mc.ProofResult   `json:"proof_grid"`
	Rules     []releaseFactsRule `json:"rules"`
}

type releaseFactsRule struct {
	ID       mc.ID             `json:"id"`
	Standing mc.Standing       `json:"standing"`
	Marks    []mc.StandingMark `json:"marks"`
}

func fixtureFacts(t *testing.T) releaseFacts {
	t.Helper()
	data, err := os.ReadFile("testdata/fixture_facts.json")
	if err != nil {
		t.Fatal(err)
	}
	var out releaseFacts
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("testdata/fixture_facts.json: %v", err)
	}
	return out
}
