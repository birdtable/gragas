package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// answered is a store that holds two rules for agents and the rules left out of
// every package.
type answered struct {
	port.Rulebook
	left []string
}

func (a answered) Select(_ context.Context, query string, _ ...any) (model.StoreRows, error) {
	var out model.StoreRows
	switch {
	case strings.Contains(query, "bool_and"):
		for _, id := range a.left {
			out.Rows = append(out.Rows, []any{id})
		}
	case strings.Contains(query, "g.excluded"):
		out.Columns = []string{"rulebook", "part", "tags", "excluded", "patterns", "rule_id", "statement", "page"}
		for _, id := range []string{"go.errors.1", "go.errors.2"} {
			out.Rows = append(out.Rows, []any{"example", "go", "", "", "**/*.go", id, "Say " + id + ".", ""})
		}
	}
	return out, nil
}

// oneQuery is the shipped queries as far as the agent rule files ask one.
type oneQuery struct{ port.Assets }

func (oneQuery) Read(string) ([]byte, error) {
	return []byte(`{"description":"the rules for agents","name":"agent-rules","sql":"SELECT g.excluded FROM g"}` + "\n"), nil
}

// TestAnAgentRuleFileHoldsNoRuleLeftOutEverywhere: the text for agents says
// nothing of a rule the project skips as a whole.
func TestAnAgentRuleFileHoldsNoRuleLeftOutEverywhere(t *testing.T) {
	t.Parallel()
	harness := plugin.HarnessSpec{Folder: ".helper", Index: "RULES.md", FilePattern: &plugin.FilePattern{}}
	for name, left := range map[string][]string{"none": nil, "one": {"go.errors.1"}, "both": {"go.errors.1", "go.errors.2"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files, err := coreapi.AgentRules(t.Context(), oneQuery{}, answered{left: left}, harness)
			if err != nil {
				t.Fatal(err)
			}
			said := ""
			for _, f := range files {
				said += string(f.Text)
			}
			for _, id := range []string{"go.errors.1", "go.errors.2"} {
				want := !strings.Contains(strings.Join(left, " "), id)
				if got := strings.Contains(said, id); got != want {
					t.Errorf("the files hold %s: %v, want %v: %s", id, got, want, said)
				}
			}
		})
	}
}
