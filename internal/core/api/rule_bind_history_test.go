package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestABindIsKeptInTheHistory: the plan of a bind names the rule, the change of
// its bindings and no step of its life.
// Risk: a binding lands that the history does not tell of.
func TestABindIsKeptInTheHistory(t *testing.T) {
	t.Parallel()
	var line string
	record := func(argv []string) (string, error) {
		line = strings.Join(argv, " ")
		return line, nil
	}
	_, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Trial)), nil)
	has := func(context.Context, model.Binding) (coreapi.BindRead, error) {
		return coreapi.BindRead{Entries: []plugin.Entry{{Key: "errorlint", On: true}}}, nil
	}
	plan, err := coreapi.PlanRuleBind(context.Background(), p, coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: has},
		model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "golangci-lint", Key: "errorlint", Pair: 1, PairPath: "a.go",
			Options: map[string]any{"max": float64(60), "word": "x", "digits": "7"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `--pair 1 --pair-path a.go --option digits="7" --option max=60 --option word=x`; !strings.HasSuffix(line, want) {
		t.Errorf("the line is %s, want it to end %s", line, want)
	}
	e := plan.Entry
	if e.Kind != "bind" || e.Entity != "rule:go.style.1" || e.Before == nil || *e.Before != e.After {
		t.Fatalf("got %+v", e)
	}
	if len(e.Changed) != 1 || e.Changed[0].Field != "bindings" {
		t.Fatalf("changed %+v", e.Changed)
	}
}
