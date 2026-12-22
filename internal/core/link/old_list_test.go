package link_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestAListOlderThanTheTestedVersionIsAFinding: the list is held to the newest
// version the tested set names for its tool; one read at that version or later,
// one that names no version and a tool the set does not name give none.
// Risk: a rule the tool added since the list was read going unseen.
func TestAListOlderThanTheTestedVersionIsAFinding(t *testing.T) {
	t.Parallel()
	book := model.Book{Identity: model.RulebookIdentity{Tested: &model.Tested{Tools: []model.Version{
		{Name: "lint-a", Version: "1.2.0"}, {Name: "lint-a", Version: "1.10.0"}, {Name: "lint-b", Version: "2.0.0"}, {Name: "lint-c", Version: "1.0.0"},
	}}}}
	got := link.Findings(link.Facts{Book: book, Lists: map[string]model.Upstream{
		"lint-a": {Tool: "lint-a", ToolVersion: "1.2.0"},
		"lint-b": {Tool: "lint-b", ToolVersion: "2.0.0"},
		"lint-c": {Tool: "lint-c"},
		"lint-d": {Tool: "lint-d", ToolVersion: "0.1.0"},
	}})
	if len(got) != 1 || got[0].Kind != model.GateOldList || got[0].File != "upstream/lint-a.flat.json" {
		t.Errorf("findings %+v, want lint-a's list alone", got)
	}
}
