package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// storeLoad binds format.StoreLoad to the Store port p holds: the tables and
// checks the contract context declares and the views the link context keeps,
// which only core/api may bring together (arch.ports.6).
func storeLoad(p port.Ports) format.StoreLoad {
	definitions := link.Definitions()
	return func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, contract.Tables(), contract.TableChecks(), definitions, files)
	}
}
