package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheAgentFilesOfAJoinStandAPrivateRuleByNumber: a join of a public and a
// private rulebook, in a project whose pin does not say private, writes the
// agent files with the public texts and without the private ones, and check
// finds them as written.
//
// Planted failure: the public rulebook's files are refused for the join, or
// written with a text of the private rulebook, or found edited by check.
func TestTheAgentFilesOfAJoinStandAPrivateRuleByNumber(t *testing.T) {
	t.Parallel()
	s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
		if i == 0 {
			shipsHarness(tree)
		}
		return tree
	}, func(b *model.Book) { b.Identity.Private = true })
	s.optInSeveral(t)

	s.agentsHeld(t, []bool{true, false}, "Return an error")

	for _, f := range s.lock(t).Written {
		if text := mustFile(t, s.w, s.root, f.Path); strings.Contains(text, "Apart.") {
			t.Errorf("%s holds a text of the private rulebook:\n%s", f.Path, text)
		}
	}
	got, err := coreapi.CheckProjectAt(t.Context(), s.served(), string(s.root), ".gragas/pin.json", manifested(s.w))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "by number alone") }) {
		t.Errorf("check does not say the private rules stand by number: %+v", got.NotChecked)
	}
}
