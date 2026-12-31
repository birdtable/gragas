package coreapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnOldIDUsedTwiceInTheRuleLinesIsRefusedByName: the store refuses the row
// with no word of which id it is, so the lines are read for it first.
func TestAnOldIDUsedTwiceInTheRuleLinesIsRefusedByName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, lines, says string }{
		{"on two rules", `{"id":"go.a.1","aliases":["go.b.9"],"statement":"s"}` + "\n" + `{"id":"go.a.2","aliases":["go.b.9"],"statement":"s"}`,
			"go.b.9 is an old id of go.a.1 and of go.a.2"},
		{"twice on one", `{"id":"go.a.1","aliases":["go.b.9","go.b.9"],"statement":"s"}`,
			"go.b.9 is listed twice in the aliases of go.a.1"},
	} {
		// no store is seeded: a load that reaches it fails the test
		_, err := loadTables(context.Background(), porttest.NewWorld(t).Ports().Store, []model.StoreFile{{Name: format.RuleLinesFile, Data: []byte(c.lines + "\n")}})
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: loadTables = %v, want the rulebook refused with %q", c.name, err, c.says)
		}
	}
}
