package coreapi

// What a release's bump, changelog and rule maps are derived from, beside the
// bundle (docs/spec.md 16.9): the last release's bundle read into the model's
// types, the closed table of consumer actions, and the books the rule maps are
// toward. The caller reads the bytes of the last bundle and the books;
// nothing here reads a file but the engine's own embedded table.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// actionsFile is the closed table of consumer actions, in the engine's
// embedded folder.
const actionsFile = "release/actions.json"

// bundleDerivationOf is what ask's release is derived from: the last bundle (none
// only for a first release), the action table, the words and the toward books.
// A last bundle that does not read is refused, naming why: the bump is counted
// from it, so a release is never derived over one it could not read.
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
	if ask.Previous != nil {
		doc, err := contract.ReadBundle(ask.Previous, contract.Schemas{Check: ask.Contracts, Files: p.Assets})
		if err != nil {
			return nil, fmt.Errorf("read the last release's bundle: %w", err)
		}
		prev := previousOf(doc)
		d.Previous = &prev
	}
	return &d, nil
}

// previousOf is the part of a release's bundle that the next release is
// compared with: its version, date and note, its book (rules with their
// bindings, translations), its checker code and the releases that shipped
// each rule on trial, which the next release carries forward. Nothing else
// of the document is read back.
func previousOf(doc mc.BundleDocument) model.Bundle {
	b := model.Bundle{
		Contract:     string(doc.Contract),
		Release:      model.BundleRelease{Version: string(doc.Release.Version), Date: string(doc.Release.Date), Note: string(doc.Release.ReleaseNote)},
		Released:     doc.Released,
		Book:         bundleBook(doc),
		TrialShipped: contract.TrialShippedOf(doc),
	}
	// the reviewers are not read back: nothing the next release is compared
	// with turns on them
	for _, c := range doc.CheckerCode {
		r := model.CheckerRecord{
			Name: string(c.Name), Publisher: string(c.Publisher), Tool: string(c.Tool), Licence: string(c.Licence),
			Digest: string(c.Digest), TestsPresent: c.TestsPresent,
		}
		b.Code = append(b.Code, r)
	}
	return b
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
