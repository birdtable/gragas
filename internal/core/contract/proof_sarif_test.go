package contract

import (
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestProofResultsMapEachKindToItsOwnCheckAtItsRule: one finding of each
// proof kind comes out under the check of its kind, at its rule's file and
// line, in a document the real SARIF schema takes; a kind that is not a proof
// kind names no check, and the document is refused (gates.plants.1).
func TestProofResultsMapEachKindToItsOwnCheckAtItsRule(t *testing.T) {
	t.Parallel()
	var found []model.GateFinding
	for i, k := range model.ProofKinds() {
		found = append(found, model.GateFinding{Kind: k, Entity: "rule:go.errors.1", Msg: "the binding of lint-a: " + string(k), Fix: "mend it", File: "book/rules/errors.yaml", Line: 3 + i})
	}
	tool := Tool{Name: "gragas", Version: "1.2.3", Checks: ProofChecks()}
	got, err := EncodeFindings(tool, ProofResults(found))
	if err != nil {
		t.Fatal(err)
	}
	_, s := world(t, schemaFiles(t))
	if v, err := Validate(SARIF, got, s); err != nil || len(v.Findings) != 0 {
		t.Errorf("Validate(the proof SARIF) = %v, %v, want no findings", v.Findings, err)
	}
	var doc struct {
		Runs []struct {
			Results []struct {
				RuleID    string `json:"ruleId"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct{ URI string }    `json:"artifactLocation"`
						Region           struct{ StartLine int } `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, r := range doc.Runs[0].Results {
		loc := r.Locations[0].PhysicalLocation
		if r.RuleID != model.ProofCheck(found[i].Kind) || seen[r.RuleID] || loc.ArtifactLocation.URI != "book/rules/errors.yaml" || loc.Region.StartLine != 3+i {
			t.Errorf("result %d = %+v, want %s at book/rules/errors.yaml:%d", i, r, model.ProofCheck(found[i].Kind), 3+i)
		}
		seen[r.RuleID] = true
	}
	stray := []model.GateFinding{{Kind: model.GateTrial, Msg: "a trial"}}
	if _, err := EncodeFindings(tool, ProofResults(stray)); err == nil {
		t.Error("a gate finding encoded under the proof checks, want it refused")
	}
}
