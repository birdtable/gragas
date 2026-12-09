package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

func verifyRulesOf(tools ...string) []model.Rule {
	var bs []model.Binding
	for _, t := range tools {
		bs = append(bs, model.Binding{Tool: t, Target: model.TargetConfig, Pair: 1, PairPath: "src/a.txt"})
	}
	return []model.Rule{{ID: "r1", Bindings: bs}}
}

func TestVerifyJobsRunsEachToolOverTheProjectsConfig(t *testing.T) {
	t.Parallel()
	cfg := []link.VerifyConfig{{Tool: "lint", File: model.File{Path: ".lintrc", Data: []byte("project")}}}
	pairs := []proof.Pair{{Rule: "r1", Number: 1}}
	got, err := verifyJobs(verifyRulesOf("lint"), pairs, cfg, map[string]verifyTool{"lint": {Version: "1.2.3", Adapter: "0.1", ConfigPath: ".lintrc"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Jobs) != 1 || got.Jobs[0].Tool != "lint" || got.Jobs[0].Version != "1.2.3" {
		t.Fatalf("jobs = %+v", got.Jobs)
	}
	j := got.Jobs[0]
	if len(j.Config) != 1 || string(j.Config[0].Data) != "project" || j.ConfigPath != ".lintrc" {
		t.Fatalf("config = %+v at %q", j.Config, j.ConfigPath)
	}
	if len(j.Cases) != 1 || j.Cases[0].Pair.Number != 1 {
		t.Fatalf("cases = %+v", j.Cases)
	}
}

func TestVerifyJobsNamesATooWithNoVersionAsNotReady(t *testing.T) {
	t.Parallel()
	cfg := []link.VerifyConfig{{Tool: "lint", File: model.File{Path: ".lintrc"}}}
	got, err := verifyJobs(verifyRulesOf("lint", "fmt"), []proof.Pair{{Rule: "r1", Number: 1}}, cfg,
		map[string]verifyTool{"lint": {Version: "1.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.NotReady, []string{"fmt"}) {
		t.Fatalf("NotReady = %v", got.NotReady)
	}
	if !slices.Equal(got.NoConfig, []string{"fmt"}) {
		t.Fatalf("NoConfig = %v", got.NoConfig)
	}
	if len(got.Jobs) != 1 {
		t.Fatalf("jobs = %+v", got.Jobs)
	}
}

func TestVerifyJobsNamesNoConfigPathWhenTheProjectHasNone(t *testing.T) {
	t.Parallel()
	got, err := verifyJobs(verifyRulesOf("lint"), []proof.Pair{{Rule: "r1", Number: 1}}, nil,
		map[string]verifyTool{"lint": {Version: "1.0", ConfigPath: ".lintrc"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Jobs) != 1 || got.Jobs[0].ConfigPath != "" || len(got.Jobs[0].Config) != 0 {
		t.Fatalf("jobs = %+v", got.Jobs)
	}
}
