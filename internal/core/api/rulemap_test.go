package coreapi_test

import (
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const fixtureOther = "../../host/assets/fixture/other"

// fixtureBook is the fixture rulebook below dir as the format reads it, with
// no finding.
func fixtureBook(t *testing.T, dir string) model.Book {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/proposals.schema.json", "v3/block.schema.json", "v3/translations.schema.json", "v3/rulemap.schema.json")
	p := w.Ports()
	loaded, err := format.Load(t.Context(), p.Tree, p.Schema, w.Seed("repo", filesBelow(t, dir)))
	if err != nil || len(loaded.Findings) != 0 || len(loaded.Book.Rules) == 0 {
		t.Fatalf("%s: %d rules, findings %v, %v", dir, len(loaded.Book.Rules), loaded.Findings, err)
	}
	return loaded.Book
}

// TestTheMapOfTheBaseFixtureTowardTheSecondIsAGolden: the declared map the
// base fixture holds, built against the second fixture with link's comparison,
// is the file a release would write. Risk: a change to the comparison, the row
// choice or the encoding that alters a published map unseen.
func TestTheMapOfTheBaseFixtureTowardTheSecondIsAGolden(t *testing.T) {
	t.Parallel()
	base, other := fixtureBook(t, fixtureBase), fixtureBook(t, fixtureOther)
	if len(base.RuleMaps) != 1 {
		t.Fatalf("the base fixture declares %d rule maps, want 1", len(base.RuleMaps))
	}
	// No plugin ranks here: the bindings the two fixtures share hold the same
	// values, which need no rank.
	compare := coreapi.RuleMapCompare(func(string) link.Rank { return nil })
	got, findings, err := release.RuleMapOf(base, base.RuleMaps[0], other, compare)
	if err != nil || len(findings) != 0 {
		t.Fatalf("RuleMapOf: findings %v, %v", findings, err)
	}
	data, err := got.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	configtest.Golden(t, "rulemap-fixture-other.golden", data)
}
