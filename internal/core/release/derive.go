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
	// Plugins are how what the release ships beside its rules, and the parent
	// it is over, differ from the last release's. The largest step of them and
	// of the rules is the bump.
	Plugins []PluginStep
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
	NoPlugin  func(tool string) bool
	// LostWarning says a tool had a warning level in the last release and has
	// none in this one. nil says so of none.
	LostWarning func(tool string) bool
	DiffLink    func(model.RuleID) string
	Words       Words
}

// Derived is what a Derivation gives for one bundle.
type Derived struct {
	// rules is the size the rules alone ask, before what ships raised it.
	rules Level
	// Bumped is the release's bump from the previous version.
	Bumped Bumped
	// Changelog is this release's changelog.
	Changelog model.ChangelogRelease
	// RuleMaps are the maps toward each rulebook, in the order of Toward.
	RuleMaps []model.BundleRuleMap
	// Maps are the same maps whole, each with whether its marks were
	// declared, as the release folder's rulemap/<toward>.json writes them.
	Maps []RuleMap
	// Refusals are what the release is refused over: a version that is not
	// the bump's, a map whose rows will not hold.
	Refusals []model.BundleRefusal
}

// Derive is the bump, the changelog and the rule maps of b, whose assembled
// fields are all it reads, from d.
func Derive(b model.Bundle, d Derivation) (Derived, error) {
	out, delta, err := bumpOf(b, d)
	if err != nil {
		return Derived{}, err
	}
	var was []model.CheckerRecord
	if d.Previous != nil {
		was = d.Previous.Code
	}
	out.Changelog, err = Changelog(ChangelogInputs{
		Version: b.Release.Version, Date: b.Release.Date, Bumped: out.Bumped, Delta: delta,
		Was: was, Now: b.Code, Actions: d.Actions, NoWarning: d.NoWarning, NoPlugin: d.NoPlugin, Book: b.Book, DiffLink: d.DiffLink, Words: d.Words, Plugins: d.Plugins, RulesLevel: out.rules,
	})
	if err != nil {
		return Derived{}, err
	}
	out.RuleMaps, out.Maps, out.Refusals, err = ruleMapsOf(b, d, out.Refusals)
	if err != nil {
		return Derived{}, err
	}
	return out, nil
}

// bumpOf is the bump of b and the delta it is counted from, with the refusals
// the version draws: a release with no previous bundle that is not the first,
// or one whose version is not the bump's.
func bumpOf(b model.Bundle, d Derivation) (Derived, Delta, error) {
	var out Derived
	version := b.Release.Version
	if d.Previous == nil {
		if !d.First {
			out.Refusals = append(out.Refusals, model.BundleRefusal{
				Subject: "release " + version,
				Why:     "it is not a first release, and the bundle of the last was not handed in",
			})
			out.Bumped = Bumped{Version: version, Level: LevelMajor}
			return out, Delta{}, nil
		}
		if _, err := model.ParseReleaseVersion(version); err != nil {
			return Derived{}, Delta{}, fmt.Errorf("reading the version of the first release: %w", err)
		}
		out.Bumped = Bumped{Version: version, Level: LevelMajor}
		return out, Diff(model.Bundle{}, b, d.Compare), nil
	}
	delta := lostWarning(Diff(*d.Previous, b, d.Compare), b.Book.Rules, d.LostWarning)
	delta = sharedError(delta, d.Previous.Book, b.Book)
	bumped, err := Bump(delta, d.Previous.Release.Version)
	if err != nil {
		return Derived{}, Delta{}, err
	}
	out.rules = bumped.Level
	if bumped, err = atLeast(bumped, d.Previous.Release.Version, d.Plugins); err != nil {
		return Derived{}, Delta{}, err
	}
	out.Bumped = bumped
	if bumped.Version != version {
		out.Refusals = append(out.Refusals, model.BundleRefusal{
			Subject: "release " + version,
			Why:     fmt.Sprintf("its changes are a %s bump of %s, which is %s", bumped.Level, d.Previous.Release.Version, bumped.Version),
		})
	}
	return out, delta, nil
}

// ruleMapsOf is the map toward each rulebook handed in, with refusals added
// to those given: a declared map with no rulebook handed in, and each finding
// of a map whose rows will not hold.
func ruleMapsOf(b model.Bundle, d Derivation, refusals []model.BundleRefusal) ([]model.BundleRuleMap, []RuleMap, []model.BundleRefusal, error) {
	var maps []model.BundleRuleMap
	var files []RuleMap
	for _, m := range b.Book.RuleMaps {
		if !slices.ContainsFunc(d.Toward, func(t Toward) bool { return t.Book.Identity.Name == m.Toward }) {
			refusals = append(refusals, model.BundleRefusal{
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
			return nil, nil, nil, err
		}
		for _, f := range findings {
			refusals = append(refusals, model.BundleRefusal{
				Subject: "the map toward " + m.Toward,
				Why:     string(f.Left) + ": " + f.Message,
			})
		}
		bm := model.BundleRuleMap{Toward: m.Toward}
		for _, r := range m.Rows {
			bm.Rows = append(bm.Rows, model.RuleMapRow{Left: r.Left, Arrived: r.Arrived, Mark: r.Mark, Reason: r.Reason})
		}
		maps = append(maps, bm)
		files = append(files, m)
	}
	return maps, files, refusals, nil
}
