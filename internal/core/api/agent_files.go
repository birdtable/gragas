package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// AgentFresh are the files the harness of the project rb was loaded with
// (LoadFacts) is to have now: the index, then the rule files. A harness with
// no field for file patterns and no hook is a reviewer, and has its review
// file alone, whose pairs pairs reads. It writes nothing.
func AgentFresh(ctx context.Context, assets port.Assets, rb port.Rulebook, pairs func(model.RuleID, int) (*model.RulePair, error), harness plugin.HarnessSpec, changed map[string]string) ([]model.AgentFile, error) {
	if harness.FilePattern == nil && harness.Hook == nil {
		file, err := ReviewFile(ctx, assets, rb, pairs, harness, changed)
		if err != nil {
			return nil, err
		}
		return []model.AgentFile{file}, nil
	}
	index, err := AgentIndex(ctx, assets, rb, harness, changed)
	if err != nil {
		return nil, err
	}
	rules, err := AgentRules(ctx, assets, rb, harness, changed)
	if err != nil {
		return nil, err
	}
	return append([]model.AgentFile{index}, rules...), nil
}

// PlanAgentRefresh is the plan that brings the files of the harness of the
// plugin name in root up to fresh, against the list written of those gragas
// wrote: none fresh removes what the list holds of it, which is opting out. It
// reads what is there, and writes nothing.
func PlanAgentRefresh(tree port.Tree, root model.Root, name string, harness plugin.HarnessSpec, written []model.WrittenFile, fresh []model.AgentFile) (model.AgentPlan, error) {
	ask := project.AgentAsk{Plugin: name, Harness: harness, Written: written, Fresh: fresh}
	paths := make([]string, 0, len(written)+len(fresh))
	for _, w := range written {
		if w.Plugin == name {
			paths = append(paths, w.Path)
		}
	}
	for _, f := range fresh {
		paths = append(paths, f.Path)
	}
	ask.Held = make(map[string]model.Digest, len(paths))
	for _, p := range paths {
		data, err := tree.Read(root, p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return model.AgentPlan{}, fmt.Errorf("read %s: %w", p, err)
		default:
			ask.Held[p] = model.Digest(digest.Prefixed(data))
		}
	}
	plan, err := project.PlanAgentFiles(ask)
	if err != nil {
		return model.AgentPlan{}, fmt.Errorf("the agent files: %w", err)
	}
	return plan, nil
}
