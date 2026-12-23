package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// verifyTool is what a verify run knows of one tool of the project: the
// version the step runner found for it, the plugin's version as the adapter,
// and the path in the project's config set the tool is told to read.
type verifyTool struct {
	Version, Adapter, ConfigPath string
}

// verifyPlan is the work of a verify: the jobs to run, and, by name in order,
// the bound tools that are not ready (no version found, so the run says the
// tool is missing and names the version it needs) and those the project has
// no config file for.
type verifyPlan struct {
	Jobs     []proof.Job
	NotReady []string
	NoConfig []string
}

// verifyJobs plans a verify of rules over the project's config set: one job
// for each bound tool with a version, whose config is the project's own files
// (link.PlanVerify) and whose cases hold the rulebook's pairs, to be placed at
// the paths the bindings declare. It is pure: it reads only its arguments,
// makes no folder and runs no tool, so nothing is written under the project
// and nothing of its is executed.
func verifyJobs(rules []model.Rule, pairs []proof.Pair, configs []link.VerifyConfig, tools map[string]verifyTool) (verifyPlan, error) {
	lp, err := link.PlanVerify(rules, configs)
	if err != nil {
		return verifyPlan{}, fmt.Errorf("plan the verify: %w", err)
	}
	out := verifyPlan{NoConfig: lp.NoConfig}
	var given []proof.Tool
	for _, name := range canon.SortedKeys(boundRules(rules)) {
		t, ok := tools[name]
		if !ok || t.Version == "" {
			out.NotReady = append(out.NotReady, name)
			continue
		}
		path := t.ConfigPath
		if len(lp.Config[name]) == 0 {
			path = ""
		}
		given = append(given, proof.Tool{Name: name, Version: t.Version, Adapter: t.Adapter, Config: lp.Config[name], ConfigPath: path})
	}
	out.Jobs, err = proof.Jobs(nil, rules, pairs, given)
	if err != nil {
		return verifyPlan{}, fmt.Errorf("plan the jobs: %w", err)
	}
	return out, nil
}

// boundRules is the tools the rules' bindings name.
func boundRules(rules []model.Rule) map[string]bool {
	return boundTools(model.Book{Rules: rules})
}
