package coreapi

import (
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// UnheldPublishers is what check and status say of the publishers of a rulebook
// l pins that is read from its source files, with no name hidden.
func UnheldPublishers(tree port.Tree, l project.Loaded) (model.ProjectCheck, []model.StatusWarning) {
	as := func(name string) string { return name }
	return publisherChecks(tree, l, nil, nil, as, model.ProjectCheck{}), publisherWarnings(tree, l, nil, nil, as)
}
