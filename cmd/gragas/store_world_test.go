package main

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheWorldHoldsTheStoreAdapter: the ports main hands the engine carry a
// Store, so a command that needs one finds it; the adapter answers a load of
// no tables with the rulebook's refusal and not a nil panic.
// Planted failure: world leaves Store out, and the test reads a nil port.
func TestTheWorldHoldsTheStoreAdapter(t *testing.T) {
	t.Parallel()
	p := world(nil, config.Config{})
	if p.Store == nil {
		t.Fatal("world: Store = nil, want the adapter")
	}
	if _, err := p.Store.Load(t.Context(), nil, nil, nil, nil); !errors.Is(err, port.ErrRulebookRefused) {
		t.Fatalf("Load of no tables: err = %v, want port.ErrRulebookRefused", err)
	}
}
