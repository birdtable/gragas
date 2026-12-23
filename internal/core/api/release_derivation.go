package coreapi

// What a release's bump, changelog and rule maps are derived from, beside the
// bundle (docs/spec.md 16.9): the last release's bundle read into the model's
// types, the closed table of consumer actions, and the books the rule maps are
// toward. The caller reads the bytes of the last bundle and the books;
// nothing here reads a file but the engine's own embedded table.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// actionsFile is the closed table of consumer actions, in the engine's
// embedded folder.
const actionsFile = "release/actions.json"

// bundleDerivationOf is what ask's release is derived from: the last bundle (none
// only for a first release), the action table, the words and the toward books.
func bundleDerivationOf(p port.Ports, ask BundleAsk) (*release.Derivation, error) {
	raw, err := p.Assets.Read(actionsFile)
	if err != nil {
		return nil, fmt.Errorf("read the table of consumer actions: %w", err)
	}
	actions, err := release.ReadActions(raw)
	if err != nil {
		return nil, fmt.Errorf("read the table of consumer actions: %w", err)
	}
	// no plugin ranks a binding here yet (Compare is nil), so a changed binding
	// reads as one that cannot be compared, and a map row as declared
	d := release.Derivation{
		First:   ask.Previous == nil,
		Actions: actions,
		Words:   release.Words{Note: ask.Words.Note, Sentences: ask.Words.Sentences},
	}
	for _, b := range ask.Toward {
		d.Toward = append(d.Toward, release.Toward{Book: b, Compare: func(model.Rule, model.Rule) (model.MapMark, bool) { return "", false }})
	}
	d.Previous = ask.Previous
	return &d, nil
}

// withRefusals is have with each of found it does not already hold, so a
// finding the assembler and the writer both make is named once.
func withRefusals(have, found []model.BundleRefusal) []model.BundleRefusal {
	out := slices.Clone(have)
	for _, f := range found {
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}
