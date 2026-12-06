package release_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// deriveFrom is the derivation of now over a previous release holding one rule,
// with the table of actions and one rulebook mapped toward as values.
func deriveFrom(t *testing.T, prev *model.Bundle, now model.Bundle) release.Derived {
	t.Helper()
	toward := mapBook("other", rule("r1", model.Active))
	d, err := release.Derive(now, release.Derivation{
		Previous: prev,
		Actions:  table(),
		Toward:   []release.Toward{{Book: toward, Compare: func(_, _ model.Rule) (model.MapMark, bool) { return "", false }}},
	})
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	return d
}

// TestTheBumpChangelogAndMapAreDerivedFromTheInputStruct: a release that adds a
// rule is a minor bump of the previous version, its changelog holds the one
// entry with the table's phrase, and its declared map toward another rulebook
// is written as the row says.
func TestTheBumpChangelogAndMapAreDerivedFromTheInputStruct(t *testing.T) {
	t.Parallel()
	prev := bundle("1.0.0", nil, rule("r1", model.Active))
	now := bundle("1.1.0", nil, rule("r1", model.Active), rule("r2", model.Active))
	now.Release.Date = "2026-12-06"
	now.Book.RuleMaps = []model.RuleMapDecl{{Toward: "other", Rows: []model.RuleMapRow{{Left: "r1", Arrived: "r1", Mark: model.MapSame, Reason: "the same"}}}}
	d := deriveFrom(t, &prev, now)
	if d.Bumped.Level != release.LevelMinor || d.Bumped.Version != "1.1.0" || d.Bumped.First {
		t.Errorf("bump %+v; want minor to 1.1.0", d.Bumped)
	}
	if len(d.Refusals) > 0 {
		t.Errorf("refusals %v; want none", d.Refusals)
	}
	if got := d.Changelog; got.Version != "1.1.0" || got.Bump != "minor" || len(got.Entries) != 1 ||
		got.Entries[0].Entity != "r2" || got.Entries[0].Change != model.ChangeAdded || got.Entries[0].ConsumerAction == "" {
		t.Errorf("changelog %+v; want one added entry for r2 with a consumer action", got)
	}
	want := []model.BundleRuleMap{{Toward: "other", Rows: []model.RuleMapRow{{Left: "r1", Arrived: "r1", Mark: model.MapSame, Reason: "the same"}}}}
	if len(d.RuleMaps) != 1 || d.RuleMaps[0].Toward != "other" || !slices.Equal(d.RuleMaps[0].Rows, want[0].Rows) {
		t.Errorf("rule maps %+v; want %+v", d.RuleMaps, want)
	}
}

// TestAReleaseWhoseVersionIsNotTheBumpIsRefused: a release named 1.0.1 that
// adds a rule is refused, naming the version its changes make.
func TestAReleaseWhoseVersionIsNotTheBumpIsRefused(t *testing.T) {
	t.Parallel()
	prev := bundle("1.0.0", nil, rule("r1", model.Active))
	now := bundle("1.0.1", nil, rule("r1", model.Active), rule("r2", model.Active))
	d := deriveFrom(t, &prev, now)
	if len(d.Refusals) != 1 || !strings.Contains(d.Refusals[0].Why, "1.1.0") {
		t.Errorf("refusals %v; want one naming 1.1.0", d.Refusals)
	}
}

// TestAFirstReleaseAddsEveryRuleAndIsMajor: with no previous release every rule
// is an added entry and the bump is major, as the contract's first release is.
func TestAFirstReleaseAddsEveryRuleAndIsMajor(t *testing.T) {
	t.Parallel()
	d := deriveFrom(t, nil, bundle("1.0.0", nil, rule("r1", model.Active), rule("r2", model.Active)))
	got := d.Changelog
	if d.Bumped.Level != release.LevelMajor || got.Bump != "major" || len(got.Entries) != 2 || len(d.Refusals) > 0 {
		t.Fatalf("derived %+v; want a major release of two entries and no refusal", d)
	}
	for _, e := range got.Entries {
		if e.Change != model.ChangeAdded {
			t.Errorf("entry %s is %s; want added", e.Entity, e.Change)
		}
	}
}

// TestAPriorReleaseWhoseBundleWasNotHandedInIsRefused: the guard for the first
// release's case. Control above: the same bundle with no prior release is not.
func TestAPriorReleaseWhoseBundleWasNotHandedInIsRefused(t *testing.T) {
	t.Parallel()
	d, err := release.Derive(bundle("1.1.0", nil, rule("r1", model.Active)), release.Derivation{Actions: table(), PriorRelease: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Refusals) != 1 || !strings.Contains(d.Refusals[0].Why, "not handed in") {
		t.Errorf("refusals %v; want one naming the missing bundle", d.Refusals)
	}
}
