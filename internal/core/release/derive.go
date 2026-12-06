// This file derives what a release's bundle says of its own change: the bump,
// the changelog and the rule maps (docs/spec.md 16.9). It is pure over one
// input struct, whose every part is a value the caller reads: the previous
// bundle, the table of consumer actions and the rulebooks mapped toward. It
// reads no file, port or clock, so the same values are always the same
// derivation. The caller that reads them is coreapi's.

package release

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// Toward is a rulebook a rule map is made toward, with how the bindings of
// two of its rules compare.
type Toward struct {
	// Book is the rulebook mapped toward; its name is the one a declared map
	// names.
	Book model.Book
	// Compare says what a rule arrived at asks against the rule left.
	Compare Compare
}

// Derivation is everything the bump, the changelog and the rule maps are
// derived from, beside the bundle they are derived for.
type Derivation struct {
	// Previous is the bundle of the last release. Its version is what the
	// bump is counted from.
	Previous *model.Bundle
	// First says this is the first release, with no release before it. Only
	// then may Previous be nil: every rule of the release is added and the
	// bump is major, as the contract's first release is. A nil Previous
	// without First is a release whose last bundle was not handed in, and
	// is refused.
	First bool
	// Compare is how two bindings of one entry compare, which sets whether a
	// binding was tightened or loosened. nil reads none as comparable.
	Compare CompareBinding
	// Actions is the closed table of consumer actions.
	Actions ActionTable
	// Toward are the rulebooks a map is made toward, one map for each the
	// book declares.
	Toward []Toward
	// NoWarning, DiffLink and Words are the changelog's: see ChangelogInputs.
	NoWarning func(tool string) bool
	DiffLink  func(model.RuleID) string
	Words     Words
}

// Derived is what a Derivation gives for one bundle.
type Derived struct {
	// Bumped is the release's bump from the previous version.
	Bumped Bumped
	// Changelog is this release's changelog.
	Changelog model.ChangelogRelease
	// RuleMaps are the maps toward each rulebook, in the order of Toward.
	RuleMaps []model.BundleRuleMap
	// Refusals are what the release is refused over: a version that is not
	// the bump's, a map whose rows will not hold.
	Refusals []model.BundleRefusal
}

// Derive is the bump, the changelog and the rule maps of b, whose assembled
// fields are all it reads, from d.
func Derive(b model.Bundle, d Derivation) (Derived, error) {
	var out Derived
	var delta Delta
	var err error
	switch {
	case d.Previous == nil && !d.First:
		out.Refusals = append(out.Refusals, model.BundleRefusal{
			Subject: "release " + b.Release.Version,
			Why:     "it is not a first release, and the bundle of the last was not handed in",
		})
		out.Bumped = Bumped{Version: b.Release.Version, Level: LevelMajor}
	case d.Previous == nil:
		if _, err = parseVersion(b.Release.Version); err != nil {
			return Derived{}, fmt.Errorf("reading the version of the first release: %w", err)
		}
		delta = Diff(model.Bundle{}, b, d.Compare)
		out.Bumped = Bumped{Version: b.Release.Version, Level: LevelMajor}
	default:
		delta = Diff(*d.Previous, b, d.Compare)
		if out.Bumped, err = Bump(delta, d.Previous.Release.Version); err != nil {
			return Derived{}, err
		}
		if out.Bumped.Version != b.Release.Version {
			out.Refusals = append(out.Refusals, model.BundleRefusal{
				Subject: "release " + b.Release.Version,
				Why:     fmt.Sprintf("its changes are a %s bump of %s, which is %s", out.Bumped.Level, d.Previous.Release.Version, out.Bumped.Version),
			})
		}
	}
	var was []model.CheckerRecord
	if d.Previous != nil {
		was = d.Previous.Code
	}
	out.Changelog, err = Changelog(ChangelogInputs{
		Version: b.Release.Version, Date: b.Release.Date, Bumped: out.Bumped, Delta: delta,
		Was: was, Now: b.Code, Actions: d.Actions, NoWarning: d.NoWarning, DiffLink: d.DiffLink, Words: d.Words,
	})
	if err != nil {
		return Derived{}, err
	}
	for _, m := range b.Book.RuleMaps {
		if !slices.ContainsFunc(d.Toward, func(t Toward) bool { return t.Book.Identity.Name == m.Toward }) {
			out.Refusals = append(out.Refusals, model.BundleRefusal{
				Subject: "the map toward " + m.Toward,
				Why:     "the rulebook it is toward was not handed in",
			})
		}
	}
	for _, t := range d.Toward {
		i := slices.IndexFunc(b.Book.RuleMaps, func(m model.RuleMapDecl) bool { return m.Toward == t.Book.Identity.Name })
		if i < 0 {
			continue
		}
		m, findings, err := RuleMapOf(b.Book, b.Book.RuleMaps[i], t.Book, t.Compare)
		if err != nil {
			return Derived{}, err
		}
		for _, f := range findings {
			out.Refusals = append(out.Refusals, model.BundleRefusal{
				Subject: "the map toward " + m.Toward,
				Why:     string(f.Left) + ": " + f.Message,
			})
		}
		bm := model.BundleRuleMap{Toward: m.Toward}
		for _, r := range m.Rows {
			bm.Rows = append(bm.Rows, model.RuleMapRow{Left: r.Left, Arrived: r.Arrived, Mark: r.Mark, Reason: r.Reason})
		}
		out.RuleMaps = append(out.RuleMaps, bm)
	}
	return out, nil
}
