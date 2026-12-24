package coreapi_test

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// endsOn is the word of a check whose only findings are want, each of a kind
// that fails it.
func endsOn(want []string) model.Word {
	if len(want) == 0 {
		return model.Done
	}
	return model.Findings
}

// failsOn says whether p holds a finding of one of the kinds that fails it.
func failsOn(p model.ProjectCheck, kinds []model.GateKind) bool {
	return slices.ContainsFunc(p.Findings, func(f model.GateFinding) bool {
		return slices.Contains(kinds, f.Kind) && f.Fails()
	})
}
