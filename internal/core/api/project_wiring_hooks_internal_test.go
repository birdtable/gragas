package coreapi

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAHookPlacedInGitsOwnFolderSaysWhereCheckReadsOne: where init names
// .git/hooks it says once how to have the hooks where check reads them, and
// nothing of it where the project has a hook folder.
//
// Risk: a person does what init prints and check still finds no hook.
func TestAHookPlacedInGitsOwnFolderSaysWhereCheckReadsOne(t *testing.T) {
	t.Parallel()
	places := map[string][]string{
		model.TierPreCommit: {".githooks/pre-commit", ".git/hooks/pre-commit"},
		model.TierPrePush:   {".githooks/pre-push", ".git/hooks/pre-push"},
	}
	for name, c := range map[string]struct {
		repo fstest.MapFS
		said int
	}{
		"no hook folder": {fstest.MapFS{}, 1},
		"a hook folder":  {fstest.MapFS{".githooks/x": {}}, 0},
	} {
		line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
		lines, err := ownLines(ProjectWiringAsk{Line: line, Tiers: TierTable{table: audit.Tiers{Wired: places}}}, wired{repo: c.repo}, nil)
		if err != nil {
			t.Fatal(err)
		}
		said := 0
		for _, l := range lines {
			said += strings.Count(l.Where, toTheRepositorysHooks)
		}
		if said != c.said {
			t.Errorf("%s: said %d times, want %d: %+v", name, said, c.said, lines)
		}
	}
}
