package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// configExampleWorld is the prove world whose one example is placed at
// pairPath, with a manifest that lists configs as its code_configs.
func configExampleWorld(t *testing.T, pairPath string, configs ...string) proveWorld {
	t.Helper()
	pw := newProveWorld(t, strings.Replace(proveRules(), "pair_path: errors.go", "pair_path: "+pairPath, 1), nil)
	pw.standin.Facts.CodeConfigs = append([]string{}, configs...)
	pw.steps.bad = pairPath + ":1:wrap-errors:wrap the error\n"
	return pw
}

// TestAnExampleWithAToolsConfigNameIsRunSandboxed: with no level given, an
// example placed at a name the manifest lists in code_configs is run in a
// sandboxed folder on both sides, and in no other. Risk: the tool runs the
// example as its config at a level that does not hold it.
func TestAnExampleWithAToolsConfigNameIsRunSandboxed(t *testing.T) {
	t.Parallel()
	pw := configExampleWorld(t, "lint.config.go", "lint.config.go")
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	var placed int
	for _, pr := range pw.w.Prepared {
		if len(pr.Fixtures) == 0 {
			continue
		}
		placed++
		if pr.Level != model.Sandboxed {
			t.Errorf("the example %s was placed at the level %s, want sandboxed", pr.Fixtures[0].Path, pr.Level)
		}
	}
	if placed != 2 || len(got.Cells) != 1 {
		t.Errorf("%d folders held the example and the cells are %+v, want two and one cell", placed, got.Cells)
	}
}
