package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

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

// ValidateTables reads the rulebook's table files through the Tree and has
// the Store check them (ValidateRulebook). A rulebook without the files holds
// empty tables. A rulebook the store refuses (port.ErrRulebookRefused) is one finding that carries
// the store's words; a file that cannot be read, a context that is over, a
// failure of the engine during the load and a port set with no Store are errors, so no run passes for want of a check.
func ValidateTables(ctx context.Context, p port.Ports, root model.Root) ([]model.Finding, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if p.Store == nil {
		return nil, fmt.Errorf("validate: the Store port is not filled, so the tables cannot be checked: %w", port.ErrUnavailable)
	}
	var files []model.StoreFile
	for _, name := range slices.Sorted(maps.Values(contract.TableFiles())) {
		data, err := p.Tree.Read(root, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, fmt.Errorf("validate: read %s: %w", name, err)
		default:
			files = append(files, model.StoreFile{Name: name, Data: data})
		}
	}
	if err := ValidateRulebook(ctx, p.Store, files); err != nil {
		if !errors.Is(err, port.ErrRulebookRefused) {
			return nil, err
		}
		return []model.Finding{{Entity: "rulebook tables", Msg: err.Error()}}, nil
	}
	return nil, nil
}
