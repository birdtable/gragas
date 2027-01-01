package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestVerifyHoldsAJobThatReachesProjectCodeToTheSandbox: each way a job can
// reach the project's own code raises it on its own, and a data config of a
// plugin that says it loads none keeps its level.
func TestVerifyHoldsAJobThatReachesProjectCodeToTheSandbox(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	link := model.Link{Path: "node_modules", Dir: "/w/node_modules"}
	rows := []struct {
		name    string
		tool    string
		config  string
		listed  []string
		loads   *bool
		resolve model.Link
		want    model.Level
	}{
		{"a linked folder", "lint", "lint.json", []string{}, &no, link, model.Sandboxed},
		{"a script the manifest does not list", "lint", "lint.config.js", []string{}, &no, model.Link{}, model.Sandboxed},
		{"a data file that loads code", "lint", "lint.json", []string{}, &yes, model.Link{}, model.Sandboxed},
		{"a manifest that does not say", "lint", "lint.json", []string{}, nil, model.Link{}, model.Sandboxed},
		{"a name the manifest lists", "lint", "lint.json", []string{"lint.json"}, &no, model.Link{}, model.Sandboxed},
		{"a manifest with no list", "lint", "lint.json", nil, &no, model.Link{}, model.Sandboxed},
		{"a data file that loads none", "lint", "lint.json", []string{}, &no, model.Link{}, model.Isolated},
		{"gragas's own job", proof.Program, "rules.yaml", nil, nil, model.Link{}, model.Isolated},
	}
	for _, r := range rows {
		jobs := []proof.Job{{Tool: r.tool, Level: model.Isolated, Resolve: r.resolve, Config: []model.File{{Path: r.config}}}}
		got := verifyLevels(porttesting.NewWorld(t).Ports().FileNames, model.Isolated, jobs, func(string) plugin.Tool {
			return plugin.Tool{CodeConfigs: r.listed, ConfigLoadsCode: r.loads}
		})
		if got[0].Level != r.want {
			t.Errorf("%s: the job runs at %q, want %q", r.name, got[0].Level, r.want)
		}
		if jobs[0].Level != model.Isolated {
			t.Errorf("%s: the job given was changed", r.name)
		}
	}
}

// TestWithTheBlockSetEveryJobOfVerifyIsHeld: a job whose data config loads no
// code is held to the sandboxed level where the settings hold every program;
// gragas's own job starts none and keeps its level.
func TestWithTheBlockSetEveryJobOfVerifyIsHeld(t *testing.T) {
	t.Parallel()
	no := false
	for tool, want := range map[string]model.Level{"lint": model.Sandboxed, proof.Program: model.Isolated} {
		w := porttesting.NewWorld(t)
		w.SandboxHoldsAll()
		p := w.Ports()
		jobs := []proof.Job{{Tool: tool, Level: model.Isolated, Config: []model.File{{Path: "lint.json"}}}}
		got := verifyLevels(p.FileNames, p.Sandbox.Floor(), jobs, func(string) plugin.Tool {
			return plugin.Tool{CodeConfigs: []string{}, ConfigLoadsCode: &no}
		})
		if got[0].Level != want {
			t.Errorf("%s: the job runs at %q, want %q", tool, got[0].Level, want)
		}
	}
}
