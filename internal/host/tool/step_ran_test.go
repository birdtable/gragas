package tool_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARunIsToldOnlyWhereItsProgramRan: of what go-proc and the held child
// answer, planted, a run that ended by itself or was ended is told once, and
// one that was refused, failed to start or never got past the block is not.
//
// Risk: a tool that never started is said to have run with the account's own
// rights, or one ended at its deadline is left out.
func TestARunIsToldOnlyWhereItsProgramRan(t *testing.T) {
	t.Parallel()
	notExec := &fs.PathError{Op: "fork/exec", Path: "/tools/lint-a", Err: fs.ErrPermission}
	for name, c := range map[string]struct {
		said string
		err  error
		want int
	}{
		"its own end":                       {want: 1},
		"ended at its cap":                  {err: proc.Ended{Why: proc.WhyCap}, want: 1},
		"ended at its deadline":             {err: proc.Ended{Why: proc.WhyDeadline}, want: 1},
		"ended at its memory bound":         {err: proc.Ended{Why: proc.WhyLimit}, want: 1},
		"ended by the caller":               {err: errors.Join(proc.Ended{Why: proc.WhyCancelled}, context.Canceled), want: 1},
		"a failed start with an end beside": {err: errors.Join(proc.ErrRefused, notExec, proc.Ended{Why: proc.WhyEscaped}), want: 1},
		"behind the block":                  {said: tool.HeldArmed, want: 1},
		"refused before its start":          {err: proc.ErrRefused},
		"a start that failed":               {err: notExec},
		"a failed start called a refusal":   {err: errors.Join(proc.ErrRefused, notExec)},
		"no block to be had":                {said: tool.HeldNoBlock},
		"a held child that started nothing": {said: tool.HeldNotStarted},
	} {
		// No subtest: t.Run reads as the adapter's Run, which signals.
		tl := tool.New(tool.Config{})
		tl.Bound(time.Second, 64)
		if got := tool.ToldRan(tl, t.Context(), c.said, proc.Result{}, c.err); got != c.want {
			t.Errorf("%s: told %d times, want %d", name, got, c.want)
		}
	}
}

// TestAStepThatRanIsToldAtTheLevelItRanAt: a scope's Ran hears the level of
// each step that ran, one ended at its deadline too, and nothing of a version
// ask, of a step whose level or note stopped it, or of one whose caller had
// left before it started.
//
// Risk: the level of the manifest or of the settings is told, not the step's.
func TestAStepThatRanIsToldAtTheLevelItRanAt(t *testing.T) {
	t.Parallel()
	iso, sand := plugin.LevelIsolated, plugin.LevelSandboxed
	for name, c := range map[string]struct {
		reached model.Level
		asked   *plugin.Level
		body    fake.Step
		note    error
		left    bool
		want    []plugin.Level
	}{
		"at the floor":             {reached: model.Isolated, body: fake.Exit(0), want: []plugin.Level{iso}},
		"with findings":            {reached: model.Isolated, body: fake.Exit(1), want: []plugin.Level{iso}},
		"at its own, higher level": {reached: model.Sandboxed, asked: &sand, body: fake.Exit(0), want: []plugin.Level{sand}},
		"ended at its deadline":    {reached: model.Isolated, body: fake.Spin(), want: []plugin.Level{iso}},
		"a level not reached":      {reached: model.Isolated, asked: &sand, body: fake.Exit(0)},
		"a note that fails":        {reached: model.Isolated, body: fake.Exit(0), note: errors.New("the journal is full")},
		"a caller that had left":   {reached: model.Isolated, body: fake.Exit(0), left: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, tl, _ := steps(t, c.reached, iso, &notes{fail: c.note}, c.body)
			s.Scratch.Seconds = 2
			var told []plugin.Level
			s.Ran = func(l plugin.Level) { told = append(told, l) }
			r := bind(t, tl, s)
			if len(told) != 0 {
				t.Fatalf("the version ask was told as a step at %v", told)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if c.left {
				cancel()
			}
			st := runOf()
			st.Run.Level = c.asked
			_, err := r.Run(ctx, 1, 1, st)
			if !slices.Equal(told, c.want) {
				t.Errorf("told %v, want %v; the step's end: %v", told, c.want, err)
			}
		})
	}
}
