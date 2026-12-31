package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestARulebookFileAsksOnlyForFieldsALineHolds: require in rulebook.json is a
// list of the four fields, each once, and a rulebook without it asks nothing.
//
// Risk: a rulebook asks for a field no line holds, or a mistyped one, and asks
// for nothing unsaid. Planted: a check of requireChecks left out.
func TestARulebookFileAsksOnlyForFieldsALineHolds(t *testing.T) {
	t.Parallel()
	checks := slices.DeleteFunc(contract.RulebookFileChecks(), func(c port.TableCheck) bool {
		return !strings.HasPrefix(c.Name, "require ") && !strings.HasPrefix(c.Name, "a row of require ")
	})
	names := contract.TableFiles()
	names["rulebook_file"] = "rulebook_file.jsonl"
	for name, c := range map[string]struct{ member, says string }{
		"no require":       {"", ""},
		"the four":         {`,"require":["reason","owner","approved_by","review_by"]`, ""},
		"an unknown field": {`,"require":["colour"]`, "a row of require is one of reason, owner, approved_by and review_by"},
		"a field twice":    {`,"require":["owner","owner"]`, "require names a field once"},
		"an empty list":    {`,"require":[]`, "require names a field where rulebook.json writes it"},
	} {
		rb, err := store.New(names, nil).Load(t.Context(), append(contract.Tables(), contract.RulebookFile()), checks, nil,
			[]model.StoreFile{{Name: "rulebook_file.jsonl", Data: []byte(`{"name":"acme"` + c.member + `}` + "\n")}})
		if err == nil {
			_ = rb.Close()
		}
		if c.says == "" && err != nil || c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}
