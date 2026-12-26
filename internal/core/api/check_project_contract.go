package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// namingContract is lines, the plugins that did not open. With no rule of a
// tool left to name it under, a plugin gragas does not take is still named,
// and ends the run.
func namingContract(lines []model.NotChecked, err error, why string) []model.NotChecked {
	if len(lines) > 0 || !errors.Is(err, port.ErrContract) {
		return lines
	}
	return []model.NotChecked{{Tool: audit.Program, Contract: true, Msg: "an installed plugin was not read: " + why}}
}
