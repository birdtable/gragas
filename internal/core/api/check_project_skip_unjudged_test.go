package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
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

// TestAMustRuleOfAToolOutsideItsPluginsVersionsEndsNotReady: a tool installed at
// a version its plugin does not serve, with a must rule in play that nothing
// clears, ends the check not ready: one row names the tool, the version, the
// folder, the plugin's range, the rules and the step, and no finding says it
// again. Where a waiver or a skip of the whole project clears the rule, or the
// rule is a should, the version is a finding that ends nothing.
//
// Risk: a must rule judged for one version of a tool passes on another.
// Planted: the skip not asked; the waiver not asked; the tool's rules left out
// of Unread; the row left out.
func TestAMustRuleOfAToolOutsideItsPluginsVersionsEndsNotReady(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		version  string
		skips    []model.Skip
		waived   bool
		strength model.Strength
		found    int
		ends     model.Word
	}{
		"a version served":     {version: "1.5.0", strength: model.Must, ends: model.Done},
		"a version not served": {version: "9.0.0", strength: model.Must, ends: model.NotReady},
		"and the rule waived":  {version: "9.0.0", strength: model.Must, waived: true, found: 1, ends: model.Done},
		"and the rule skipped": {version: "9.0.0", strength: model.Must, skips: []model.Skip{{Rule: "go.errors.1"}}, found: 1, ends: model.Done},
		"a should rule alone":  {version: "9.0.0", strength: model.Should, found: 1, ends: model.Done},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.json": "{}\n", "cells/lint-a-" + c.version + "/cell.toml": "a package\n"}
			if c.waived {
				files[project.ExemptionsFile] = jsonLine(exemptYAML)
			}
			book := projBook(goRules(changed(rule("go.errors.1", "active", "lint-a", "k"), func(r *model.Rule) { r.Strength = c.strength })),
				func(b *model.Book) { b.Identity = testedIdentity("0.1.0") })
			w, l, a := releaseWorldOn(t, book, "2.5.0", "v1.0.0", files)
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions, p.Facts.InstalledAt = ">=1.0.0 <2.0.0", []string{"cells/lint-a-{version}/cell.toml"}
			p.Facts.Needs = []string{plugin.FeatureInstalledAt}
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
			}
			l.Pin.Skips = c.skips
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			said := "lint-a " + c.version + ", installed in the folder ."
			var found int
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, said) {
					found++
					if f.Fails() {
						t.Errorf("the version ends the check as a finding: %+v", f)
					}
				}
			}
			var rows []model.NotChecked
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, said) {
					rows = append(rows, n)
				}
			}
			if found != c.found || got.Word() != c.ends {
				t.Errorf("%d findings of the version and the run ends %s, want %d and %s\n%+v\n%+v", found, got.Word(), c.found, c.ends, got.Findings, got.NotChecked)
			}
			if c.ends != model.NotReady {
				if len(rows) > 0 || len(got.Unread) > 0 {
					t.Errorf("rows %+v and unread %v, want none", rows, got.Unread)
				}
			} else if len(rows) != 1 || rows[0].Tool != "lint-a" || rows[0].Bindings != 1 || rows[0].Cause != model.CauseVersion ||
				!slices.Equal(got.Unread, []model.RuleID{"go.errors.1"}) || got.NotJudged() != 1 {
				t.Errorf("rows %+v and unread %v, want one row of lint-a and its rule", rows, got.Unread)
			} else {
				for _, want := range []string{">=1.0.0 <2.0.0", "not judged: go.errors.1", "install a version its plugin serves", "a release of the plugin that serves 9.0.0"} {
					if !strings.Contains(rows[0].Msg, want) {
						t.Errorf("the row %q lacks %q", rows[0].Msg, want)
					}
				}
			}
			if waived := slices.ContainsFunc(got.Exempt, func(s string) bool { return strings.HasPrefix(s, "go.errors.1 is not judged, and ") }); waived != c.waived {
				t.Errorf("exempt %q, want the waiver said: %t", got.Exempt, c.waived)
			}
		})
	}
}
