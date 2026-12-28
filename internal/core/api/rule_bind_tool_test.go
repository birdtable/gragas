package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestABindWritesTheRowOfAToolTheRulebookHoldsNone: the plan of a bind to a
// tool with no row adds the row, and a bind to a tool that has one adds none.
// The store the plan is judged by is loaded with one row of the tool either way.
// Risk: a bind a person can only finish by editing the tools table by hand, or
// one refused for the row it writes itself.
func TestABindWritesTheRowOfAToolTheRulebookHoldsNone(t *testing.T) {
	t.Parallel()
	record := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	has := func(context.Context, model.Binding, bool) ([]plugin.Entry, []string, error) {
		return []plugin.Entry{{Key: "errorlint", On: true}}, nil, nil
	}
	for tool, want := range map[string]bool{"golangci-lint": false, "standin": true} {
		w, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Trial)), nil)
		plan, err := coreapi.PlanRuleBind(context.Background(), p, coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: has},
			model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: tool, Key: "errorlint", Pair: 1, PairPath: "a.go"}})
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		row := `"tool_id":"` + tool + `"`
		got := slices.ContainsFunc(plan.Writes, func(w model.RuleWrite) bool {
			return strings.HasSuffix(w.Path, "tools.jsonl") && w.Append && strings.Contains(string(w.Data), row)
		})
		if got != want {
			t.Errorf("%s: the plan writes the tool's row: %t, want %t", tool, got, want)
		}
		loads, rows := w.StoreLoaded(), 0
		if len(loads) == 0 {
			t.Fatalf("%s: the plan was judged by no store", tool)
		}
		for _, f := range loads[len(loads)-1].Files {
			if f.Name == "tools.jsonl" {
				rows += strings.Count(string(f.Data), row)
			}
		}
		if rows != 1 {
			t.Errorf("%s: the store the plan is judged by was loaded with %d rows of the tool, want 1", tool, rows)
		}
	}
}
