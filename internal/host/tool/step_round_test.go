package tool_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// placing is a step of lint-a that places the file at path.
func placing(path string) plugin.Step {
	body := "x"
	s := runOf()
	s.Run.Place = []plugin.File{{Path: path, Data: plugin.Bytes{Text: &body}}}
	return s
}

// ready is r's Ready of steps in round 1, or the test's end.
func ready(t *testing.T, r port.StepRunner, steps ...plugin.Step) port.Readied {
	t.Helper()
	got, step, err := r.Ready(t.Context(), 1, steps)
	if err != nil || got == nil {
		t.Fatalf("Ready = %v at step %d, %v; want a round to start", got, step, err)
	}
	return got
}

// TestAReadiedRoundStartsItsStepsAtOnce: every step is noted before any is
// started, and each has its own result.
func TestAReadiedRoundStartsItsStepsAtOnce(t *testing.T) {
	t.Parallel()
	n := &notes{}
	s, tl, _ := steps(t, model.Isolated, plugin.LevelIsolated, n, fake.PrintArgs())
	round := ready(t, bind(t, tl, s), runOf("one"), runOf("two"))
	if got := len(n.all()); got != 2 || stepRuns(tl) != 0 {
		t.Fatalf("after Ready: %d notes and %d runs, want 2 and none", got, stepRuns(tl))
	}
	var wg sync.WaitGroup
	res, errs := make([]plugin.Result, 2), make([]error, 2)
	for i := range res {
		wg.Go(func() { res[i], errs[i] = round.Start(t.Context(), i) })
	}
	wg.Wait()
	if step, err := round.End(errs); err != nil {
		t.Fatalf("End = step %d, %v", step, err)
	}
	for i, want := range []string{"one", "two"} {
		if got := text(t, res[i].Stdout); !strings.Contains(got, want) {
			t.Errorf("step %d printed %q, want %q", i, got, want)
		}
	}
}

// TestARoundThisMachineKeepsInOrder: each reason to stay in order answers no
// round and no error, with nothing noted and nothing started.
// Planted: apartHere without one of its reasons (that row red).
func TestARoundThisMachineKeepsInOrder(t *testing.T) {
	t.Parallel()
	sandboxed := plugin.LevelSandboxed
	stricter := runOf()
	stricter.Run.Level = &sandboxed
	two := []plugin.Step{runOf(), runOf()}
	for name, c := range map[string]struct {
		home, cached bool
		steps        []plugin.Step
	}{
		"one step":              {steps: two[:1]},
		"a shared Home":         {home: true, steps: two},
		"a grant with a cache":  {cached: true, steps: two},
		"mixed levels":          {steps: []plugin.Step{runOf(), stricter}},
		"a read among the runs": {steps: []plugin.Step{runOf(), {Read: &plugin.Read{Glob: "*"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			n := &notes{}
			root := private(t)
			prog := program(t, private(t)+"/lint-a", answering())
			cfg := tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
				VersionWait: versionWait, Self: self(t), Cache: private(t) + "/tools"}
			if c.home {
				cfg.Home = private(t)
			}
			tl := tool.New(cfg)
			s := stepScope(t, root, false)
			if c.cached {
				s = cached(t, root, "1.0.0")
			}
			s.Note, s.Scratch.Level = n.note, model.Sandboxed
			got, step, err := bind(t, tl, s).Ready(t.Context(), 1, c.steps)
			if got != nil || err != nil {
				t.Errorf("Ready = %v at step %d, %v; want neither", got, step, err)
			}
			if len(n.all()) != 0 || stepRuns(tl) != 0 {
				t.Errorf("%d notes, %d runs; want none", len(n.all()), stepRuns(tl))
			}
		})
	}
}

// TestAFaultAtTheLastStepStartsNothing: a step that cannot be placed, or
// whose level this machine lacks, is the round's fault at that step.
func TestAFaultAtTheLastStepStartsNothing(t *testing.T) {
	t.Parallel()
	sandboxed := plugin.LevelSandboxed
	stricter := placing("c")
	stricter.Run.Level = &sandboxed
	for name, c := range map[string]struct {
		last plugin.Step
		is   error
	}{
		"a path below a placed file": {placing("a/b"), nil},
		"a level not reached":        {stricter, port.ErrStepNotReady},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, tl, _ := steps(t, model.Isolated, plugin.LevelIsolated, &notes{})
			got, step, err := bind(t, tl, s).Ready(t.Context(), 1, []plugin.Step{placing("a"), placing("b"), c.last})
			if got != nil || err == nil || step != 2 || (c.is != nil && !errors.Is(err, c.is)) {
				t.Errorf("Ready = %v at step %d, %v; want the fault of step 2", got, step, err)
			}
			if stepRuns(tl) != 0 {
				t.Errorf("%d runs, want none", stepRuns(tl))
			}
		})
	}
}

// TestARoundEndsInTheFirstErrorOfThePlan: whichever step ended first.
func TestARoundEndsInTheFirstErrorOfThePlan(t *testing.T) {
	t.Parallel()
	s, tl, _ := steps(t, model.Isolated, plugin.LevelIsolated, &notes{})
	round := ready(t, bind(t, tl, s), runOf(), runOf(), runOf())
	first, second := errors.New("first"), errors.New("second")
	if step, err := round.End([]error{nil, first, second}); step != 1 || !errors.Is(err, first) || errors.Is(err, second) {
		t.Errorf("End = step %d, %v; want step 1's", step, err)
	}
}

// TestAHeldRoundAfterARunThatMayHaveLeftAProcessFails: whichever step left
// it, the round fails, where in order only the steps after it would be
// refused.
// Planted: End answering firstError alone (the last row red).
func TestAHeldRoundAfterARunThatMayHaveLeftAProcessFails(t *testing.T) {
	t.Parallel()
	for name, leaves := range map[string]int{"the first step left it": 0, "the last step left it": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, _, s, mark := heldStep(t, "")
			canLeave(t, s.Scratch.Dir)
			round := ready(t, r, runOf(), runOf())
			errs := make([]error, 2)
			for i := range errs {
				if i == leaves {
					setMode(t, s.Scratch.Dir, "leaves")
				}
				_, errs[i] = round.Start(t.Context(), i)
			}
			_, err := round.End(errs)
			if !errors.Is(err, port.ErrRefused) || !strings.Contains(fmt.Sprint(err), mayLeave) {
				t.Errorf("End = %v (steps: %v); want refused, saying %q", err, errs, mayLeave)
			}
			if !fileThere(filepath.ToSlash(mark)) {
				t.Error("no step ran")
			}
		})
	}
}

// TestAHeldRoundAfterAProcessLeftBeforeItEndsAtItsFirstStep: no step of the
// round runs, and the error is the first step's, as in order.
func TestAHeldRoundAfterAProcessLeftBeforeItEndsAtItsFirstStep(t *testing.T) {
	t.Parallel()
	r, _, s, mark := heldStep(t, "")
	canLeave(t, s.Scratch.Dir)
	setMode(t, s.Scratch.Dir, "leaves")
	first := ready(t, r, runOf(), runOf())
	_, err := first.Start(t.Context(), 0)
	first.End([]error{err, nil})
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	round := ready(t, r, runOf(), runOf())
	errs := make([]error, 2)
	for i := range errs {
		_, errs[i] = round.Start(t.Context(), i)
	}
	step, err := round.End(errs)
	if step != 0 || !errors.Is(err, port.ErrRefused) || !strings.Contains(fmt.Sprint(err), mayLeave) {
		t.Errorf("End = %d, %v (steps: %v); want step 0 refused, saying %q", step, err, errs, mayLeave)
	}
	if fileThere(filepath.ToSlash(mark)) {
		t.Error("a step ran after a run that may have left a process running")
	}
}
