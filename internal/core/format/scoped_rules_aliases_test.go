package format

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestScopedRulesReadARulesOldIDs: a line of a pin that names a rule by an id
// it had before is matched where facts ask which rules a package has in scope.
// Planted failure: the rules read without their old ids.
func TestScopedRulesReadARulesOldIDs(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "a.b.2", Statement: "b", Aliases: []model.RuleID{"a.b.1"}}}}
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{Selects: tablesOf(book, "in force", nil)})
	p := w.Ports()
	rb, err := p.Store.Load(context.Background(), oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ScopedRules(context.Background(), rb)
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.RuleID{"a.b.1"}; len(got) != 1 || !slices.Equal(got[0].Aliases, want) {
		t.Fatalf("rules %+v, want a.b.2 with the old id %v", got, want)
	}
}
