package coreapi_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestABindSaysWhyNoToolCanJudge: the text a bind is given for a review
// binding is in the line its plan writes and in the command recorded for it.
// Risk: a member bind takes and drops, so only a hand can write it.
func TestABindSaysWhyNoToolCanJudge(t *testing.T) {
	t.Parallel()
	var line string
	record := func(argv []string) (string, error) {
		line = strings.Join(argv, " ")
		return line, nil
	}
	_, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Trial)), nil)
	has := func(context.Context, model.Binding, bool) ([]plugin.Entry, []string, error) {
		return []plugin.Entry{{Key: "apt", On: true}}, nil, nil
	}
	plan, err := coreapi.PlanRuleBind(context.Background(), p, coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: has},
		model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "golangci-lint", Key: "apt", Rung: model.MaxRung, Pair: 1, PairPath: "a.go", NoTool: "a person says"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "--no-tool a person says"; !strings.Contains(line, want) {
		t.Errorf("the line is %s, want %s in it", line, want)
	}
	if got := fmt.Sprintf("%+v", plan); !strings.Contains(got, `"no_tool":"a person says"`) {
		t.Errorf("the plan shows no no_tool: %s", got)
	}
}
