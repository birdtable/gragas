package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FetchPlanAt is project.FetchPlan for the project around start, through
// p's Tree and Remote: what fetch with --apply would do, read from the
// releases cache alone. A pin that cannot be read, no repository or no pin,
// and no git are ErrNotReady with project's words.
func FetchPlanAt(ctx context.Context, p port.Ports, start, pinFile string) (model.Fetch, error) {
	got, err := project.FetchPlan(ctx, p.Tree, p.FileNames, p.Remote, start, pinFile)
	return got, projectNotReady(err)
}

// FetchAt is project.Fetch for the project around start: the release is
// fetched and kept only on the pin's content hash. A release whose hash is
// not the pin's is a *project.HashRefused, which ends refused; the rest is
// as FetchPlanAt says.
func FetchAt(ctx context.Context, p port.Ports, start, pinFile string) (model.Fetch, error) {
	got, err := project.Fetch(ctx, p.Tree, p.FileNames, p.Remote, start, pinFile)
	return got, projectNotReady(err)
}
