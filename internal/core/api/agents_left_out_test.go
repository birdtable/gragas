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
	case strings.Contains(query, "bool_and") && strings.Contains(query, "'not_taken'"):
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
			files, err := coreapi.AgentRules(t.Context(), oneQuery{}, answered{left: left}, harness, coreapi.AgentSaid{})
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

// reviewed is answered with two rules that a review holds.
type reviewed struct{ answered }

func (r reviewed) Select(ctx context.Context, query string, args ...any) (model.StoreRows, error) {
	if !strings.Contains(query, "FROM review") {
		if strings.Contains(query, "bool_and") {
			return r.answered.Select(ctx, query, args...)
		}
		return model.StoreRows{}, nil
	}
	out := model.StoreRows{Columns: []string{"rule_id", "question", "value", "number", "checked"}}
	for _, id := range []string{"go.errors.1", "go.errors.2"} {
		out.Rows = append(out.Rows, []any{id, "Is it so?", "v", int64(1), false})
	}
	return out, nil
}

// reviewQuery is the shipped queries as far as the review file asks one.
type reviewQuery struct{ port.Assets }

func (reviewQuery) Read(string) ([]byte, error) {
	return []byte(`{"description":"the rules a review holds","name":"review-rules","sql":"SELECT * FROM review"}` + "\n"), nil
}

// TestAReviewFileHoldsNoRuleLeftOutEverywhere: a reviewer is asked nothing of a
// rule the project skips as a whole or does not take.
func TestAReviewFileHoldsNoRuleLeftOutEverywhere(t *testing.T) {
	t.Parallel()
	harness := plugin.HarnessSpec{Folder: ".helper", Index: "REVIEW.md"}
	pair := func(model.RuleID, int) (*model.RulePair, error) { return nil, nil }
	file, err := coreapi.ReviewFile(t.Context(), reviewQuery{}, reviewed{answered{left: []string{"go.errors.1"}}}, pair, harness, coreapi.AgentSaid{})
	if err != nil {
		t.Fatal(err)
	}
	if said := string(file.Text); strings.Contains(said, "go.errors.1") || !strings.Contains(said, "go.errors.2") {
		t.Errorf("the review file is %s", said)
	}
}
