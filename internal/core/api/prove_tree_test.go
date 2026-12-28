package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// treeWorld is the prove world whose pair is two folders, the bad one holding
// also beside its source file, with a finding in that folder's source file.
func treeWorld(t *testing.T, takes bool, also string) proveWorld {
	t.Helper()
	pw := newProveWorld(t, strings.Replace(proveRules(), "pair_path: errors.go", "pair_path: errs", 1), map[string]string{
		"book/pairs/go.errors.1/1/good/errs/a.go":   "package x\n",
		"book/pairs/go.errors.1/1/bad/errs/a.go":    "package x // bad\n",
		"book/pairs/go.errors.1/1/bad/errs/" + also: "x\n",
	})
	for _, f := range []string{"book/pairs/go.errors.1/1/good.go", "book/pairs/go.errors.1/1/bad.go"} {
		if err := pw.ports.Writer.Remove(pw.root, f); err != nil {
			t.Fatal(err)
		}
	}
	if takes {
		pw.standin.Facts.PairTrees, pw.standin.Facts.Needs = new(true), []string{plugin.FeaturePairTrees}
	}
	pw.standin.Facts.CodeConfigs = []string{"lint.config.go"}
	pw.steps.bad = "errs/a.go:1:wrap-errors:wrap the error\n"
	return pw
}

// TestAPairOfFoldersIsProvenByAPluginThatTakesOne: the manifest's pair_trees
// reaches the run, and a tool's config anywhere in a tree has the pair run
// sandboxed.
func TestAPairOfFoldersIsProvenByAPluginThatTakesOne(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		takes  bool
		also   string
		placed []model.Level
		proof  model.ProofLevel
	}{
		{true, "b.go", []model.Level{model.Isolated, model.Isolated}, model.ProofIsolated},
		{true, "sub/lint.config.go", []model.Level{model.Sandboxed, model.Sandboxed}, model.ProofSandboxed},
		{false, "b.go", nil, ""},
	} {
		pw := treeWorld(t, c.takes, c.also)
		var hints []string
		ask := proveAsk(pw.root, true)
		ask.Hint = func(s string) { hints = append(hints, s) }
		got, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if err != nil {
			t.Fatal(err)
		}
		if held, _ := levelsOf(pw, "errs/a.go"); !slices.Equal(held, c.placed) {
			t.Errorf("takes %t, %s: placed at %v, want %v", c.takes, c.also, held, c.placed)
		}
		said := slices.ContainsFunc(hints, func(s string) bool { return strings.Contains(s, "takes no pair of several files") })
		if said == c.takes {
			t.Errorf("takes %t: said before the run: %q", c.takes, hints)
		}
		if len(got.Cells) != 1 || got.Cells[0].Reached != c.proof {
			t.Errorf("takes %t, %s: cells %+v, want one at %q", c.takes, c.also, got.Cells, c.proof)
		}
	}
}
