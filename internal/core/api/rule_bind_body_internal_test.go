package coreapi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARuleFileToolNeedsTheRulesBody: a tool that keeps each rule in a file of
// its own takes no binding with no value, but one that is off.
// Risk: a rule file with no rule in it is bound.
func TestARuleFileToolNeedsTheRulesBody(t *testing.T) {
	t.Parallel()
	files := plugin.Tool{Config: &plugin.ToolConfig{RuleFiles: &plugin.ConfigRules{}}}
	for name, tc := range map[string]struct {
		tool    plugin.Tool
		binding model.Binding
		refused bool
	}{
		"no body":         {tool: files, binding: model.Binding{Severity: model.SeverityError}, refused: true},
		"blank text":      {tool: files, binding: model.Binding{Severity: model.SeverityError, Value: " "}, refused: true},
		"an empty object": {tool: files, binding: model.Binding{Severity: model.SeverityError, Value: map[string]any{}}, refused: true},
		"an empty list":   {tool: files, binding: model.Binding{Severity: model.SeverityError, Value: []any{}}, refused: true},
		"a body":          {tool: files, binding: model.Binding{Severity: model.SeverityError, Value: map[string]any{"pattern": "a"}}},
		"off":             {tool: files, binding: model.Binding{Severity: model.SeverityOff}},
		"one config file": {tool: plugin.Tool{Config: &plugin.ToolConfig{}}, binding: model.Binding{}},
		"takes no config": {binding: model.Binding{}},
	} {
		if err := bodyGiven(tc.tool, tc.binding); (err != nil) != tc.refused {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// TestAPairTheToolDoesNotTakeSaysTheWayOn: prove words the fix of a pair of
// several files as bind does, since the tool was never asked.
// Risk: a person mends a tool that said nothing.
func TestAPairTheToolDoesNotTakeSaysTheWayOn(t *testing.T) {
	t.Parallel()
	if got := notRunWayOn(fmt.Errorf("go.x.1 pair 1: %w", proof.ErrNoTrees)); !strings.Contains(got, "one file") {
		t.Errorf("got %s", got)
	}
	if got := notRunWayOn(proof.ErrOutput); !strings.Contains(got, "mend what it says") {
		t.Errorf("got %s", got)
	}
}
