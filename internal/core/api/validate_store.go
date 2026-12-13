package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ValidateRulebook loads the rulebook's files into the store with the
// published tables, every rule over them (contract.TableChecks) and the named
// definitions, so the store refuses rows that break a key or a rule, and
// closes it. The error is the store's, wrapped, and matches whatever the
// store's refusal matches.
func ValidateRulebook(ctx context.Context, s port.Store, files []model.StoreFile) error {
	rb, err := s.Load(ctx, contract.Tables(), contract.TableChecks(), link.Definitions(), files)
	if err != nil {
		return fmt.Errorf("validate: the rulebook does not load: %w", err)
	}
	if err := rb.Close(); err != nil {
		return fmt.Errorf("validate: close the store: %w", err)
	}
	return nil
}
