package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FetchAsk is what fetch with --apply reads the withdrawn list with: State,
// the state file's name relative to the folder that holds .gragas/ ("" reads
// no list), Today, the date YYYY-MM-DD, asked once the list is read, and
// WithdrawnDays, how old the last fetch that
// reached the source may be before a list read from the cache no longer
// speaks for this machine (the withdrawn-age setting), and NamesFile, the
// private names list whose names no refusal says.
type FetchAsk struct {
	State         string
	Today         func() string
	WithdrawnDays int
	NamesFile     string
}

// FetchPlanAt is project.FetchPlan for the project around start, through
// p's Tree and Remote: what fetch with --apply would do, read from the
// releases cache alone. A pin that cannot be read, no repository or no pin,
// and no git are ErrNotReady with project's words, each name of the list at
// ask.NamesFile hidden; a list that cannot be read ends it before the plan.
func FetchPlanAt(ctx context.Context, p port.Ports, start, pinFile string, ask FetchAsk) (model.Fetch, error) {
	if err := fetchNames(p.Owned, ask.NamesFile); err != nil {
		return model.Fetch{}, err
	}
	got, err := plannedFetch(ctx, p, ask.NamesFile, start, pinFile)
	return fetchShown(p.Owned, ask.NamesFile, got, projectNotReady(err))
}

// FetchAt is project.Fetch for the project around start: the release is
// fetched and kept only on the pin's content hash. A release whose hash is
// not the pin's is a *project.HashRefused, and a first pin's that is not what
// its tag states a *project.TagRefused, which both end refused; the rest is
// as FetchPlanAt says. The rulebook's withdrawn list is then read at the
// tip of the release's source and kept in the state file (withdrawnAt).
func FetchAt(ctx context.Context, p port.Ports, start, pinFile string, ask FetchAsk) (model.Fetch, error) {
	if err := fetchNames(p.Owned, ask.NamesFile); err != nil {
		return model.Fetch{}, err
	}
	got, err := fetchedProject(ctx, p, ask.NamesFile, start, pinFile)
	if err != nil || got.State == model.FetchFolder || ask.State == "" {
		return fetchShown(p.Owned, ask.NamesFile, got, projectNotReady(err))
	}
	got, err = withdrawnAt(ctx, p, start, pinFile, ask, got)
	return fetchShown(p.Owned, ask.NamesFile, got, err)
}

// fetchFrom is what project.Fetch brings a release with, over p. No message of
// it cuts a name the list at namesFile holds.
func fetchFrom(p port.Ports, namesFile string) project.FetchFrom {
	return project.FetchFrom{Readers: readersOf(p, SayBeforeCut(p.Owned, namesFile)), Stated: release.TagStates}
}
