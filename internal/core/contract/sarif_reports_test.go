package contract

import (
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// The reports of a project and of a proof, which no journey golden holds: the
// standard's schema of SARIF reads these files (internal/host/jsonschema).
func TestAProjectsAndAProofsSARIFAreTheirGoldenBytes(t *testing.T) {
	t.Parallel()
	found := func(kinds []model.GateKind) []model.GateFinding {
		var all []model.GateFinding
		for _, k := range kinds {
			all = append(all, model.GateFinding{Kind: k, Msg: "a finding", Fix: "mend it", File: "tools/lint.yml", Line: 3},
				model.GateFinding{Kind: k, Msg: "a finding with no line", File: "tools/lint.yml"},
				model.GateFinding{Kind: k, Msg: "a finding with no file"})
		}
		return all
	}
	for name, c := range map[string]struct {
		checks  []Check
		results []Result
	}{
		"project.sarif.json": {ProjectChecks(), ProjectResults(found(model.ProjectKinds()))},
		"proof.sarif.json":   {ProofChecks(), ProofResults(found(model.ProofKinds()))},
	} {
		got, err := EncodeFindings(Tool{Name: "gragas", Version: "1.2.3", Checks: c.checks}, c.results)
		if err != nil {
			t.Fatal(err)
		}
		configtest.Golden(t, name, got)
	}
}
