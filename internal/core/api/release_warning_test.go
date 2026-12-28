package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// warningPlanned plans a release of the base fixture, which has a rule on
// trial bound to golangci-lint, after the release whose folder holds previous,
// nil for a first release. manifest is that of the golangci-lint plugin
// installed, nil for none, and warning what the plugin says when it is opened.
func warningPlanned(t *testing.T, previous map[string]string, manifest []byte, warning bool) (coreapi.ReleasePlan, error) {
	t.Helper()
	w, root := releasableWorld(t, "repo", unblocked(t, nil), porttest.Repo{})
	ask := checkersAsk(t, root, coreapi.Releases{Contracts: w.Ports().Schema})
	if previous != nil {
		w.Seed("/releases/last", previous)
		ask.Previous = "/releases/last"
	}
	b := &porttest.Bundles{}
	p := withBundles(w.Ports(), b)
	p.Plugins = judgedPlugins{Plugins: p.Plugins, b: b}
	if manifest != nil {
		ref := model.PluginRef{Name: shipsTool, Version: "2.0.0"}
		b.Put(string(ask.Root), ref, manifest, listWasm())
		tool := porttest.NewStandinPlugin()
		tool.Facts.Name, tool.Facts.Version, tool.Facts.Tool, tool.Facts.Warning = shipsTool, "2.0.0", shipsTool, warning
		buildsText(tool, standinBuild(false), "a\n")
		w.PluginsOf().Install(string(ask.Root), ref, tool)
	}
	return coreapi.PlanRelease(t.Context(), p, ask)
}

// actionsOf is the consumer action of each entry of plan about a rule.
func actionsOf(plan coreapi.ReleasePlan, rule string) []string {
	var out []string
	for _, e := range plan.Changelog.Entries {
		if e.Entity == rule || strings.HasPrefix(e.Entity, rule+": ") {
			out = append(out, e.ConsumerAction)
		}
	}
	return out
}

// TestATrialRuleSaysHowItsToolShowsIt: a change note says a rule on trial
// fails as an error where its tool has no warning level, shows as a warning
// where it has one, and says neither where the release has no plugin for the
// tool. A plugin that loses its warning level is said for each rule on trial
// bound to its tool, and counts as a tightened check.
//
// Risk: a note says a rule warns while it fails a run. Planted: the warning
// level never asked, or asked only of a binding the release changes.
func TestATrialRuleSaysHowItsToolShowsIt(t *testing.T) {
	t.Parallel()
	const rule = "go.errors.3"
	const fails, unknown = "no warning level, so it fails as an error", "no plugin for this tool"
	says := func(plan coreapi.ReleasePlan, part string) bool {
		return slices.ContainsFunc(actionsOf(plan, rule), func(a string) bool { return strings.Contains(a, part) })
	}
	without := listManifest(shipsTool, "2.0.0")
	with := []byte(strings.Replace(string(without), `"warning": false`, `"warning": true`, 1))

	first, err := warningPlanned(t, nil, without, false)
	if err != nil || !says(first, fails) {
		t.Fatalf("a tool with no warning: %q says %v, refused %v, %v; want it to fail as an error", rule, actionsOf(first, rule), first.Refused, err)
	}
	warned, err := warningPlanned(t, nil, with, true)
	if err != nil || len(actionsOf(warned, rule)) == 0 || says(warned, fails) || says(warned, unknown) {
		t.Errorf("control: a tool with a warning level: %q says %v, %v", rule, actionsOf(warned, rule), err)
	}
	bare, err := warningPlanned(t, nil, nil, false)
	if err != nil || !says(bare, unknown) {
		t.Errorf("no plugin: %q says %v, refused %v, %v; want the note to say the release has none", rule, actionsOf(bare, rule), bare.Refused, err)
	}

	last := map[string]string{}
	for _, f := range warned.Files {
		last[f.Path] = string(f.Data)
	}
	next, err := warningPlanned(t, last, without, false)
	if err != nil || !says(next, fails) || next.Level != "minor" {
		t.Errorf("the warning level lost: %q says %v, level %q, %v; want a minor that says it fails", rule, actionsOf(next, rule), next.Level, err)
	}
	kept, err := warningPlanned(t, last, with, true)
	if err != nil || !kept.Nothing {
		t.Errorf("control: the warning level kept: nothing %v, %q says %v, %v; want nothing to release", kept.Nothing, rule, actionsOf(kept, rule), err)
	}

	silent := []byte(strings.Replace(string(without), `"warning": false, `, "", 1))
	if got, err := warningPlanned(t, nil, silent, false); err == nil || !strings.Contains(err.Error(), "warning") {
		t.Errorf("a manifest that says nothing of warning: refused %v, %v; want the release stopped", got.Refused, err)
	}
}
