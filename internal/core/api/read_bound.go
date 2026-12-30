package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// slots is one bound of work going on at once. A command has one for its
// plugin calls and one for the programs it starts, shared by all its reads, so
// the bound is the command's however many reads go side by side. A nil slots
// bounds nothing.
type slots chan struct{}

// take waits for a free slot and answers what gives it back; ctx ending first
// is its own error.
func (s slots) take(ctx context.Context) (func(), error) {
	if s == nil {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s <- struct{}{}:
		return func() { <-s }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// inSlot is one call made while it holds a slot of s.
func inSlot[R, A any](ctx context.Context, s slots, in R, call func(context.Context, R) (A, error)) (A, error) {
	give, err := s.take(ctx)
	if err != nil {
		var none A
		return none, err
	}
	defer give()
	return call(ctx, in)
}

// boundedPlugin is a plugin each of whose calls holds one of the command's
// slots while it runs.
type boundedPlugin struct {
	port.Plugin
	calls slots
}

func (p boundedPlugin) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Plan)
}

func (p boundedPlugin) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Entries)
}

func (p boundedPlugin) Findings(ctx context.Context, in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Findings)
}

func (p boundedPlugin) Rank(ctx context.Context, in plugin.RankRequest) (plugin.RankResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Rank)
}

func (p boundedPlugin) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Build)
}

func (p boundedPlugin) Compare(ctx context.Context, in plugin.CompareRequest) (plugin.CompareResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Compare)
}

func (p boundedPlugin) Report(ctx context.Context, in plugin.ReportRequest) (plugin.ReportResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Report)
}

func (p boundedPlugin) Comments(ctx context.Context, in plugin.CommentsRequest) (plugin.CommentsResponse, error) {
	return inSlot(ctx, p.calls, in, p.Plugin.Comments)
}

// callSlots is the command's bound of plugin calls, nil for a nil Reads.
func (r *Reads) callSlots() slots {
	if r == nil {
		return nil
	}
	return r.calls
}

// apart takes a read's turn among the others at level, and answers what gives
// it back. Behind the network block, sandboxed reads go side by side and any
// other read goes alone. The caller holds no slot and no other turn.
func (r *Reads) apart(level model.Level) (giveBack func()) {
	if r == nil || !r.Blocked {
		return func() {}
	}
	if level == model.Sandboxed {
		r.runs.RLock()
		return r.runs.RUnlock
	}
	r.runs.Lock()
	return r.runs.Unlock
}

// steps is s with every start of a program holding one of the command's slots.
// A nil Reads, or a nil s, leaves s as it is.
func (r *Reads) steps(s port.Steps) port.Steps {
	if r == nil || s == nil {
		return s
	}
	return boundedSteps{Steps: s, programs: r.programs}
}

type boundedSteps struct {
	port.Steps
	programs slots
}

// Bind holds a slot too: it asks the tool its version, which starts it.
func (b boundedSteps) Bind(ctx context.Context, s plugin.Scope) (port.StepRunner, error) {
	run, err := inSlot(ctx, b.programs, s, b.Steps.Bind)
	if err != nil {
		return nil, err
	}
	return boundedRunner{StepRunner: run, programs: b.programs}, nil
}

type boundedRunner struct {
	port.StepRunner
	programs slots
}

// Ready holds a slot while the round is readied, since finding a grant's
// program asks its version, and each Start holds one.
func (b boundedRunner) Ready(ctx context.Context, round int, steps []plugin.Step) (port.Readied, int, error) {
	give, err := b.programs.take(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer give()
	got, step, err := b.StepRunner.Ready(ctx, round, steps)
	if got == nil || err != nil {
		return nil, step, err
	}
	return boundedRound{Readied: got, programs: b.programs}, 0, nil
}

type boundedRound struct {
	port.Readied
	programs slots
}

func (b boundedRound) Start(ctx context.Context, i int) (plugin.Result, error) {
	give, err := b.programs.take(ctx)
	if err != nil {
		return plugin.Result{}, err
	}
	defer give()
	return b.Readied.Start(ctx, i)
}

func (b boundedRunner) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	give, err := b.programs.take(ctx)
	if err != nil {
		return plugin.Result{}, err
	}
	defer give()
	return b.StepRunner.Run(ctx, round, step, s)
}
