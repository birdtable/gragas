package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// refusedOf is what the release is refused over: what the derivation refuses,
// what the bundle's checker code and its resolved chain are refused over, and
// each open entry conflict of the book, its base's lines with it.
// One a decision settles passes: the release holds the decision, and a project
// takes the winner from it.
func refusedOf(plan ReleasePlan, got release.Derived) []model.BundleRefusal {
	out := slices.Concat(got.Refusals, plan.Bundle.Refusals)
	for _, c := range plan.Bundle.Chain.Conflicts {
		if c.Open() {
			out = append(out, link.ConflictRefusal(c))
		}
	}
	return out
}

// lockRefusals are the findings on locked rules as what a release is refused
// over.
func lockRefusals(found []model.Finding) []model.BundleRefusal {
	out := make([]model.BundleRefusal, len(found))
	for i, f := range found {
		out[i] = model.BundleRefusal{Subject: f.Entity, Why: f.Msg}
	}
	return out
}

// noteRefusals is the refusal of an empty note on a release that is not the
// first: a note of blanks takes the place of the proposed one and says nothing.
func noteRefusals(plan ReleasePlan) []model.BundleRefusal {
	if plan.First || strings.TrimSpace(plan.Changelog.Note) != "" {
		return nil
	}
	return []model.BundleRefusal{{
		Subject: "release " + plan.Version,
		Why:     "its note is empty: write what the release changes, or give no note and take the proposed one",
	}}
}
