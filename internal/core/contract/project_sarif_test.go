package contract

import (
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestProjectResultsMapEachKindToItsOwnCheckAtItsFile: one finding of each
// project kind comes out under the check of its kind, at its file and line,
// in a document the real SARIF schema takes; a kind that is not a project
// kind names no check, and the document is refused (gates.plants.1).
func TestProjectResultsMapEachKindToItsOwnCheckAtItsFile(t *testing.T) {
	t.Parallel()
	var found []model.GateFinding
	for i, k := range model.ProjectKinds() {
		found = append(found, model.GateFinding{Kind: k, Msg: "a finding of " + string(k), Fix: "mend it", File: "tools/lint.yml", Line: 3 + i})
	}
	tool := Tool{Name: "gragas", Version: "1.2.3", Checks: ProjectChecks()}
	got, err := EncodeFindings(tool, ProjectResults(found))
	if err != nil {
		t.Fatal(err)
	}
	_, s := world(t, schemaFiles(t))
	if v, err := Validate(SARIF, got, s); err != nil || len(v.Findings) != 0 {
		t.Errorf("Validate(the project SARIF) = %v, %v, want no findings", v.Findings, err)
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
	if len(doc.Runs[0].Results) != len(found) {
		t.Fatalf("%d results, want %d", len(doc.Runs[0].Results), len(found))
	}
	seen := map[string]bool{}
	for i, r := range doc.Runs[0].Results {
		loc := r.Locations[0].PhysicalLocation
		if r.RuleID != model.ProjectCheckID(found[i].Kind) || seen[r.RuleID] || loc.ArtifactLocation.URI != "tools/lint.yml" || loc.Region.StartLine != 3+i {
			t.Errorf("result %d = %+v, want %s at tools/lint.yml:%d", i, r, model.ProjectCheckID(found[i].Kind), 3+i)
		}
		seen[r.RuleID] = true
	}
	stray := []model.GateFinding{{Kind: model.GateTrial, Msg: "a trial"}}
	if _, err := EncodeFindings(tool, ProjectResults(stray)); err == nil {
		t.Error("a gate finding encoded under the project checks, want it refused")
	}
}

// TestAnUninstalledReleaseIsANoteInSARIFOnlyWhereCheckListsIt: the two kinds
// that say nothing is installed are notes where check only lists them, as it
// does without --ci, and fail where it does not. Risk: a report read by a CI's
// screen calls a finding an error that ended no check, or hides one that did.
func TestAnUninstalledReleaseIsANoteInSARIFOnlyWhereCheckListsIt(t *testing.T) {
	t.Parallel()
	for _, kind := range []model.GateKind{model.GateNoBuildInstalled, model.GatePackageNotThere} {
		for _, listed := range []bool{true, false} {
			got := ProjectResults([]model.GateFinding{{Kind: kind, Msg: "nothing is installed", Advisory: listed}})
			if len(got) != 1 || got[0].Notice != listed {
				t.Errorf("%s, listed alone %v: %+v, want a note %v", kind, listed, got, listed)
			}
		}
	}
}
