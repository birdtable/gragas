package coreapi

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnEntryComesBackOnWhereItIsBoundOn: a part that reads an entry back off
// is no answer for a binding that sets it on.
func TestAnEntryComesBackOnWhereItIsBoundOn(t *testing.T) {
	t.Parallel()
	for _, on := range []bool{true, false} {
		r := toolReader{manifest: plugin.Tool{Tool: "lint"}, entries: func(string) (audit.EntriesCall, string, string) {
			return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: on}}}, nil
			}, "1.0.0", ""
		}}
		wanted := []boundEntry{{Tool: "lint", Target: "source", Key: "k", On: true}}
		if got := r.allBack(t.Context(), "rules.yml", []byte("x"), wanted); got != on {
			t.Errorf("read back on=%v: allBack is %v", on, got)
		}
	}
}
