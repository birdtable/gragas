package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// saidIfRead sets on a what of unheld the query reads: no history where it
// reads rule_history.
func saidIfRead(ctx context.Context, s port.Store, q model.QueryAsk, files []string, unheld model.QueryUnheld, a *model.QueryAnswer) error {
	if !unheld.History {
		return nil
	}
	var err error
	a.NoHistory, err = readsFrom(ctx, s, q, files, "rule_history", link.Definitions())
	return err
}
