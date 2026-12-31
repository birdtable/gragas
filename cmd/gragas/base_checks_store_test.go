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

// TestTheLoadHoldsBaseToItsKeysAndTypes: the load refuses a base with a key
// more than it reads, a value that is no text, and publishers that are no list
// of text.
//
// Risk: the store takes a value as text that another reader takes for nothing.
func TestTheLoadHoldsBaseToItsKeysAndTypes(t *testing.T) {
	t.Parallel()
	checks := slices.DeleteFunc(contract.RulebookFileChecks(), func(c port.TableCheck) bool {
		return !strings.Contains(c.Name, " in base ") && !strings.HasPrefix(c.Name, "base holds ")
	})
	names := contract.TableFiles()
	names["rulebook_file"] = "rulebook_file.jsonl"
	const (
		keys      = "base holds name"
		texts     = "in base are text"
		publisher = "publishers in base is a list of text"
	)
	for name, c := range map[string]struct{ member, says string }{
		"no base":                      {"", ""},
		"the six":                      {`,"base":{"name":"a","version":"1","source":"s","fingerprint":"f","publishers":["p"],"take":[]}`, ""},
		"a key more":                   {`,"base":{"name":"a","Source":"s"}`, keys},
		"a source that is a number":    {`,"base":{"source":5}`, texts},
		"a name that is null":          {`,"base":{"name":null}`, texts},
		"a publisher that is a number": {`,"base":{"publishers":[5]}`, publisher},
		"publishers that are text":     {`,"base":{"publishers":"p"}`, publisher},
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
