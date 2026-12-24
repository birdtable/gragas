package coreapi_test

import (
	"context"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARewriteMendsALineOfARuleFileAlone: the rewrite reads the files as they
// are written, so a rule file's line written by hand is mended where it is, and
// rulebook.json, which is one document over lines, is left alone. Risk: a rule
// file no rewrite reaches, or a finding on a file that is not there.
func TestARewriteMendsALineOfARuleFileAlone(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/book", map[string]string{
		"rulebook.json":         "{\n  \"name\": \"example\"\n}\n",
		"core/go/rules/a.jsonl": "{\"id\": \"go.a.1\",\"statement\":\"s\",\"strength\":\"must\",\"status\":\"active\"}\n",
		"tags.jsonl":            "{\"tag_id\":\"a\"}\n",
	})
	plan, err := coreapi.PlanTableRewrite(context.Background(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Lines != 1 || len(plan.Writes) != 1 || plan.Writes[0].Path != "core/go/rules/a.jsonl" || string(plan.Writes[0].Data) != "{\"id\":\"go.a.1\",\"statement\":\"s\",\"strength\":\"must\",\"status\":\"active\"}\n" {
		t.Errorf("the plan = %d lines, %v, want the rule file's one line", plan.Lines, plan.Writes)
	}
}
