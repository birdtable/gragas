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
// Risk: a bind a person can only finish by editing the tools table by hand.
func TestABindWritesTheRowOfAToolTheRulebookHoldsNone(t *testing.T) {
	t.Parallel()
	record := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	has := func(context.Context, model.Binding, bool) ([]plugin.Entry, []string, error) {
		return []plugin.Entry{{Key: "errorlint", On: true}}, nil, nil
	}
	for tool, want := range map[string]bool{"golangci-lint": false, "standin": true} {
		book := stepBook(stepRule(model.Must, model.Trial))
		book["tools.jsonl"] = `{"tool_id":"golangci-lint","description":"Lints Go source.","hand_written_presets":false}` + "\n"
		_, p, root := stepWorld(t, book, nil)
		plan, err := coreapi.PlanRuleBind(context.Background(), p, coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: has},
			model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: tool, Key: "errorlint", Pair: 1, PairPath: "a.go"}})
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		got := slices.ContainsFunc(plan.Writes, func(w model.RuleWrite) bool {
			return strings.HasSuffix(w.Path, "tools.jsonl") && w.Append && strings.Contains(string(w.Data), `"tool_id":"`+tool+`"`)
		})
		if got != want {
			t.Errorf("%s: the plan writes the tool's row: %t, want %t", tool, got, want)
		}
	}
}
