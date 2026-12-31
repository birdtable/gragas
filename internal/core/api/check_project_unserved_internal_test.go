package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARuleNoReleaseShipsNamesItsOwnWayOut: a rule of the release waits for a
// release that binds it at a served target, and a rule of the project's own is
// bound there by the project.
//
// Risk: a project waits for a release to mend a rule that only it can mend.
func TestARuleNoReleaseShipsNamesItsOwnWayOut(t *testing.T) {
	t.Parallel()
	const tool, key = "ast-grep", "no-println"
	for name, c := range map[string]struct {
		own  bool
		want string
	}{
		"a rule of the release": {false, "take a release that binds it at a target its tool's plugin serves, or "},
		"a rule of its own":     {true, "bind it in the project's own rule at a target its tool's plugin serves, or "},
	} {
		book := model.Book{Rules: []model.Rule{{ID: "acme.errors.1", Own: c.own, Status: model.Active, Strength: model.Must,
			Bindings: []model.Binding{{Tool: tool, Target: model.TargetConfig, Key: key}}}}}
		by := pluginTools{book: book, bound: map[string]plugin.Tool{tool: {Targets: []plugin.Target{plugin.TargetSource}}}}
		held := heldOff{elsewhere: func(model.RuleID) bool { return false }, skipped: noRow}
		found, _ := unservedRules(book, []audit.Binding{{Rule: "acme.errors.1", Tool: tool, Key: key}}, by, model.ProjectCheck{}, held)
		if len(found) != 1 || !strings.HasPrefix(found[0].add, c.want) {
			t.Errorf("%s: found %+v, want one whose way out starts %q", name, found, c.want)
		}
	}
}
