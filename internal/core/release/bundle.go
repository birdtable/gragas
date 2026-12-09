// This file is what a release ships, assembled from the book and from what
// the other contexts derived (docs/spec.md 16.9). It is pure: it reads no
// file, calls no port and reads no clock, so the release's date is an
// argument like the rest. What another context derives, the standing, the
// coverage, the conflicts and the grid, arrives here as an argument, since no
// context imports another (arch.ports.8), and the bundle's bytes are the
// contract context's to write. The package's doc is fetch.go's.

package release

import (
	"github.com/birdtable/gragas/internal/model"
)

// Inputs are what a bundle is assembled from: the book, the versions and the
// release, and what the link, proof and format contexts derived from the same
// book. The caller derives every one from one load, so they describe one tree.
type Inputs struct {
	// Book is the rulebook as the format read it.
	Book model.Book
	// Contract and Engine are the contract version the bundle is written in
	// and the engine's own.
	Contract, Engine string
	// Release is the release's version, date and note: the date is the one
	// clock reading the bundle holds, read by the caller.
	Release model.BundleRelease
	// Released is false for a working build marked unreleased.
	Released bool
	// Held is the standing and marks of each rule, in the order of the rules.
	Held []model.Held
	// Stale says whether a translation's text changed after it was
	// translated; nil reads every translation as current.
	Stale func(model.Translation) bool
	// Guides are the path of each part's guide, by part slug.
	Guides map[string]string
	// Grid is the proof grid and its tested set.
	Grid model.ProofGrid
	// Proof is the cell a binding's proof summary shows, found by what the
	// proof context keys a cell by; false for a binding with no cell. nil
	// reads every binding as having none.
	Proof func(model.BindingRef) (model.Cell, bool)
	// Coverage is both directions of the rulebook.
	Coverage model.Coverage
	// Conflicts are the link context's findings of the open entry conflicts,
	// which the release was made over on a yes.
	Conflicts []model.GateFinding
	// Checkers are the checker code artifacts the rulebook declares.
	Checkers []model.Checker
	// CheckerFiles are the files of each of the rulebook's own artifacts, by
	// name, each path relative to the artifact's folder.
	CheckerFiles map[string][]model.File
	// Carried is the checker code of the parent and of each import, by
	// rulebook name, as the fetch gives it.
	Carried map[string][]model.CheckerArtifact
	// Adapters are the plugin each tool the bindings name is served by.
	Adapters []model.BundleAdapter
	// Presets are the preset file of each tool a plugin writes one for, in
	// the order of the tool and path, each with its digest and how many
	// entries it ships.
	Presets []model.BundlePreset
	// TrialShipped are the releases that shipped each rule on trial, by the
	// rule's id, in release order: this release among them where it ships
	// the rule so. A rule with none is not here.
	TrialShipped map[model.RuleID][]string
	// Derive is what the bump, the changelog and the rule maps are derived
	// from; nil leaves the three as gaps.
	Derive *Derivation
}

// AssembleBundle is the bundle of in: every field of 16.9 whose input is
// built, and a gap naming each field whose input is not. The same inputs are
// always the same bundle: nothing here reads a clock, a path or the order of a
// map.
func AssembleBundle(in Inputs) model.Bundle {
	b := model.Bundle{
		Contract:  in.Contract,
		Engine:    in.Engine,
		Release:   in.Release,
		Released:  in.Released,
		Book:      in.Book,
		Held:      in.Held,
		Guides:    in.Guides,
		Grid:      in.Grid,
		Coverage:  in.Coverage,
		Conflicts: in.Conflicts,
		Checkers:  in.Checkers,
		Adapters:  in.Adapters,
		Presets:   in.Presets,
		// the releases each rule on trial shipped in, which the history at
		// each release tag and this release's own give
		TrialShipped: in.TrialShipped,
	}
	if in.Derive == nil {
		b.Gaps = Underived()
	}
	// the checker code by digest, and what it is refused over, under the
	// governance identity holds and the reviews the history records
	b.Code, b.Refusals = CheckerCode(CheckerInputs{
		Declared:   in.Checkers,
		Files:      in.CheckerFiles,
		Carried:    in.Carried,
		Governance: in.Book.Identity.Governance,
		History:    in.Book.History,
	})
	for _, t := range in.Book.Translations {
		b.Translations = append(b.Translations, model.BundleTranslation{Translation: t, Stale: in.Stale != nil && in.Stale(t)})
	}
	for _, r := range in.Book.Rules {
		for _, x := range r.Bindings {
			if in.Proof == nil {
				break
			}
			ref := x.Ref(r.ID)
			if c, ok := in.Proof(ref); ok {
				if b.Proofs == nil {
					b.Proofs = map[model.BindingRef]model.Cell{}
				}
				b.Proofs[ref] = c
			}
		}
	}
	// the seven numbers of the release, from the truth the caller derived
	b.Health = healthNumbers(HealthOf(HealthTruth{Coverage: in.Coverage, Held: in.Held}, in.Grid, in.Book, in.Book.History, in.Release.Date))
	if in.Derive != nil {
		deriveInto(&b, *in.Derive)
	}
	return b
}

// deriveInto sets the bump, the changelog and the rule maps of b from d, and
// what the release is refused over where they cannot be derived.
func deriveInto(b *model.Bundle, d Derivation) {
	got, err := Derive(*b, d)
	if err != nil {
		got.Refusals = append(got.Refusals, model.BundleRefusal{Subject: "the release's change", Why: err.Error()})
	}
	b.Derived = err == nil
	if err == nil {
		b.Bump, b.Changelog, b.RuleMaps = got.Bumped.Level.String(), got.Changelog, got.RuleMaps
	}
	b.Refusals = append(b.Refusals, got.Refusals...)
}

// healthNumbers are the numbers of the release's own set, as a bundle holds
// them.
func healthNumbers(h Health) []model.BundleNumber {
	var out []model.BundleNumber
	for _, s := range h.Sets {
		if s.Label != HealthLabel {
			continue
		}
		for _, n := range s.Numbers {
			out = append(out, model.BundleNumber{Name: n.Name, Value: n.Value, Reason: n.Reason})
		}
	}
	return out
}

// Underived are the fields a bundle assembled with no derivation names as
// gaps: the bump, the changelog and the rule maps, which a derivation gives.
// The writer refuses such a bundle, naming each.
func Underived() []model.BundleGap {
	return []model.BundleGap{
		{Field: "release.bump", Why: "the bump the release's changelog decides, which no derivation was handed in for"},
		{Field: "changelog", Why: "this release's changelog entries with their consumer actions"},
		{Field: "rule_map", Why: "the map toward each mapped rulebook"},
	}
}
