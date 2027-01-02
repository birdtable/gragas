package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// twoTargets binds lint-a a second time, at the config target, in go.errors.2.
func twoTargets(b *model.Book) {
	r := &b.Rules[1]
	r.Status = model.Active
	r.Pairs = []model.Pair{{Number: 1, Target: model.TargetConfig}}
	r.Bindings = []model.Binding{{Tool: "lint-a", Target: model.TargetConfig, Key: "wrap-errors", Value: true, Severity: model.SeverityError, Pair: 1, PairPath: "conf.txt"}}
}

// TestProveAsksAPluginOnceForEachTargetOfATool: one tool bound at two targets
// is asked once a target and a side, each ask with that target's examples
// alone, and each binding has its cell.
func TestProveAsksAPluginOnceForEachTargetOfATool(t *testing.T) {
	t.Parallel()
	pw := newProveWorldOf(t, proveBookValue(twoTargets), map[string]string{
		"book/pairs/go.errors.2/1/good.txt": "a\n", "book/pairs/go.errors.2/1/bad.txt": "b\n",
	})
	pw.steps.bads = []string{"errors.go:1:wrap-errors:wrap\n", "conf.txt:1:wrap-errors:wrap\n"}
	var asked []string
	plan := pw.standin.OnPlan
	pw.standin.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if in.For == plugin.ForRun {
			asked = append(asked, string(in.Target)+" "+strings.Join(in.Fixtures, ","))
		}
		return plan(in)
	}
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"source errors.go", "source errors.go", "config conf.txt", "config conf.txt"}
	if !slices.Equal(asked, want) {
		t.Errorf("the plugin was asked %q, want %q", asked, want)
	}
	if len(got.Cells) != 2 || got.Cells[0].Result != model.TruthPass || got.Cells[1].Result != model.TruthPass {
		t.Errorf("got %+v, want two passing cells", got.Cells)
	}
}
