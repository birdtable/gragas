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

// TestAMustRuleOfAToolOutsideItsPluginsVersionsIsCountedUnread: the must rules of
// a tool installed at a version its plugin does not serve count as held by
// nobody, less one that a skip of the whole project leaves out. The version is a
// finding that ends no check, and no row names the tool.
// Planted failures: the skip not asked; the tool's rules left out of Unread.
func TestAMustRuleOfAToolOutsideItsPluginsVersionsIsCountedUnread(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		version string
		skips   []model.Skip
		found   int
		want    []model.RuleID
	}{
		"a version served":     {"1.5.0", nil, 0, nil},
		"a version not served": {"9.0.0", nil, 1, []model.RuleID{"go.errors.1"}},
		"and the rule skipped": {"9.0.0", []model.Skip{{Rule: "go.errors.1"}}, 1, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, true, map[string]string{"cells/lint-a-" + c.version + "/cell.toml": "a package\n"})
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions, p.Facts.InstalledAt = ">=1.0.0 <2.0.0", []string{"cells/lint-a-{version}/cell.toml"}
			p.Facts.Needs = []string{plugin.FeatureInstalledAt}
			l.Pin.Skips = c.skips
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var found int
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "lint-a "+c.version+", installed in the folder .") {
					found++
					if f.Fails() {
						t.Errorf("the version ends the check: %+v", f)
					}
				}
			}
			if found != c.found || !slices.Equal(got.Unread, c.want) {
				t.Errorf("%d findings of the version and unread %v, want %d and %v\n%+v\n%+v", found, got.Unread, c.found, c.want, got.Findings, got.NotChecked)
			}
			if slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Tool == "lint-a" && strings.Contains(n.Msg, "version") }) {
				t.Errorf("a row of the version names the tool: %+v", got.NotChecked)
			}
		})
	}
}
