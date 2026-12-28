package release_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

func strRule(id string, s model.Strength, bs ...model.Binding) model.Rule {
	r := rule(id, model.Active, bs...)
	r.Strength = s
	return r
}

func bumpOf(t *testing.T, old, now model.Bundle) release.Bumped {
	t.Helper()
	b, err := release.Bump(release.Diff(old, now, bySeverity), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestBumpTableOverEveryRowOfS11: each rule of S11 gives its level and its
// version, and a mixed diff takes the highest. Risk: a major missed, so a
// project that passed fails on a minor.
func TestBumpTableOverEveryRowOfS11(t *testing.T) {
	t.Parallel()
	b := func(sev model.Severity, key string) model.Binding { return bind("t", key, sev, 1, 1) }
	retired := strRule("a.b.1", model.Must)
	retired.Status = model.Retired
	retiredShould := strRule("a.b.1", model.Should)
	retiredShould.Status = model.Retired
	withSuccessor := retiredShould
	withSuccessor.ReplacedBy = "a.b.2"
	renamed := strRule("a.b.9", model.Must)
	renamed.Aliases = []model.RuleID{"a.b.1"}
	explained := strRule("a.b.1", model.Must)
	explained.Reasoning = &model.Reasoning{}
	explained.Reasoning.Definition = "because"
	scoped := withScope(strRule("a.b.1", model.Must), []string{"x"})
	demoted := func(id string, st model.Status, bs ...model.Binding) model.Rule {
		r := strRule(id, model.Must, bs...)
		r.Status = st
		return r
	}
	cases := []struct {
		name     string
		old, now []model.Rule
		want     release.Level
		version  string
	}{
		{"must removed", []model.Rule{strRule("a.b.1", model.Must)}, nil, release.LevelMajor, "2.0.0"},
		{"must retired", []model.Rule{strRule("a.b.1", model.Must)}, []model.Rule{retired}, release.LevelMajor, "2.0.0"},
		{"must weakened", []model.Rule{strRule("a.b.1", model.Must)}, []model.Rule{strRule("a.b.1", model.Should)}, release.LevelMajor, "2.0.0"},
		{"must scope changed is weakened", []model.Rule{strRule("a.b.1", model.Must)}, []model.Rule{scoped}, release.LevelMajor, "2.0.0"},
		{"id retired without successor", []model.Rule{strRule("a.b.1", model.Should)}, []model.Rule{retiredShould}, release.LevelMajor, "2.0.0"},
		{"should removed", []model.Rule{strRule("a.b.1", model.Should)}, nil, release.LevelMajor, "2.0.0"},
		{"retired with successor", []model.Rule{strRule("a.b.1", model.Should)}, []model.Rule{withSuccessor}, release.LevelMinor, "1.3.0"},
		{"binding loosened on a must", []model.Rule{strRule("a.b.1", model.Must, b("error", "k"))}, []model.Rule{strRule("a.b.1", model.Must, b("warning", "k"))}, release.LevelMajor, "2.0.0"},
		{"binding cannot compare on a must", []model.Rule{strRule("a.b.1", model.Must, bind("t", "k", "error", 1, 1))}, []model.Rule{strRule("a.b.1", model.Must, bind("t", "k", "error", 2, 1))}, release.LevelMajor, "2.0.0"},
		{"binding removed on a must, entry kept by another rule", []model.Rule{strRule("a.b.1", model.Must, b("error", "k")), strRule("a.b.2", model.Must, b("error", "k"))}, []model.Rule{strRule("a.b.1", model.Must), strRule("a.b.2", model.Must, b("error", "k"))}, release.LevelMajor, "2.0.0"},
		{"rung 6 binding removed on a must", []model.Rule{strRule("a.b.1", model.Must, bind("t", "k", "error", 1, model.MaxRung))}, []model.Rule{strRule("a.b.1", model.Must)}, release.LevelMajor, "2.0.0"},
		{"binding moved on a must", []model.Rule{strRule("a.b.1", model.Must, b("error", "k"))}, []model.Rule{strRule("a.b.1", model.Must, b("error", "j"))}, release.LevelMajor, "2.0.0"},
		{"preset entry removed", []model.Rule{strRule("a.b.1", model.Should, b("error", "k"))}, []model.Rule{strRule("a.b.1", model.Should)}, release.LevelMajor, "2.0.0"},
		{"must demoted to proposed, rung 6 bindings only", []model.Rule{demoted("a.b.1", model.Active, bind("t", "k", "error", 1, model.MaxRung))}, []model.Rule{demoted("a.b.1", model.Proposed, bind("t", "k", "error", 1, model.MaxRung))}, release.LevelMajor, "2.0.0"},
		{"must demoted to proposed, no binding", []model.Rule{demoted("a.b.1", model.Trial)}, []model.Rule{demoted("a.b.1", model.Proposed)}, release.LevelMajor, "2.0.0"},
		{"must demoted to proposed, entry shared", []model.Rule{demoted("a.b.1", model.Active, b("error", "k")), strRule("a.b.2", model.Must, b("error", "k"))}, []model.Rule{demoted("a.b.1", model.Proposed, b("error", "k")), strRule("a.b.2", model.Must, b("error", "k"))}, release.LevelMajor, "2.0.0"},
		{"should demoted to proposed", []model.Rule{strRule("a.b.1", model.Should)}, []model.Rule{func() model.Rule { r := strRule("a.b.1", model.Should); r.Status = model.Proposed; return r }()}, release.LevelMinor, "1.3.0"},
		{"must demoted from active to trial", []model.Rule{demoted("a.b.1", model.Active)}, []model.Rule{demoted("a.b.1", model.Trial)}, release.LevelMajor, "2.0.0"},
		{"must demoted from trial to proposed", []model.Rule{demoted("a.b.1", model.Trial)}, []model.Rule{demoted("a.b.1", model.Proposed)}, release.LevelMajor, "2.0.0"},
		{"must promoted from proposed to trial", []model.Rule{demoted("a.b.1", model.Proposed)}, []model.Rule{demoted("a.b.1", model.Trial)}, release.LevelMinor, "1.3.0"},
		{"must promoted from proposed to active", []model.Rule{demoted("a.b.1", model.Proposed)}, []model.Rule{demoted("a.b.1", model.Active)}, release.LevelMinor, "1.3.0"},
		{"should demoted from active to trial", []model.Rule{strRule("a.b.1", model.Should)}, []model.Rule{func() model.Rule { r := strRule("a.b.1", model.Should); r.Status = model.Trial; return r }()}, release.LevelMinor, "1.3.0"},
		{"trial to active", []model.Rule{demoted("a.b.1", model.Trial)}, []model.Rule{demoted("a.b.1", model.Active)}, release.LevelMinor, "1.3.0"},
		{"rule added", nil, []model.Rule{strRule("a.b.1", model.Must)}, release.LevelMinor, "1.3.0"},
		{"binding tightened", []model.Rule{strRule("a.b.1", model.Must, b("warning", "k"))}, []model.Rule{strRule("a.b.1", model.Must, b("error", "k"))}, release.LevelMinor, "1.3.0"},
		{"preset entry added", []model.Rule{strRule("a.b.1", model.Should)}, []model.Rule{strRule("a.b.1", model.Should, b("error", "k"))}, release.LevelMinor, "1.3.0"},
		{"renumbered", []model.Rule{strRule("a.b.1", model.Must)}, []model.Rule{renamed}, release.LevelMinor, "1.3.0"},
		{"explanation", []model.Rule{strRule("a.b.1", model.Must)}, []model.Rule{explained}, release.LevelPatch, "1.2.4"},
		{"nothing", []model.Rule{strRule("a.b.1", model.Must)}, []model.Rule{strRule("a.b.1", model.Must)}, release.LevelPatch, "1.2.4"},
		{"mixed takes the highest", []model.Rule{strRule("a.b.1", model.Must), strRule("a.b.2", model.Must)}, []model.Rule{explained, strRule("a.b.3", model.Must)}, release.LevelMajor, "2.0.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := bumpOf(t, bundle("1.2.3", c.old...), bundle("1.2.4", c.now...))
			if got.Level != c.want || got.Version != c.version {
				t.Fatalf("got %v %s, want %v %s (%v)", got.Level, got.Version, c.want, c.version, got.Behind)
			}
			if c.name != "nothing" && len(got.Behind) == 0 {
				t.Fatal("no rule behind the bump")
			}
		})
	}
}

// TestBumpNamesTheRulesBehindIt: the reasons are those at the winning level.
func TestBumpNamesTheRulesBehindIt(t *testing.T) {
	t.Parallel()
	old := bundle("1.2.3", strRule("a.b.1", model.Must), strRule("a.b.2", model.Must))
	now := bundle("1.2.4", strRule("a.b.2", model.Must), strRule("a.b.3", model.Must))
	got := bumpOf(t, old, now)
	if len(got.Behind) != 1 || got.Behind[0].Rule != "a.b.1" || got.Behind[0].Why != release.WhyMustRemoved {
		t.Fatalf("behind = %v", got.Behind)
	}
}

// TestBumpBeforeOnePointOhIsNotSpecial: S11 has no such clause.
func TestBumpBeforeOnePointOhIsNotSpecial(t *testing.T) {
	t.Parallel()
	d := release.Diff(bundle("0.3.1", strRule("a.b.1", model.Must)), bundle("x"), bySeverity)
	got, err := release.Bump(d, "0.3.1")
	if err != nil || got.Version != "1.0.0" {
		t.Fatalf("got %v %v", got.Version, err)
	}
}

// TestFirstReleaseTakesTheDeclaredVersion: S68.
func TestFirstReleaseTakesTheDeclaredVersion(t *testing.T) {
	t.Parallel()
	got, err := release.FirstRelease("3.1.4")
	if err != nil || got.Version != "3.1.4" || got.Changelog() != "first release" || !got.First {
		t.Fatalf("got %+v %v", got, err)
	}
	if _, err := release.FirstRelease("v1"); err == nil {
		t.Fatal("a version that is not major.minor.patch was taken")
	}
}

func TestBumpRefusesAPreviousVersionThatIsNotOne(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"", "1.2", "1.2.x", "01.2.3", "1.2.3-rc1", "-1.2.3", "1..3", "1.2.3+build.5", "v1.2.3", "18446744073709551616.0.0"} {
		if _, err := release.Bump(release.Delta{}, v); err == nil {
			t.Errorf("%q was taken", v)
		}
	}
}

func TestExceeds(t *testing.T) {
	t.Parallel()
	if !release.Exceeds(release.LevelMajor, release.LevelMinor) || release.Exceeds(release.LevelMinor, release.LevelMinor) {
		t.Fatal("Exceeds is wrong")
	}
}

// TestAddingAChangeNeverLowersTheBump (property): over generated pairs of
// bundles, a further edit of the new bundle that cannot undo a change already
// in the diff, re-diffed, never gives a smaller bump: a rule added, a rule
// present in both dropped, a must of both demoted to proposed. Risk: a later
// change that hides a major.
func TestAddingAChangeNeverLowersTheBump(t *testing.T) {
	t.Parallel()
	bump := func(old, now model.Bundle) release.Level {
		got, err := release.Bump(release.Diff(old, now, bySeverity), "1.2.3")
		if err != nil {
			t.Fatal(err)
		}
		return got.Level
	}
	for seed := range int64(400) {
		r := &gen{state: uint64(seed)}
		a, b := generated(r, "1"), generated(r, "2")
		base := bump(a, b)
		inA, was := map[model.RuleID]bool{}, map[model.RuleID]model.Status{}
		for _, x := range a.Book.Rules {
			inA[x.ID], was[x.ID] = true, x.Status
		}
		edits := map[string]func(model.Bundle) model.Bundle{
			"add": func(c model.Bundle) model.Bundle {
				c.Book.Rules = append(slices.Clone(c.Book.Rules), strRule("zz.extra.1", model.Should))
				return c
			},
		}
		for i, x := range b.Book.Rules {
			if !inA[x.ID] {
				continue
			}
			edits[fmt.Sprint("drop ", x.ID)] = func(c model.Bundle) model.Bundle {
				c.Book.Rules = slices.Delete(slices.Clone(c.Book.Rules), i, i+1)
				return c
			}
			for _, to := range []model.Status{model.Trial, model.Proposed} {
				// A demotion that lands on the status the old release had would undo
				// a promotion, which is a change that may lower the bump: skip it.
				if x.Strength != model.Must || x.Status == model.Retired || x.Status == to || was[x.ID] == to {
					continue
				}
				edits[fmt.Sprint("demote ", x.ID, " to ", to)] = func(c model.Bundle) model.Bundle {
					c.Book.Rules = slices.Clone(c.Book.Rules)
					c.Book.Rules[i].Status = to
					return c
				}
			}
		}
		for name, edit := range edits {
			if got := bump(a, edit(b)); got < base {
				t.Fatalf("seed %d, %s: %v fell to %v", seed, name, base, got)
			}
		}
	}
}

// TestNoCodePathAcceptsATypedVersion: the only version taken in is the last
// tag's and identity's declared one; Bump and FirstRelease are the whole
// surface that names a version, and neither has a parameter for the next one.
func TestNoCodePathAcceptsATypedVersion(t *testing.T) {
	t.Parallel()
	if got, err := release.Bump(release.Delta{}, "1.2.3"); err != nil || strings.Contains(got.Version, "typed") || got.Version != "1.2.4" {
		t.Fatalf("got %+v %v", got, err)
	}
}

// TestBumpTakesEveryVersionTheOldReadingTook: the one reading of a release's
// version (model.ParseReleaseVersion) takes what bump.go's own reading took,
// any three numbers up to 64 bits with no zero before a digit, and the next
// version is worked out from it as before.
// Planted failure: a version the old reading took refused, or the next
// version counted from the wrong part.
func TestBumpTakesEveryVersionTheOldReadingTook(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ previous, patch string }{
		{"0.0.0", "0.0.1"},
		{"1.2.3", "1.2.4"},
		{"10.20.30", "10.20.31"},
		{"18446744073709551615.0.0", "18446744073709551615.0.1"},
	} {
		got, err := release.Bump(release.Delta{}, c.previous)
		if err != nil || got.Version != c.patch {
			t.Errorf("Bump(empty, %q) = %q, %v; want %q", c.previous, got.Version, err, c.patch)
		}
		if first, err := release.FirstRelease(c.previous); err != nil || first.Version != c.previous {
			t.Errorf("FirstRelease(%q) = %q, %v; want it taken unchanged", c.previous, first.Version, err)
		}
	}
}

// TestALooserCheckOfAMustOnTrialIsAMinor: a must on trial before and after
// ships its check as a warning, so a check of it that is looser, or can't be
// compared, is a minor. At every other pair of statuses it is a major.
func TestALooserCheckOfAMustOnTrialIsAMinor(t *testing.T) {
	t.Parallel()
	was := bind("t", "k", "warning", 1, 1)
	changes := map[string]model.Binding{
		"looser":        bind("t", "k", "off", 1, 1),
		"can't compare": bind("t", "k", "warning", 2, 1),
		"tighter":       bind("t", "k", "error", 1, 1),
	}
	at := func(st model.Status, b model.Binding) model.Rule {
		r := strRule("a.b.1", model.Must, b)
		r.Status = st
		return r
	}
	cases := []struct {
		old, now              model.Status
		looser, cant, tighter release.Level
	}{
		{model.Trial, model.Trial, release.LevelMinor, release.LevelMinor, release.LevelMinor},
		{model.Active, model.Active, release.LevelMajor, release.LevelMajor, release.LevelMinor},
		{model.Active, model.Trial, release.LevelMajor, release.LevelMajor, release.LevelMajor},
		{model.Trial, model.Active, release.LevelMajor, release.LevelMajor, release.LevelMinor},
		{model.Proposed, model.Trial, release.LevelMajor, release.LevelMajor, release.LevelMinor},
		{model.Trial, model.Proposed, release.LevelMajor, release.LevelMajor, release.LevelMajor},
	}
	for _, c := range cases {
		for name, want := range map[string]release.Level{"looser": c.looser, "can't compare": c.cant, "tighter": c.tighter} {
			t.Run(string(c.old)+" to "+string(c.now)+", "+name, func(t *testing.T) {
				t.Parallel()
				got := bumpOf(t, bundle("1.2.3", at(c.old, was)), bundle("1.2.4", at(c.now, changes[name])))
				if got.Level != want {
					t.Fatalf("got %v, want %v (%v)", got.Level, want, got.Behind)
				}
			})
		}
	}
}
