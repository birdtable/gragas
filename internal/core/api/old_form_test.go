package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestARulebookKeptAsYAMLIsRefusedWithItsFileAndTheWayOut: a load and a check
// of a folder that holds rulebook.yaml and no tables read no book, and say
// which file it is and what to do.
// Risk: the folder reads as one with no rulebook, and gragas init is offered
// over it.
func TestARulebookKeptAsYAMLIsRefusedWithItsFileAndTheWayOut(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := porttesting.NewWorld(t)
	root := w.Seed("/book", map[string]string{"rules/rulebook.yaml": "name: example\n"})
	_, loaded := coreapi.LoadBook(ctx, w.Ports(), root)
	_, _, checked := coreapi.CheckRulebook(ctx, w.Ports(), coreapi.CheckAsk{Root: root})
	for of, err := range map[string]error{"a load": loaded, "a check": checked} {
		if !errors.Is(err, coreapi.ErrOldForm) || errors.Is(err, coreapi.ErrNoBook) {
			t.Errorf("%s = %v, want the refusal of the old form and not of a folder with no rulebook", of, err)
			continue
		}
		for _, want := range []string{"gragas reads a rulebook from its JSON tables, and this one is kept as YAML", "rules/rulebook.yaml", "rulebook.json", "remove"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s says %q, want %q in it", of, err, want)
			}
		}
	}
}
