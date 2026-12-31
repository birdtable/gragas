package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestVerifyDoesNotCountARuleAsHoldingWhereAPackageHasItsOwnConfig: every cell
// passed, and a package reads a config of its own that no job was given, so the
// rule is not checked and names the package.
//
// Risk: a rule is said to hold where a package has it switched off. Planted
// failure: the packages apart are not looked at.
func TestVerifyDoesNotCountARuleAsHoldingWhereAPackageHasItsOwnConfig(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "a", Bindings: []model.Binding{{Tool: "lint", Key: "k"}}}}
	cell := model.Cell{Binding: proof.BindingText(rules[0].Bindings[0].Ref("a")), Result: model.TruthPass}
	got := verifyAnswers(rules, nil, verifyReasons{apart: map[string]string{"lint": "packages/app"}}, []model.Cell{cell})
	want := "not run with the own lint config of packages/app"
	if len(got) != 1 || got[0].Answer != model.VerifyNotChecked || got[0].Why != want || !got[0].Unrun {
		t.Errorf("answers = %+v, want not checked: %s", got, want)
	}
}
