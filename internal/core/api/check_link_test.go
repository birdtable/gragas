package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// linkCheckWorld is the preset world, lint-a served by the stand-in, whose
// rules are rules, with a history whose HEAD is its merge base with
// origin/main: the gate's history has nothing to find, and only the link
// can. applied writes the presets first, as preset --apply would.
func linkCheckWorld(t *testing.T, rules string, applied bool) (*porttest.World, model.Root) {
	t.Helper()
	w, root := presetBook(t, rules, nil)
	if applied {
		applyPresets(t, w, root)
	}
	seedBookRepo(w, root, rules)
	return w, root
}

// applyPresets writes the book's presets, as preset --apply would.
func applyPresets(t *testing.T, w *porttest.World, root model.Root) {
	t.Helper()
	c, ref, err := coreapi.Preset(context.Background(), w.Ports(), changeAsk(root, "gragas preset"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(context.Background(), ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
}

// seedBookRepo seeds root's history with HEAD at its merge base with
// origin/main, both holding the preset world's book of rules.
func seedBookRepo(w *porttest.World, root model.Root, rules string) {
	w.SeedRepo(root, checkRepo(map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure, "book/sources.yaml": promoteSources,
		"book/language/go/rules/errors.yaml": rules, "book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	}, nil))
}

// linkKinds are the kinds of fs that are the link's.
func linkKinds(fs []model.GateFinding) []model.GateKind {
	var out []model.GateKind
	for _, f := range fs {
		if slices.Contains(model.LinkKinds(), f.Kind) {
			out = append(out, f.Kind)
		}
	}
	return out
}

// TestACommittedPresetTheBookGeneratesIsCleanAndAMissingOneIsAFinding
// (supply.provenance.4, gates.plants.1): with the preset written, check ends
// done and counts the file it compared; with it not there, the file is a
// "generated preset differs" finding naming it and preset --apply, and check
// ends findings. Risk: a preset that drifts from its rules and ships.
func TestACommittedPresetTheBookGeneratesIsCleanAndAMissingOneIsAFinding(t *testing.T) {
	t.Parallel()
	w, root := linkCheckWorld(t, presetRulesActive(), true)
	out, ref := check(t, w, root, "origin/main")
	if ref != nil || out.Word() != model.Done || len(out.Gate) != 0 || out.Presets != 1 {
		t.Fatalf("the clean control: %+v, %d presets, refused %v", out.Gate, out.Presets, ref)
	}
	w, root = linkCheckWorld(t, presetRulesActive(), false)
	out, _ = check(t, w, root, "origin/main")
	if out.Word() != model.Findings || len(out.Gate) != 1 {
		t.Fatalf("the plant: %+v, word %q", out.Gate, out.Word())
	}
	g := out.Gate[0]
	if g.Kind != model.GatePreset || g.File != presetFile || g.Fix != "gragas preset --apply" ||
		g.Msg != presetFile+" is not what the book generates for lint-a: it is not there" {
		t.Errorf("the plant's finding: %+v", g)
	}
}

// TestABindingToAToolNoPluginServesIsAFindingAndNotARefusal: with only a
// plugin of another tool, the rule binding lint-a is a "binding with no
// adapter" finding naming the rule and how to add a plugin, and check still
// ends on findings, not on the error. Risk: a binding that reaches no preset
// and ships, or a check that cannot run on the book it should judge.
func TestABindingToAToolNoPluginServesIsAFindingAndNotARefusal(t *testing.T) {
	t.Parallel()
	w, root := otherToolWorld(t, presetRulesActive())
	seedBookRepo(w, root, presetRulesActive())
	out, ref := check(t, w, root, "origin/main")
	if ref != nil || out.Word() != model.Findings {
		t.Fatalf("word %q, refused %v", out.Word(), ref)
	}
	if got := linkKinds(out.Gate); !slices.Equal(got, []model.GateKind{model.GateNoAdapter}) {
		t.Fatalf("the link's kinds %v, want one with no adapter: %+v", got, out.Gate)
	}
	g := out.Gate[0]
	if g.Rule != "go.errors.1" || g.Fix != "gragas plugin add <folder>, with a plugin of lint-a" {
		t.Errorf("the finding: %+v", g)
	}
}

// TestAPluginRefusedEndsCheckOnTheError (fail closed): a plugin that cannot
// be opened ends the run on the error, naming it, and lists no finding in
// its place. Risk: a book judged green because its plugin was never asked.
func TestAPluginRefusedEndsCheckOnTheError(t *testing.T) {
	t.Parallel()
	w, root := presetBook(t, presetRulesActive(), nil)
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}}
	p.OpenErr = errors.New("not approved")
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	seedBookRepo(w, root, presetRulesActive())
	ports := w.Ports()
	ask := coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
		OpenHistory: func() (port.History, error) { return ports.History, nil }}
	_, ref, err := coreapi.CheckRulebook(context.Background(), ports, ask)
	if ref != nil || err == nil || !strings.Contains(err.Error(), "could not be opened") {
		t.Errorf("check = %v, %v; want the refused plugin's error", ref, err)
	}
}

// TestAMustRulePlannedPastItsZeroByIsAFinding: an active must rule with no
// binding and a zero-by before the clock's date is listed with the binding to add;
// the same rule due after it is not. Risk: a rule promised and never bound.
func TestAMustRulePlannedPastItsZeroByIsAFinding(t *testing.T) {
	t.Parallel()
	planned := func(date string) string {
		return strings.Replace(presetRulesActive(), "strength: may\n    status: proposed", "strength: must\n    status: active\n    zero_by: \""+date+"\"", 1)
	}
	w, root := linkCheckWorld(t, planned("2027-01-01"), true)
	if out, _ := check(t, w, root, "origin/main"); len(out.Gate) != 0 || len(out.Validation.Findings) != 0 {
		t.Fatalf("the clean control: %+v, validate %+v", out.Gate, out.Validation.Findings)
	}
	w, root = linkCheckWorld(t, planned("2026-01-01"), true)
	out, _ := check(t, w, root, "origin/main")
	if len(out.Gate) != 1 || out.Gate[0].Kind != model.GateZeroBy || out.Gate[0].Rule != "go.errors.2" || out.Gate[0].Fix != "add a binding under bindings in the rule go.errors.2" {
		t.Errorf("the plant: %+v", out.Gate)
	}
}

// TestABookWithFindingsListsThemAndSaysTheLinkWasNotRead: validate's
// findings end check on findings; the link judges no book that has one, and
// the listing says so in place of its findings. Risk: link findings made
// from a book read wrong.
func TestABookWithFindingsListsThemAndSaysTheLinkWasNotRead(t *testing.T) {
	t.Parallel()
	w, root := linkCheckWorld(t, strings.Replace(presetRulesActive(), "    statement: Wrap an error.\n", "    statement: Wrap an error.\n    statement: Twice.\n", 1), false)
	out, ref := check(t, w, root, "origin/main")
	if ref != nil || out.Word() != model.Findings || len(out.Validation.Findings) == 0 || len(linkKinds(out.Gate)) != 0 {
		t.Fatalf("validate %+v, gate %+v, refused %v", out.Validation.Findings, out.Gate, ref)
	}
	if !slices.Contains(out.Unavailable, release.LinkNotRead()) {
		t.Errorf("the listing does not say the link was not read: %+v", out.Unavailable)
	}
}

// TestALinkFindingIsASARIFResultUnderItsKindsCheck: a stale preset is one
// result under its kind's check, at its file, with its fix; a history
// finding beside it is not the link's and is left out. Risk: a SARIF reader
// that cannot tell the link's findings apart.
func TestALinkFindingIsASARIFResultUnderItsKindsCheck(t *testing.T) {
	t.Parallel()
	w, root := linkCheckWorld(t, presetRulesActive(), false)
	out, _ := check(t, w, root, "origin/main")
	found := append(slices.Clone(out.Gate), model.GateFinding{Kind: model.GateTrial, Msg: "a trial"})
	doc, err := coreapi.LinkSARIF(found, "v1.2.3")
	s := string(doc)
	if err != nil || strings.Count(s, `"ruleId"`) != 1 || !strings.Contains(s, `"ruleId": "`+model.LinkCheck(model.GatePreset)+`"`) ||
		!strings.Contains(s, presetFile) || !strings.Contains(s, "gragas preset --apply") || strings.Contains(s, "a trial") {
		t.Errorf("SARIF = %s, %v; want the one preset result", s, err)
	}
}

// TestAPluginWhoseRankFailsEndsCheckAndPresetOnTheError (fail closed): two
// active rules set lint-a source: wrap-errors to values that differ as text, so
// the plugin is asked to rank them, by check and by preset alike; a rank that
// errors ends either run on the plugin's error, naming it, where a rank of the
// same lists no finding. Risk: a broken plugin read as an entry conflict, with
// the fix at the binding, or a preset written with the entry left out.
func TestAPluginWhoseRankFailsEndsCheckAndPresetOnTheError(t *testing.T) {
	t.Parallel()
	rules := strings.Replace(presetRulesActive(), "strength: may\n    status: proposed", "strength: may\n    status: active", 1) +
		"    pairs:\n      - number: 1\n        target: source\n" +
		"    bindings:\n      - tool: lint-a\n        target: source\n        key: wrap-errors\n        value: false\n        severity: error\n"
	for _, breaks := range []bool{false, true} {
		w, root := linkCheckWorld(t, rules, false)
		broken := false
		p := servedBy(w, root, "a-lint", "1.0.0", "lint-a")
		p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
		p.Facts.Extends = true
		p.OnRank = func(plugin.RankRequest) (plugin.RankResponse, error) {
			if broken {
				return plugin.RankResponse{}, &plugin.CallError{Code: plugin.CodeUnsupported, Message: "no"}
			}
			return plugin.RankResponse{Words: []plugin.Word{plugin.WordSame}}, nil
		}
		applyPresets(t, w, root)
		broken = breaks
		ports := w.Ports()
		ask := coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
			OpenHistory: func() (port.History, error) { return ports.History, nil }}
		out, ref, err := coreapi.CheckRulebook(context.Background(), ports, ask)
		if broken {
			if _, _, err := coreapi.Preset(context.Background(), ports, changeAsk(root, "gragas preset")); err == nil || !strings.Contains(err.Error(), "could not rank lint-a at wrap-errors") {
				t.Errorf("a failed rank: preset = %v; want the plugin's error", err)
			}
			if ref != nil || err == nil || !strings.Contains(err.Error(), "could not rank lint-a at wrap-errors") {
				t.Errorf("a failed rank: check = %+v, %v, %v; want the plugin's error", out.Gate, ref, err)
			}
			continue
		}
		if ref != nil || err != nil || len(linkKinds(out.Gate)) != 0 {
			t.Errorf("a rank of the same: check = %+v, %v, %v; want no link finding", out.Gate, ref, err)
		}
	}
}

// TestAnEntryAPluginRefusesIsAFindingAndTheOtherToolsAreStillRead: the plugin
// of lint-a refuses its one entry, so check lists that entry as a finding and
// lint-a's preset as not compared, beside lint-b's preset that is not there;
// preset still ends on the refusal, and a plugin's bug still ends check.
// Risk: one refused entry hides every other finding, or passes as checked.
func TestAnEntryAPluginRefusesIsAFindingAndTheOtherToolsAreStillRead(t *testing.T) {
	t.Parallel()
	rules := strings.Replace(presetRulesActive(), "strength: may\n    status: proposed", "strength: may\n    status: active", 1) +
		"    pairs:\n      - number: 1\n        target: source\n" +
		"    bindings:\n      - tool: lint-b\n        target: source\n        key: log-once\n        severity: error\n"
	for _, code := range []plugin.Code{plugin.CodeRefused, plugin.CodeBug} {
		w, root := linkCheckWorld(t, rules, false)
		p := servedBy(w, root, "standin", "1.0.0", "lint-a")
		p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{}, &plugin.CallError{Code: code, Message: "no row for it", Path: "/packages/0/entries/0/value"}
		}
		b := servedBy(w, root, "b-lint", "1.0.0", "lint-b")
		b.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
		ports := w.Ports()
		out, ref, err := coreapi.CheckRulebook(context.Background(), ports, coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
			OpenHistory: func() (port.History, error) { return ports.History, nil }})
		if code == plugin.CodeBug {
			if err == nil || !strings.Contains(err.Error(), "lint-a could not write its preset") {
				t.Errorf("a bug: check = %+v, %v, %v; want the plugin's error", out.Gate, ref, err)
			}
			continue
		}
		if ref != nil || err != nil || out.Word() != model.Findings || !slices.Equal(linkKinds(out.Gate), []model.GateKind{model.GatePreset, model.GateRefused}) {
			t.Fatalf("check = %+v, %v, %v; want lint-b's preset and lint-a's refusal", out.Gate, ref, err)
		}
		f := out.Gate[len(out.Gate)-1]
		for _, want := range []string{"lint-a", "wrap-errors", "go.errors.1", "no row for it", "first refusal"} {
			if !strings.Contains(f.Msg, want) {
				t.Errorf("the finding %q does not say %q", f.Msg, want)
			}
		}
		if f.Rule != "go.errors.1" || f.Fix != "mend that binding under bindings in the rule go.errors.1" || out.Presets != 1 {
			t.Errorf("finding = %+v, %d presets compared", f, out.Presets)
		}
		if !slices.ContainsFunc(out.Unavailable, func(u model.Unavailable) bool { return u.Name == "the preset of lint-a" }) {
			t.Errorf("lint-a's preset is not listed as unchecked: %+v", out.Unavailable)
		}
		if _, _, err := coreapi.Preset(context.Background(), ports, changeAsk(root, "gragas preset")); err == nil || !strings.Contains(err.Error(), "lint-a could not write its preset") {
			t.Errorf("preset = %v; want it to refuse", err)
		}
	}
}
