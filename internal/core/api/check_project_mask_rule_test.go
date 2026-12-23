package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// quuxMask hides one word.
type quuxMask struct{}

func (quuxMask) Mask(s string) string { return strings.ReplaceAll(s, "quux", "<name>") }

// TestAProjectsFindingHidesAListedNameInItsRule: a cited id that no rule has
// comes from a project's file, so the finding's rule takes the list too.
//
// Risk: the message is masked and the rule beside it is not.
func TestAProjectsFindingHidesAListedNameInItsRule(t *testing.T) {
	t.Parallel()
	in := model.ProjectCheck{Names: quuxMask{}, Findings: []model.GateFinding{{Kind: model.GateCitedRuleMissing, Rule: "go.quux.9"}}}
	if got := coreapi.ProjectDocOf(in, model.Findings).Findings[0].Rule; got != "go.<name>.9" {
		t.Errorf("the rule %q, want it masked", got)
	}
	if in.Findings[0].Rule != "go.quux.9" {
		t.Errorf("the run's own finding was changed: %q", in.Findings[0].Rule)
	}
}
