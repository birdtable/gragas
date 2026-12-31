package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheValueThatHoldsIsWrittenIntoRowsOfBindings: a release that lists its
// bindings as rows of their own has the value that holds written there, at the
// rule and entry that have one. Risk: query reads the losing rulebook's value
// from such a release.
func TestTheValueThatHoldsIsWrittenIntoRowsOfBindings(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.a.1", Bindings: []model.Binding{{Tool: "standin", Target: "config", Key: "depth", Value: int64(5)}}}}
	files := []model.StoreFile{{Name: contract.TableFiles()["bindings"], Data: []byte(
		`{"rule_id":"go.a.1","tool_id":"standin","target":"config","entry":"depth","entry_value":10}` + "\n" +
			`{"rule_id":"go.b.1","tool_id":"standin","target":"config","entry":"depth","entry_value":10}` + "\n")}}
	if err := heldValues(rules, files); err != nil {
		t.Fatal(err)
	}
	got := strings.Split(string(files[0].Data), "\n")
	if !strings.Contains(got[0], `"entry_value":5`) || !strings.Contains(got[1], `"entry_value":10`) {
		t.Errorf("the rows are %q", got)
	}
}
