package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// landThePin is the way to a nested project of a pin the change adds.
const landThePin = "land the pin alone on the base branch first, and it is a project of its own"

// nestedSinceBase is n without the projects whose pin the change adds: a file
// of the change takes no folder out of the check. Where there is no merge base
// to ask, n stays as it is and says why (Unasked). A merge base that fails to be
// read is an error, which leaves the run not ready.
func nestedSinceBase(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, n project.Nested) (project.Nested, error) {
	if len(n.Projects) == 0 {
		return n, nil
	}
	h, base, why, failed := askBase(ctx, l, ask)
	switch {
	case failed != nil:
		return n, pinNotAsked(p, ask, failed)
	case why != "":
		n.Unasked = why
		return n, nil
	}
	out, err := n.Since(p.FileNames, l, func(pin string) ([]byte, error) { return h.Blob(ctx, l.Root, base, pin) })
	if err != nil {
		return n, pinNotAsked(p, ask, err)
	}
	return out, nil
}

// pinNotAsked is err, a merge base that failed to be read, as a project that is
// not ready, with no listed name in it.
func pinNotAsked(p port.Ports, ask ProjectAsk, err error) error {
	return maskedRefusal(p.Owned, ask.NamesFile, &project.NotReady{
		Why: "whether the pin of a nested project is new since the merge base could not be read: " + err.Error(), Err: err})
}
