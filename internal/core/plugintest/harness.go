package plugintest

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A harness plugin serves no tool and answers no operation: gragas reads its
// manifest and runs its module for nothing. Its bundle is held to six checks,
// C1, C2, C3, C5, C25 and C26, and each has to pass.

// IsHarness is whether the manifest says it is a harness plugin's. Every other
// manifest, one of a third kind or of none with it, is held to a tool's checks.
func IsHarness(manifest []byte) bool {
	v, err := canon.Decode(manifest)
	if err != nil {
		return false
	}
	o, ok := v.(canon.Object)
	return ok && text(o["kind"]) == "harness"
}

// RunHarness holds b, a harness plugin's bundle, to its six checks, in order.
func RunHarness(ctx context.Context, e Engine, b Bundle) []model.PluginCheck {
	o, m, c1 := readHarness(b)
	return []model.PluginCheck{
		c1,
		checkHarnessEngine(e, o),
		checkIdentity(b, o),
		checkModule(b),
		checkHarnessOpener(e, b, m),
		checkIdle(ctx, e, b),
	}
}

// readHarness is C1 of a harness plugin: the manifest as an object, when it is
// one, and as its generated type, when the schema holds it. The contract's
// number is C2's to judge, as for a tool.
func readHarness(b Bundle) (canon.Object, *plugin.Harness, model.PluginCheck) {
	v, err := canon.Decode(b.Manifest)
	if err != nil {
		return nil, nil, result(1, []string{"plugin.json is not one JSON document: " + err.Error()})
	}
	o, ok := v.(canon.Object)
	if !ok {
		return nil, nil, result(1, []string{"plugin.json is not an object"})
	}
	read := canon.Object{}
	maps.Copy(read, o)
	if _, ok := o["contract"].(canon.Int); ok {
		if w, ok := (plugin.Harness{}).ToCanon().(canon.Object); ok {
			read["contract"] = w["contract"]
		}
	}
	var m plugin.Harness
	if err := m.FromCanon(read); err != nil {
		return o, nil, result(1, []string{err.Error()})
	}
	return o, &m, result(1, nil)
}

// checkHarnessEngine is C2 of a harness plugin: the contract is the engine's
// and it needs no feature, since each feature there is serves a tool.
func checkHarnessEngine(e Engine, o canon.Object) model.PluginCheck {
	if o == nil {
		return skipped(2, unread)
	}
	c := checkEngine(Engine{Contract: e.Contract, Features: e.Features, Say: e.Say}, canon.Object{"contract": o["contract"]})
	what := c.What
	if needs := list(o["needs"]); len(needs) > 0 {
		what = append(what, fmt.Sprintf("needs %s, and a harness plugin takes no feature", plugin.Shown(strings.Join(needs, ", "))))
	}
	return result(2, what)
}

// checkHarnessOpener is C25 of a harness plugin: what plugin add holds its
// manifest to, in the same words.
func checkHarnessOpener(e Engine, b Bundle, m *plugin.Harness) model.PluginCheck {
	if b.Over != "" {
		return result(model.PluginOpenerCheck, []string{b.Over})
	}
	if m == nil {
		return skipped(model.PluginOpenerCheck, "the manifest is not one plugin add reads (see C1)")
	}
	var what []string
	if err := e.Harness(*m); err != nil {
		what = []string{err.Error()}
	}
	return result(model.PluginOpenerCheck, what)
}

// checkIdle is C26: the module does nothing. A request of each operation of
// the contract ends with exit code 0 and nothing on standard output, so a
// tool's plugin whose manifest says harness does not leave its tests by that
// word. The bundle holds no case, no recording and no file straight in the
// folder of either: nothing would run one.
func checkIdle(ctx context.Context, e Engine, b Bundle) model.PluginCheck {
	what := append(looseCases(b), looseRecordings(b)...)
	if len(b.Cases) > 0 {
		what = append(what, "testdata/cases holds a case, and nothing would run it: a harness plugin answers no operation")
	}
	if len(b.Recordings) > 0 {
		what = append(what, "testdata/recordings holds a recording, and nothing would run it: a harness plugin reads no tool's output")
	}
	raw, isRaw := b.Plugin.(Raw)
	why := ""
	switch {
	case b.Plugin == nil:
		why = unopened(b)
	case !isRaw || e.Encode == nil:
		why = "no request can be sent to the opened module"
	}
	if why != "" {
		if len(what) > 0 {
			return result(model.PluginIdleCheck, append(what, why))
		}
		return skipped(model.PluginIdleCheck, why)
	}
	for _, op := range allOps() {
		if said := idle(ctx, e, raw, op); said != "" {
			what = append(what, said)
		}
	}
	return result(model.PluginIdleCheck, what)
}

// idle says what the module did with a request of op, "" when it did nothing.
// What it printed is not shown.
func idle(ctx context.Context, e Engine, raw Raw, op plugin.Op) string {
	// The bodies name no file and no rule: a module that does nothing reads
	// none of them.
	body, ok := emptyRequest(op).(canon.Object)
	if !ok {
		return fmt.Sprintf("%s: no request could be made", op)
	}
	request, err := e.Encode(plugin.Request{Features: []string{}, Op: op, Body: body})
	if err != nil {
		return fmt.Sprintf("%s: the request could not be written: %v", op, err)
	}
	out, err := raw.Raw(ctx, request)
	switch {
	case err != nil:
		said := err.Error()
		if e.Say != nil {
			said = e.Say(said)
		}
		return fmt.Sprintf("%s did not end with exit code 0: %s", op, said)
	case len(out) > 0:
		return fmt.Sprintf("%s printed %d bytes, and a harness plugin's module prints nothing", op, len(out))
	}
	return ""
}

// emptyRequest is the body of a request of op that asks about nothing.
func emptyRequest(op plugin.Op) canon.Value {
	const version = "1.0.0"
	empty := ""
	switch op {
	case plugin.OpPlan:
		return plugin.PlanRequest{ToolVersion: version, Config: []plugin.Config{}, Have: []plugin.Result{}, For: plugin.ForConfig, Target: plugin.TargetSource, Fixtures: []string{}}.ToCanon()
	case plugin.OpEntries:
		return plugin.EntriesRequest{ToolVersion: version, Config: []plugin.Config{}, Have: []plugin.Result{}, Target: plugin.TargetSource}.ToCanon()
	case plugin.OpFindings:
		return plugin.FindingsRequest{ToolVersion: version, Config: []plugin.Config{}, Have: []plugin.Result{}, Fixtures: []string{}}.ToCanon()
	case plugin.OpRank:
		return plugin.RankRequest{ToolVersion: version, Pairs: []plugin.Pair{}}.ToCanon()
	case plugin.OpBuild:
		return emptyBuild(version).ToCanon()
	case plugin.OpCompare:
		return plugin.CompareRequest{ToolVersion: version, Packages: []plugin.BuildPackage{}, Built: []plugin.File{}, Own: []plugin.File{}, Results: []plugin.Result{}}.ToCanon()
	case plugin.OpReport:
		return plugin.ReportRequest{ToolVersion: version, Report: plugin.File{Path: "probe", Data: plugin.Bytes{Text: &empty}}, Root: "/", Packages: []plugin.BuildPackage{}}.ToCanon()
	case plugin.OpComments:
		return plugin.CommentsRequest{ToolVersion: version, Files: []plugin.File{}}.ToCanon()
	}
	return nil
}

// emptyBuild is a build request that gives the plugin nothing.
func emptyBuild(version string) plugin.BuildRequest {
	return plugin.BuildRequest{ToolVersion: version, VersionFrom: plugin.VersionFromInstalled, Inputs: []plugin.File{}, Places: canon.Object{}, Packages: []plugin.BuildPackage{}, Own: []plugin.File{}, LeftOut: []plugin.RuleLeftOut{}, Level: []plugin.RuleLevel{}, Changed: []plugin.RuleChange{}, Shown: []plugin.RuleChange{}}
}
