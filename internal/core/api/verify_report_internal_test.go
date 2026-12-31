package coreapi

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

func TestVerifyCountsARuleAsHoldingOnlyWhenEveryBindingPassed(t *testing.T) {
	t.Parallel()
	lint := model.Binding{Tool: "lint", Target: model.TargetConfig, Key: "no-x"}
	format := model.Binding{Tool: "fmt", Target: model.TargetConfig, Key: "width"}
	reader := model.Binding{Tool: "review", Rung: model.MaxRung, Key: "asked"}
	cell := func(rule model.RuleID, b model.Binding, got model.Truth) model.Cell {
		return model.Cell{Binding: proof.BindingText(b.Ref(rule)), Result: got}
	}
	rules := []model.Rule{
		{ID: "passed", Bindings: []model.Binding{lint}},
		{ID: "failed", Bindings: []model.Binding{lint, format}},
		{ID: "half", Bindings: []model.Binding{lint, format}},
		{ID: "read", Bindings: []model.Binding{reader}},
		{ID: "unbound"},
	}
	got := verifyAnswers(rules, []proof.Job{{Tool: "lint", Config: []model.File{{Path: ".lintrc"}, {Path: "sub/more.json"}}}}, verifyReasons{notReady: map[string]string{"fmt": "no version found"}}, []model.Cell{
		cell("passed", lint, model.TruthPass),
		cell("failed", lint, model.TruthFail),
		cell("half", lint, model.TruthPass),
	})
	want := []model.VerifyRule{
		{Rule: "passed", Answer: model.VerifyHolds},
		{Rule: "failed", Answer: model.VerifyNotHolding, Breaks: []model.VerifyBreak{{Tool: "lint", Files: []string{".lintrc", "sub/more.json"}, Setting: "no-x"}}, Unrun: true},
		{Rule: "half", Answer: model.VerifyNotChecked, Why: "fmt is not ready: no version found", Unrun: true},
		{Rule: "read", Answer: model.VerifyNotChecked, Why: "a reader judges it, not a tool"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
