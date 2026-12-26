package link_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReleaseKeepsARuleExemptForOneKind: a release holds a rule that a kind is
// exempt from, over all of the files it names, and lifts only what is exempt
// for every project.
//
// Risk: a rule gone from the release for everybody.
func TestAReleaseKeepsARuleExemptForOneKind(t *testing.T) {
	t.Parallel()
	rules := map[model.RuleID]model.Rule{"go.a.1": {
		ID:    "go.a.1",
		Scope: &model.RuleScope{Paths: []string{"src/**"}},
		Exemptions: []model.Exemption{
			{Kinds: []string{"library"}},
			{Kinds: []string{"library"}, Paths: []string{"src/lib/**"}},
			{Paths: []string{"src/gen/**"}},
		},
	}}
	judged, files, lifted := link.ReleaseReach(rules)("go.a.1")
	if !judged || !slices.Equal(files, []string{"src/**"}) || !slices.Equal(lifted, []string{"src/gen/**"}) {
		t.Errorf("the release's reach is %v, %q, %q", judged, files, lifted)
	}
}
