package coreapi

// What one side of a proving job reads.

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// proveRead is the read of one side of a proof batch: the job's plugin's
// findings read over the fixtures, its steps bound to the batch's scratch
// folder at the job's level and journalled under the prove run.
type proveRead struct {
	p      port.Ports
	root   model.Root
	served map[string]port.Plugin
}

// findings is proof.Findings for r. A tool the step runner cannot find, or
// finds outside the plugin's range, is its port.ErrStepNotReady, which the
// run reads as tool missing.
func (r proveRead) findings(ctx context.Context, j proof.Job, sc model.Scratch, fixtures []string) (proof.Side, error) {
	pl, ok := r.served[j.Tool]
	if !ok {
		return proof.Side{}, fmt.Errorf("no plugin serves %s", j.Tool)
	}
	target, err := targetOf(j)
	if err != nil {
		return proof.Side{}, err
	}
	floor := plugin.LevelIsolated
	if j.Level == model.Sandboxed {
		floor = plugin.LevelSandboxed
	}
	steps, err := bindSteps(ctx, r.p.Steps, plugin.Scope{Manifest: pl.Manifest(), Root: r.root, Scratch: sc, Floor: floor, Note: noNote}, packagesOf{})
	if err != nil {
		return proof.Side{}, err
	}
	cfg := make([]plugin.Config, 0, len(j.Config))
	for _, f := range j.Config {
		text := string(f.Data)
		cfg = append(cfg, plugin.Config{Path: f.Path, Data: &plugin.Bytes{Text: &text}})
	}
	tool := steps.Tool().Version
	// the findings' tap runs one step after the other, so together is not used
	runner := noting{together{steps, steps}, &runsSeen{}}
	got, ran, err := plugins.FindingsRun(ctx, pl, runner, plugin.PlanRequest{ToolVersion: tool, Scratch: &sc.Dir, Config: cfg, Target: target, Fixtures: fixtures})
	if err != nil {
		return proof.Side{}, runner.seen.blockMayBe(ctx, r.p.Sandbox.Floor(), fmt.Errorf("run the plugin findings: %w%s", err, steps.LeftOut()))
	}
	side := proof.Side{ToolVersion: tool, Ran: got.Ran, SaysRead: saysRead(pl), Read: got.Read, Findings: got.Findings, Steps: ran, LeftOut: steps.LeftOut(),
		Blocked: r.p.Sandbox.Floor() == model.Sandboxed}
	if got.Why != nil {
		side.Why = *got.Why
	}
	return side, nil
}

// targetOf is the one target every binding of j names.
func targetOf(j proof.Job) (plugin.Target, error) {
	var t model.TargetType
	for i, c := range j.Cases {
		if i > 0 && c.Binding.Target != t {
			return "", fmt.Errorf("%w: %s names %s and %s", ErrProveTargets, j.Tool, t, c.Binding.Target)
		}
		t = c.Binding.Target
	}
	return plugin.Target(t), nil
}

// takesTrees is whether m's tool takes a pair whose sides are folders.
func takesTrees(m plugin.Tool) bool { return m.PairTrees != nil && *m.PairTrees }
