package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAMustRuleSkippedForTheProjectIsNotAskedToBeJudged holds the finding of a
// must rule no run judges, as its plugin does not open, to the pin's lines of
// skip.
// Planted failures: a skip of the whole project leaves the finding; one with in,
// or one that has ended, takes it away.
func TestAMustRuleSkippedForTheProjectIsNotAskedToBeJudged(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		skip model.Skip
		want int
	}{
		"for as long as it stands":  {model.Skip{Rule: "go.errors.1"}, 0},
		"until a day to come":       {skipAt("go.errors.1", ".", "2027-01-01"), 0},
		"in a folder":               {skipAt("go.errors.1", "internal", "2027-01-01"), 1},
		"until a day that has gone": {skipAt("go.errors.1", ".", "2026-01-01"), 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, true, nil)
			servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-b").OpenErr = errors.New("the plugin does not open")
			l.Pin.Skips = []model.Skip{c.skip}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if f := ofKind(got, model.GateNotJudged); len(f) != c.want {
				t.Errorf("findings %+v, want %d", f, c.want)
			}
		})
	}
}

// TestAMustRuleSkippedForTheProjectIsNotCountedUnread: the rules a check names
// as unread, for want of an installed build, leave out one that a skip of the
// whole project leaves out.
// Planted failure: liveRows in the place of the lookup at out.Unread.
func TestAMustRuleSkippedForTheProjectIsNotCountedUnread(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		skips []model.Skip
		want  []model.RuleID
	}{
		"not skipped": {nil, []model.RuleID{"go.errors.1"}},
		"skipped":     {[]model.Skip{{Rule: "go.errors.1"}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, true, nil)
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			from := "node_modules"
			p.Facts.ResolveFrom, p.Facts.Build = &from, nil
			p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
			l.Pin.Skips = c.skips
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Unread, c.want) {
				t.Errorf("unread %v, want %v", got.Unread, c.want)
			}
		})
	}
}

// TestNoCIStepIsAskedForARuleSkippedForTheProject: a tool whose must rules are
// all skipped for the whole project misses no CI step, and no line says it is
// waived: the skip is listed by itself.
// Planted failure: liveRows in the place of the lookup the CI look is given.
func TestNoCIStepIsAskedForARuleSkippedForTheProject(t *testing.T) {
	t.Parallel()
	line := "{tool} run"
	for name, c := range map[string]struct {
		skips []model.Skip
		want  bool
	}{
		"not skipped": {nil, true},
		"skipped":     {[]model.Skip{{Rule: "go.errors.1"}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, true, nil)
			servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a").Facts.Wiring = &plugin.Wiring{RunLine: &line}
			a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			l.Pin.Skips = c.skips
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			missing := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
				return f.Kind == model.GateWiringMissing && strings.Contains(f.Msg, "lint-a holds go.errors.1")
			})
			waived := slices.ContainsFunc(got.Exempt, func(s string) bool { return strings.Contains(s, "the CI step of") })
			if missing != c.want || waived {
				t.Errorf("findings %+v, exempt %v, want a missing step: %t", got.Findings, got.Exempt, c.want)
			}
		})
	}
}
