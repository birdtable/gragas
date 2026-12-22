package contract

import (
	"slices"

	"github.com/birdtable/gragas/internal/port"
)

// LoaderChecks are the refusals the reader of a rulebook's YAML makes that
// hold of the rows too and that no key or column check of the tables holds,
// and a check of every foreign key. Each query returns the id of every row
// that breaks its rule.
func LoaderChecks() ([]port.TableCheck, error) {
	keys, err := keyChecks()
	if err != nil {
		return nil, err
	}
	return slices.Concat(
		bindingChecks(),
		referenceChecks(),
		shapeChecks(),
		keys,
	), nil
}
