package contract

import (
	"slices"

	"github.com/birdtable/gragas/internal/port"
)

// LoaderChecks are the refusals the reader of a rulebook's YAML makes that
// hold of the rows too and that no key or column check of the tables holds.
// Each query returns the id of every row that breaks its rule.
func LoaderChecks() []port.TableCheck {
	return slices.Concat(
		bindingChecks(),
		referenceChecks(),
	)
}
