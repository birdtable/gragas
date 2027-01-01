package main

import (
	"context"
	"fmt"
	"io"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// stepsOf is steps as a run is given them: themselves, and, with callReport
// stamped, timed, with a line of each tool's own run on lines beside those of
// the plugin calls (callsOf). No person's run and no release build stamps it.
func stepsOf(steps port.Steps, lines io.Writer, clock port.Clock, report string) port.Steps {
	if report == "" {
		return steps
	}
	return timedSteps{Steps: steps, watch: watch{clock: clock, lines: lines}}
}

// watch times what a tool does by clock, and says it on lines.
type watch struct {
	clock port.Clock
	lines io.Writer
	// sum, when set, counts each time into the run's sum.
	sum *ledger
}

// from starts the time of what, and answers what ends it and prints its line.
func (w watch) from(what string) func() {
	start := w.clock.Now()
	return func() {
		end := w.clock.Now()
		if w.sum != nil {
			w.sum.add(stepTool, span{start, end})
		}
		aside(w.lines, "gragas: tool "+what+" took="+inMillis(end.Sub(start)))
	}
}

// timedSteps is Steps with each find of a tool, which asks its version, and
// each step timed, and what readies and ends a round. It changes no answer.
type timedSteps struct {
	port.Steps
	watch watch
}

// Bind is the port's, timed: the find of the manifest's tool and its version.
func (t timedSteps) Bind(ctx context.Context, s plugin.Scope) (port.StepRunner, error) {
	defer t.watch.from(fmt.Sprintf("find: %s", s.Manifest.Tool))()
	r, err := t.Steps.Bind(ctx, s)
	if err != nil {
		return nil, err
	}
	return timedRunner{StepRunner: r, watch: t.watch}, nil
}

// timedRunner is a StepRunner whose steps are timed.
type timedRunner struct {
	port.StepRunner
	watch watch
}

// Run is the port's, timed.
func (t timedRunner) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	defer t.watch.from(stepNamed(round, step, s))()
	return t.StepRunner.Run(ctx, round, step, s)
}

// Ready is the port's, timed, since a program not yet found is asked its version
// in it; each start of the round it made and the round's end are timed too.
func (t timedRunner) Ready(ctx context.Context, round int, steps []plugin.Step) (port.Readied, int, error) {
	defer t.watch.from(fmt.Sprintf("ready: round=%d steps=%d", round, len(steps)))()
	made, at, err := t.StepRunner.Ready(ctx, round, steps)
	if err != nil || made == nil {
		return made, at, err
	}
	return timedRound{Readied: made, watch: t.watch, round: round, steps: steps}, at, nil
}

// timedRound is a round whose starts and end are timed.
type timedRound struct {
	port.Readied
	watch watch
	round int
	steps []plugin.Step
}

// Start is the port's, timed.
func (t timedRound) Start(ctx context.Context, i int) (plugin.Result, error) {
	defer t.watch.from(stepNamed(t.round, i, t.steps[i]))()
	return t.Readied.Start(ctx, i)
}

// End is the port's, timed.
func (t timedRound) End(errs []error) (int, error) {
	defer t.watch.from(fmt.Sprintf("end: round=%d", t.round))()
	return t.Readied.End(errs)
}

// stepNamed is a step in its line: the program it runs, or that it reads, and
// its place in the plan. No word of its command line is said, since one may
// hold what a config does.
func stepNamed(round, step int, s plugin.Step) string {
	what := "read:"
	if s.Run != nil {
		what = "run: " + s.Run.Program
	}
	return fmt.Sprintf("%s round=%d step=%d", what, round, step)
}
