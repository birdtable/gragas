package coreapi_test

import (
	"encoding/json"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestNoPathOfTheFixtureRulebookIsRefused: the bundle gragas makes from the
// rulebook's own fixture is written, so no path it holds is refused by the
// contract's pattern. Control: it holds a rule's path and a pair's path, so
// the pattern had something to judge.
func TestNoPathOfTheFixtureRulebookIsRefused(t *testing.T) {
	t.Parallel()
	b, p := fixtureAssembled(t, "repo", true)
	data, err := coreapi.EncodeBundle(p, b, p.Schema)
	if err != nil {
		t.Fatalf("the fixture's bundle is not written: %v", err)
	}
	var doc struct {
		Rules []struct {
			Exemptions []struct{ Path string }
		}
		Bindings []struct {
			PairPath string `json:"pair_path"`
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	exempted, paired := 0, 0
	for _, r := range doc.Rules {
		for _, e := range r.Exemptions {
			if e.Path != "" {
				exempted++
			}
		}
	}
	for _, x := range doc.Bindings {
		if x.PairPath != "" {
			paired++
		}
	}
	if exempted == 0 || paired == 0 {
		t.Errorf("control: the bundle holds %d exempted paths and %d pair paths; want some of each", exempted, paired)
	}
}
