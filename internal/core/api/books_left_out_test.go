package coreapi_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// leftOutProject is a project set up on two rulebooks, each with a rule of the
// part std that sets the stand-in's key a: the first's to true, the second's to
// false, its scope that of scope. The part is not yet taken on.
type leftOutProject struct {
	w      *porttest.World
	root   model.Root
	f      coreapi.ProjectInit
	plugin *porttest.StandinPlugin
}

const (
	firstApart  = "std.errors.9"
	secondApart = "second:std.errors.9"
)

func setUpApart(t *testing.T, scope string) leftOutProject {
	t.Helper()
	var trees []map[string]string
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		value, parts := "true", "std"
		if i == 1 {
			value, parts = "false", scope
		}
		const rules = `"Rules":[`
		if !strings.Contains(tree[format.RulebookFile], rules) {
			t.Fatal("the stand-in bundle has another shape now: plant this again")
		}
		tree[format.RulebookFile] = strings.Replace(tree[format.RulebookFile], rules, rules+
			`{"id":"std.errors.9","statement":"Hold it `+value+`.","strength":"must","status":"active","reasoning":{},"origin":"authored","scope":{"parts":["`+parts+`"]},`+
			`"bindings":[{"tool":"standin","target":"source","key":"a","value":`+value+`,"severity":"error","rung":1,"run_point":"commit"}]},`, 1)
		shipsPlugin(t, tree, "standin", places, append(mergesOwn(), ownConfig()...)...)
		tree["presets/standin/standin.conf"] = presetKeys
		trees = append(trees, tree)
		return tree
	})
	f.ContentHash = porttest.TreeSum(trees[0])
	w.SeedAnnotatedRelease(bookFrom, "v0.9.0", "fixture-parent", trees[0])
	for _, tree := range trees {
		approvesShipped(w, tree)
	}
	p := leftOutProject{w: w, root: root, f: f, plugin: readsPlaced(w, root)}
	w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	return p
}

// written writes the pin's line that leave makes, where one is given.
func (p leftOutProject) written(t *testing.T, leave func(pin map[string]any)) {
	t.Helper()
	if leave == nil {
		return
	}
	var pin map[string]any
	if err := json.Unmarshal([]byte(mustFile(t, p.w, p.root, ".gragas/pin.json")), &pin); err != nil {
		t.Fatal(err)
	}
	leave(pin)
	text, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.w.Ports().Writer.Replace(p.root, ".gragas/pin.json", append(text, '\n')); err != nil {
		t.Fatal(err)
	}
}

// takesPart has init take the part std on, which places the files anew, and
// is the plan's lines.
func (p leftOutProject) takesPart(t *testing.T) string {
	t.Helper()
	f := p.f
	f.Parts, f.Moves = []string{"base", "std"}, true
	out := newProjectInit(t, p.w, p.root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
	}
	var lines []string
	for _, s := range out.Plan.Sections {
		lines = append(lines, s.Lines...)
	}
	return strings.Join(lines, "\n")
}

// copied is the project as it stands, under an absolute root a reader can be
// started in, with the project's own settings of the stand-in.
func (p leftOutProject) copied(t *testing.T) (leftOutProject, coreapi.ProjectAsk) {
	t.Helper()
	files := gitDir()
	for _, path := range []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl", ".gragas/presets/standin/standin.conf"} {
		files[path] = mustFile(t, p.w, p.root, path)
	}
	files[ownAt] = "b on\n"
	p.root = p.w.Seed("/repo", files)
	p.w.SeedRepo(p.root, porttest.Repo{Index: files})
	p.w.SeedOutside("/names", "zorbquux\n")
	p.plugin = readsPlaced(p.w, p.root)
	p.w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	p.w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
	readStandIns(p.w)
	ports := p.w.Ports()
	a := severalAsk(p.w)
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock, Root: p.root}
	readsScratch(&ports, &a)
	return p, a
}

// skipping is the line of skip of rule, in the folders in where one is given.
func skippingLine(rule string, in ...string) func(map[string]any) {
	return func(pin map[string]any) {
		line := map[string]any{"rule": rule, "reason": "ours says the other"}
		if len(in) > 0 {
			line["in"] = in
		}
		pin["skip"] = []any{line}
	}
}

// notTaking is the take of the rulebook at place that names every rule of the
// stand-in's book, and so not the one the two set apart.
func notTaking(t *testing.T, place int) func(map[string]any) {
	t.Helper()
	var take []any
	for _, r := range followedBook(t).Rules {
		take = append(take, map[string]any{"rule": string(r.ID)})
	}
	return func(pin map[string]any) {
		books, _ := pin["rulebooks"].([]any)
		entry, _ := books[place].(map[string]any)
		entry["take"] = take
	}
}

// TestARuleLeftOutOfTwoRulebooksLeavesTheOtherInForce: with one of two rules
// that set a setting two ways left out of the whole project, the other's is in
// the built file and in what check compares the project's own settings with.
// Risk: the refusal says to leave one out, and both go out of force.
func TestARuleLeftOutOfTwoRulebooksLeavesTheOtherInForce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		leave func(t *testing.T) func(map[string]any)
		scope string
		stays string
		value bool
	}{
		"the second skipped":      {leave: func(*testing.T) func(map[string]any) { return skippingLine(secondApart) }, stays: firstApart, value: true},
		"the first skipped":       {leave: func(*testing.T) func(map[string]any) { return skippingLine(firstApart) }, stays: secondApart},
		"the second not taken":    {leave: func(t *testing.T) func(map[string]any) { t.Helper(); return notTaking(t, 1) }, stays: firstApart, value: true},
		"the first not taken":     {leave: func(t *testing.T) func(map[string]any) { t.Helper(); return notTaking(t, 0) }, stays: secondApart},
		"the second not followed": {scope: "elsewhere", stays: firstApart, value: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			scope := c.scope
			if scope == "" {
				scope = "std"
			}
			p := setUpApart(t, scope)
			if c.leave != nil {
				p.written(t, c.leave(t))
			}
			if plan := p.takesPart(t); strings.Contains(plan, "for an open entry conflict") {
				t.Errorf("the plan leaves a rule out for a conflict the project settled:\n%s", plan)
			}
			p, a := p.copied(t)
			var got []plugin.BuildEntry
			p.plugin.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
				for _, pkg := range in.Packages {
					got = append(got, pkg.Entries...)
				}
				return plugin.CompareResponse{}, nil
			}
			if _, err := coreapi.CheckProjectAt(t.Context(), p.w.Ports(), string(p.root), ".gragas/pin.json", a); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Key != "a" || got[0].Value != canon.Bool(c.value) || !slices.Equal(got[0].Rules, []string{c.stays}) {
				t.Errorf("the own settings are compared with %+v, want a=%v of %s", got, c.value, c.stays)
			}
		})
	}
}

// TestARuleSkippedInAFolderSettlesNothing: a line of skip of some folders only
// leaves the rule in the others, so the two still set the setting two ways.
func TestARuleSkippedInAFolderSettlesNothing(t *testing.T) {
	t.Parallel()
	p := setUpApart(t, "std")
	p.written(t, skippingLine(secondApart, "sub"))
	p.written(t, func(pin map[string]any) { pin["tags"] = []any{"part:base", "part:std"} })
	p, a := p.copied(t)
	if _, err := coreapi.CheckProjectAt(t.Context(), p.w.Ports(), string(p.root), ".gragas/pin.json", a); err == nil || !strings.Contains(err.Error(), "a is set two ways") {
		t.Errorf("check = %v, want the refusal", err)
	}
}

// TestBaselineCountsTheRuleThatStays: the findings of the rule that stays are
// recorded, its pair skipped. Risk: the old findings of a rule in force are
// refused as of no rule that was asked about.
func TestBaselineCountsTheRuleThatStays(t *testing.T) {
	t.Parallel()
	p := setUpApart(t, "std")
	p.written(t, skippingLine(secondApart))
	p.takesPart(t)
	p, a := p.copied(t)
	p.plugin.Facts.Provides = append(p.plugin.Facts.Provides, plugin.OpReport)
	p.plugin.Facts.ToolVersions = ">=1.0.0 <2.0.0"
	p.plugin.OnReport = func(plugin.ReportRequest) (plugin.ReportResponse, error) {
		return plugin.ReportResponse{Counts: []plugin.RuleCount{{Rule: firstApart, Path: "a.go", Count: 1}}, Unknown: []string{}}, nil
	}
	a.Files.Baselines = ".gragas/baselines.jsonl"
	p.w.Seed(reportsRoot, map[string]string{"r.txt": "one\n"})
	report := model.CountReport{Dir: reportsRoot, Name: "r.txt", Tool: "standin", Owner: "ana", Ticket: "acme/app#1", ZeroBy: "2027-06-30"}
	ch, r, err := coreapi.Baseline(t.Context(), p.w.Ports(), model.ChangeAsk{Command: "gragas baseline", Applies: "gragas baseline --apply", Who: testWho, Run: "run-9"},
		coreapi.LedgerAsk{Start: string(p.root), PinFile: ".gragas/pin.json", Project: a}, report)
	if err != nil || r != nil {
		t.Fatalf("the count of %s is not taken: %s, %v", firstApart, said(r), err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Errorf("the record ends %s: %v", out.Word, out.Cause)
	}
}
