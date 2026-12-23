package coreapi_test

import (
	"errors"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestStatusHoldsTheNamesListToWhatTheBookSays: a refusal of status's read of
// the pinned rulebook hides a name of the list, and a list that cannot be read
// ends status as not ready. Risk: status quotes a pin's part to a screen with
// the name in it. Planted failure: status's read of the book handed no list.
func TestStatusHoldsTheNamesListToWhatTheBookSays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		list  string
		named bool
	}{
		"no list":                    {named: true},
		"a list with the name":       {list: madeUpHash()},
		"a list that cannot be read": {list: "re:(\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := explainWorld(t, nil)
			const pin = ".gragas/pin.json"
			e.files[pin] = strings.Replace(e.files[pin], "part:go", "part:"+madeUpName, 1)
			e.Seed(string(e.root), e.files)
			if _, err := coreapi.FetchAt(t.Context(), e.Ports(), string(e.root), pin, coreapi.FetchAsk{}); err != nil {
				t.Fatalf("fetch the release: %v", err)
			}
			ask := coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Releases: e.ask.Releases, Contracts: e.Ports().Schema}
			if c.list != "" {
				e.SeedOutside("/names", c.list)
				ask.NamesFile = "/names"
			}
			_, err := coreapi.StatusAt(t.Context(), e.Ports(), path.Join(string(e.root)), pin, ask)
			if !errors.Is(err, coreapi.ErrNotReady) {
				t.Fatalf("status = %v, want not ready", err)
			}
			if got := strings.Contains(err.Error(), madeUpName); got != c.named {
				t.Errorf("status = %v, named = %t, want %t", err, got, c.named)
			}
		})
	}
}
