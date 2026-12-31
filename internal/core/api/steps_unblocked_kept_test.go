package coreapi_test

import (
	"context"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ranIsolated is a steps port whose every run of a program ran at the isolated
// level and printed nothing.
type ranIsolated struct{ port.Steps }

func (s ranIsolated) Bind(ctx context.Context, scope plugin.Scope) (port.StepRunner, error) {
	r, err := s.Steps.Bind(ctx, scope)
	return isolatedRunner{r, scope.Ran}, err
}

type isolatedRunner struct {
	port.StepRunner
	told func(plugin.Level)
}

func (r isolatedRunner) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	if s.Run == nil {
		return r.StepRunner.Run(ctx, round, step, s)
	}
	if r.told != nil {
		r.told(plugin.LevelIsolated)
	}
	return plugin.Result{Round: round, Step: step, Kind: plugin.KindRun}, nil
}

// TestACheckOfKeptAnswersNamesTheToolsItRan: a check that has every answer of
// its plugins from the ones kept names no tool where the kept plan runs none,
// and names the tool where it runs one: the plan is kept, and its steps run at
// each check.
//
// Risk: a tool that had the account's own rights is left out because its
// plugin wasn't asked, or one that never started is named.
func TestACheckOfKeptAnswersNamesTheToolsItRan(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plan *plugin.PlanResponse
		want []string
	}{
		"a kept plan that runs no tool": {},
		"a kept plan that runs the tool": {
			plan: &plugin.PlanResponse{Steps: []plugin.Step{{Run: &plugin.Run{Program: "standin", Argv: []string{"--print-config"}}}}, Final: true},
			want: []string{"standin"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			keptCheck(t, "build one", func(k *asking, store port.Answers, _ model.ProjectCheck, again func() (model.ProjectCheck, error), _ func() int) {
				k.ask.Plugins.Steps = ranIsolated{k.ask.Plugins.Steps}
				if c.plan != nil {
					plant(t, k, store, plugin.OpPlan, c.plan.ToCanon())
					// what the plan's steps answer is asked of the module once
					if _, err := again(); err != nil {
						t.Fatal(err)
					}
				}
				steps, ran := coreapi.UnblockedSteps(k.ask.Plugins.Steps)
				k.ask.Plugins.Steps = steps
				if _, err := again(); err != nil {
					t.Fatal(err)
				}
				if len(k.live) != 0 {
					t.Fatalf("the control: the check asked the modules %v", k.live)
				}
				if got := ran(); !slices.Equal(got, c.want) {
					t.Errorf("named %q, want %q", got, c.want)
				}
			})
		})
	}
}
