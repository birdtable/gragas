package coreapi

// coverage in a project: the same listing a rulebook gives, over the release
// the project's lock names, as the releases cache holds it, and the rules of
// the parts the project records in its pin. Nothing is fetched and nothing is
// written; a pin bumped past the lock changes nothing it says (S14).

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// CoverageProject is the coverage of the release the lock of the project
// around start names, over the rules of the parts its pin records: each rule
// with the tool entries that hold it, or none, and each entry with its rules.
// The answer is a model.Coverage as a rulebook's is, so the table and the
// document are the same ones.
func CoverageProject(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.Coverage, error) {
	if err := ctx.Err(); err != nil {
		return model.Coverage{}, err
	}
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil {
		return model.Coverage{}, err
	}
	book, err := bookAtLock(ctx, p, l, ask)
	if err != nil {
		return model.Coverage{}, err
	}
	book.Rules = slices.DeleteFunc(slices.Clone(book.Rules), func(r model.Rule) bool {
		part, _, _ := strings.Cut(string(r.ID), ".")
		return !slices.Contains(l.Pin.Parts(), part)
	})
	held, err := ViewStanding(ctx, p, nil, book, model.Grid{}, model.Chain{})
	if err != nil {
		return model.Coverage{}, fmt.Errorf("derive what the release holds: %w", err)
	}
	read, refused := heldRulebook(p, l)
	up, err := readUpstream(read.Tree, l.Rulebook, "", p.Schema)
	if r := refused(); r != nil {
		return model.Coverage{}, r
	}
	if err != nil {
		return model.Coverage{}, err
	}
	return link.Coverage(book, held, up), nil
}
