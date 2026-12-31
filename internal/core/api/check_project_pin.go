package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pinChecks holds what the pin changes, skips and requires, and the project's
// own rules, words and examples. proven is the claims of the changes that the
// examples bear out.
func pinChecks(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, rep BookReport, out model.ProjectCheck) (model.ProjectCheck, map[claimLine]bool, error) {
	date := dateOf(ask.Today)
	out = listReplaced(skipChecks(l, rep.Book.Rules, date, out), rep.replaced, rep.Book.Rules)
	out = levelChecks(l, rep.Book.Rules, date, out)
	proven := claimsProven(ctx, p, l, rep.Book, ask, loginsThen(rep.names.Mask))
	out = requiredChecks(l, rep.Book, date, out)
	out.Exempt = append(out.Exempt, conflictRows(rep.settledBooks, rep.staleLines, func(s string) string { return textSaid(rep.names, s) })...)
	var err error
	if out, err = changeChecks(withoutStale(l, rep.staleLines), rep.Book, date, claimsSaid{func(s string) string { return textSaid(rep.names, s) }, proven}, out); err != nil {
		return out, proven, err
	}
	if out, err = wordsChecks(p, l, rep.Book.Rules, func(s string) string { return textSaid(rep.names, s) }, out); err != nil {
		return out, proven, err
	}
	if out, err = ownExampleChecks(ctx, ownOf{p, l, ask.OpenHistory}, rep.Book, date, func(s string) string { return textSaid(rep.names, s) }, out); err != nil {
		return out, proven, err
	}
	return out, proven, nil
}
