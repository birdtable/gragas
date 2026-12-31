package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ticking is a clock whose every reading is a second after the one before it.
type ticking struct{ read *int }

func (c ticking) Now() time.Time {
	*c.read++
	return time.Unix(int64(*c.read), 0).UTC()
}

// plantedSteps answers each find with a runner of its own, or with err.
type plantedSteps struct {
	port.Steps
	err error
}

func (p plantedSteps) Bind(context.Context, plugin.Scope) (port.StepRunner, error) {
	return plantedRunner{alone: true}, p.err
}

// plantedRunner answers each step with its place in the plan as the exit code,
// and a round as itself, or none where the steps go alone.
type plantedRunner struct {
	port.StepRunner
	port.Readied
	alone bool
}

func (plantedRunner) Run(_ context.Context, _, step int, _ plugin.Step) (plugin.Result, error) {
	return plugin.Result{Exit: &step}, nil
}

func (p plantedRunner) Ready(context.Context, int, []plugin.Step) (port.Readied, int, error) {
	if p.alone {
		return nil, 0, nil
	}
	return p, 0, nil
}

func (plantedRunner) Start(_ context.Context, i int) (plugin.Result, error) {
	return plugin.Result{Exit: &i}, nil
}

func (plantedRunner) End([]error) (int, error) { return 1, errLeft }

// errLeft is what a planted round ends in.
var errLeft = errors.New("a process is left")

// TestATimedBuildPrintsALineOfEachToolRun: with a report stamped, a find, one
// that fails too, a step run alone, a read, the readying of a round, each start
// of it and its end is one line with its time, and each answers what the port's own did; a round that is
// not made stays none. With none stamped the steps are the ones given. Risk: a
// slow tool is taken for a slow plugin call, or timing changes what a check runs.
func TestATimedBuildPrintsALineOfEachToolRun(t *testing.T) {
	t.Parallel()
	var said strings.Builder
	read := 0
	clock := ticking{read: &read}
	scope := plugin.Scope{Manifest: plugin.Tool{Tool: "eslint"}}
	program, glob := plugin.Step{Run: &plugin.Run{Program: "eslint", Argv: []string{"a word"}}}, plugin.Step{Read: &plugin.Read{Glob: "*.json"}}
	failed := errors.New("no tool")
	if _, err := stepsOf(plantedSteps{err: failed}, &said, clock, "report").Bind(t.Context(), scope); !errors.Is(err, failed) {
		t.Errorf("a find that failed answered %v; want its own error", err)
	}
	r, err := stepsOf(plantedSteps{}, &said, clock, "report").Bind(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range []plugin.Step{program, glob} {
		if res, err := r.Run(t.Context(), 1, i, s); err != nil || *res.Exit != i {
			t.Errorf("step %d answered %+v, %v; want the port's own", i, res, err)
		}
	}
	if round, _, err := r.Ready(t.Context(), 2, []plugin.Step{program}); round != nil || err != nil {
		t.Errorf("a round that is not made answered %v, %v; want none", round, err)
	}
	together := timedRunner{StepRunner: plantedRunner{}, watch: watch{clock: clock, lines: &said}}
	round, _, err := together.Ready(t.Context(), 2, []plugin.Step{glob, program})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := round.Start(t.Context(), 1); err != nil || *res.Exit != 1 {
		t.Errorf("the round's second step answered %+v, %v; want the port's own", res, err)
	}
	if at, err := round.End(nil); at != 1 || !errors.Is(err, errLeft) {
		t.Errorf("the round ended at %d in %v; want the port's own step and error", at, err)
	}
	want := `gragas: tool find: eslint took=1000.0ms
gragas: tool find: eslint took=1000.0ms
gragas: tool run: eslint round=1 step=0 took=1000.0ms
gragas: tool read: round=1 step=1 took=1000.0ms
gragas: tool ready: round=2 steps=1 took=1000.0ms
gragas: tool ready: round=2 steps=2 took=1000.0ms
gragas: tool run: eslint round=2 step=1 took=1000.0ms
gragas: tool end: round=2 took=1000.0ms
`
	if said.String() != want {
		t.Errorf("the runs printed\n%swant\n%s", said.String(), want)
	}
	read = 0
	if _, timed := stepsOf(plantedSteps{}, &said, clock, "").(timedSteps); timed || read != 0 {
		t.Errorf("with no report stamped, timed is %v and the clock was read %d times; want neither", timed, read)
	}
}
