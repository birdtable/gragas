package plugins_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// together is a runner that can run a round side by side. cannot answers that
// it can't here, and fault ends the round at step 1 with it.
type together struct {
	*runner
	cannot bool
	fault  error
}

func (r together) Together(_ context.Context, round int, steps []plugin.Step) ([]plugin.Result, int, bool, error) {
	r.tr.add("together %d of %d", round, len(steps))
	switch {
	case r.fault != nil:
		return nil, 1, true, r.fault
	case r.cannot:
		return nil, 0, false, nil
	}
	got := make([]plugin.Result, len(steps))
	for i := range got {
		got[i] = plugin.Result{Round: 2, Step: 15, Files: []plugin.File{}}
	}
	return got, 0, true, nil
}

// marked is a plugin whose one plan is runs, with mark as its independent
// member, and the runner over it.
func marked(t *testing.T, mark *bool, runs ...plugin.Run) (*trace, port.Plugin, *runner) {
	t.Helper()
	tr := &trace{}
	p := &porttest.StandinPlugin{
		OnPlan: func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			tr.add("plan %d", in.Round)
			out := plugin.PlanResponse{Final: true, Independent: mark}
			for i, r := range runs {
				r.Program = place(0, i)
				out.Steps = append(out.Steps, plugin.Step{Run: &r})
			}
			return out, nil
		},
		OnEntries: func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			tr.add("read")
			tr.reads = append(tr.reads, in)
			return plugin.EntriesResponse{}, nil
		},
		OnFindings: func(plugin.FindingsRequest) (plugin.FindingsResponse, error) {
			return plugin.FindingsResponse{Ran: true}, nil
		},
	}
	return tr, open(t, p), &runner{tr: tr, script: []answer{steps(len(runs), true)}}
}

func placed(paths ...string) plugin.Run {
	r := plugin.Run{}
	for _, p := range paths {
		r.Place = append(r.Place, plugin.File{Path: p})
	}
	return r
}

// TestOnlyAMarkedConfigReadAsksForTheRoundSideBySide: and every result is
// stamped with its place, in the plan's order, whichever way it ran. A runner
// that can't run a round so here runs it in order.
func TestOnlyAMarkedConfigReadAsksForTheRoundSideBySide(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		mark   *bool
		cannot bool
		says   string
	}{
		"marked":                     {new(true), false, "plan 0; granted 0.0; granted 0.1; together 0 of 2; read"},
		"marked, and it can't here":  {new(true), true, "plan 0; granted 0.0; granted 0.1; together 0 of 2; run 0.0; run 0.1; read"},
		"not marked":                 {nil, false, "plan 0; granted 0.0; granted 0.1; run 0.0; run 0.1; read"},
		"marked as not independent ": {new(false), false, "plan 0; granted 0.0; granted 0.1; run 0.0; run 0.1; read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tr, p, r := marked(t, c.mark, placed("a"), placed("b"))
			_, ran, err := plugins.EntriesRun(t.Context(), p, together{runner: r, cannot: c.cannot}, seed())
			if err != nil || tr.String() != c.says {
				t.Fatalf("%v after %q, want %q", err, tr, c.says)
			}
			if len(ran) != 2 || len(tr.reads) != 1 || len(tr.reads[0].Have) != 2 {
				t.Fatalf("ran %+v, read with %+v", ran, tr.reads)
			}
			for i, res := range ran {
				if res.Round != 0 || res.Step != i || res.Kind != plugin.KindRun {
					t.Errorf("result %d is %+v", i, res)
				}
			}
		})
	}
}

// TestAFindingsRunStaysInOrder, marked or not.
func TestAFindingsRunStaysInOrder(t *testing.T) {
	t.Parallel()
	tr, p, r := marked(t, new(true), placed("x"), placed("y"))
	if _, _, err := plugins.FindingsRun(t.Context(), p, together{runner: r}, seed()); err != nil {
		t.Fatal(err)
	}
	if want := "plan 0; granted 0.0; granted 0.1; run 0.0; run 0.1"; tr.String() != want {
		t.Errorf("%q, want %q", tr, want)
	}
}

// TestAWrongMarkIsRefused: at the answer, with nothing asked of the runner,
// whether it could run the round side by side or not.
// Planted: independent without the collect case, or without the overlap one.
func TestAWrongMarkIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		second plugin.Run
		at     string
	}{
		"one path":             {placed("c", "a/b"), "/steps/1/place/1/path"},
		"a path above":         {placed("a"), "/steps/1/place/0/path"},
		"a path below":         {placed("a/b/c"), "/steps/1/place/0/path"},
		"a step that collects": {plugin.Run{Collect: []string{"out"}}, "/steps/1/collect"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tr, p, r := marked(t, new(true), placed("a/b"), c.second)
			_, err := plugins.Entries(t.Context(), p, together{runner: r}, seed())
			ends(t, err, plugins.Failed)
			if got := answerAt(err); got != c.at || tr.String() != "plan 0" {
				t.Errorf("at %s after %q, want %s after the plan alone", got, tr, c.at)
			}
		})
	}
	t.Run("one step placing its own path twice over", func(t *testing.T) {
		t.Parallel()
		_, p, r := marked(t, new(true), placed("a", "a/b"), placed("c"))
		if _, err := plugins.Entries(t.Context(), p, together{runner: r}, seed()); err != nil {
			t.Errorf("%v; want it left to the placing", err)
		}
	})
}

// TestARoundSideBySideEndsAtItsStep: the end is told as a step run in order
// tells it.
func TestARoundSideBySideEndsAtItsStep(t *testing.T) {
	t.Parallel()
	for end, fault := range map[plugins.End]error{
		plugins.Failed:   errors.New("the step could not be run"),
		plugins.NotReady: fmt.Errorf("no such level: %w", port.ErrStepNotReady),
	} {
		_, p, r := marked(t, new(true), placed("a"), placed("b"))
		_, err := plugins.Entries(t.Context(), p, together{runner: r, fault: fault}, seed())
		if e := ends(t, err, end); e.Step != 1 || e.Round != 0 || !errors.Is(err, fault) {
			t.Errorf("%v; want step 1 with its cause", err)
		}
	}
}
