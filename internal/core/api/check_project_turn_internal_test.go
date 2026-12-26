package coreapi

import (
	"context"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// The turn is given up while a plugin reads, so two reads are in flight at
// once, and each holds it again when its answer is judged.
func TestReadsOverlapAndJudgingDoesNot(t *testing.T) {
	t.Parallel()
	var turn sync.Mutex
	var inFlight sync.WaitGroup
	inFlight.Add(2)
	entries := outOfTurn(&turn, func(string) (audit.EntriesCall, string, string) {
		return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
			inFlight.Done()
			// returns only once both reads are here
			inFlight.Wait()
			return plugin.EntriesResponse{}, nil
		}, "", ""
	})
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			turn.Lock()
			defer turn.Unlock()
			call, _, _ := entries("a")
			if _, err := call(context.Background(), plugin.PlanRequest{}); err != nil {
				t.Error(err)
			}
			if turn.TryLock() {
				t.Error("a read came back without the turn")
				turn.Unlock()
			}
		})
	}
	wg.Wait()
}
