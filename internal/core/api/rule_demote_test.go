package coreapi_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/go-console/shell"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestDemoteTakesAnActiveRuleBackSoItMayLoseItsLastSource: the journey of rule
// demote at the core, over a format-3 book. An active may keeps its last
// source and the refusal names demote; a demote with no reason is refused and
// writes nothing; with a reason it is one history line holding the reason,
// the id kept, validate still finds nothing, and explain gives the reason; the proposed rule may
// then lose its last source, and validate still finds nothing; a second
// demote has nothing to do. Planted failure: a demote that writes no line, a
// rule renumbered on the way down, or a count that moves.
func TestDemoteTakesAnActiveRuleBackSoItMayLoseItsLastSource(t *testing.T) {
	t.Parallel()
	w, root := promoteWorld(t)
	ctx := context.Background()
	w.Seed("repo", map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure, "book/sources.yaml": promoteSources,
		"book/language/go/rules/errors.yaml": promoteRules, "book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	})
	at := func(run, cmd string) model.ChangeAsk {
		a := changeAsk(root, cmd)
		a.Run = run
		return a
	}
	findings := func() string {
		t.Helper()
		v, err := coreapi.Validate(ctx, w.Ports(), root, "")
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(v.Findings)
	}
	c, ref, err := coreapi.RulePromote(ctx, w.Ports(), at("run-1", "gragas rule promote go.errors.2"), model.PromoteRule{ID: "go.errors.2", Why: why()})
	if out := applied(t, c, ref, err); out.Word != model.Done || out.Nothing {
		t.Fatalf("promote a may: %+v", out)
	}
	before, history := findings(), read(t, w, root, "book/history.jsonl")
	if before != "[]" {
		t.Fatalf("the book does not validate clean: %s", before)
	}
	uncite := model.EditRule{ID: "go.errors.2", Uncite: []string{"effective-go"}}
	if _, ref, err = coreapi.RuleEdit(ctx, w.Ports(), at("run-2", "gragas rule edit go.errors.2 --uncite effective-go"), uncite); err != nil || ref == nil || !strings.Contains(ref.Hint(), "gragas rule demote go.errors.2 --reason") {
		t.Fatalf("an active rule's last source: ref = %v, err = %v; want refused naming demote", ref, err)
	}
	if _, ref, err = coreapi.RuleDemote(ctx, w.Ports(), at("run-3", "gragas rule demote go.errors.2"), model.DemoteRule{ID: "go.errors.2"}); err != nil || ref == nil || !strings.Contains(ref.Hint(), "--reason") {
		t.Fatalf("no reason: ref = %v, err = %v; want refused naming --reason", ref, err)
	}
	if read(t, w, root, "book/history.jsonl") != history {
		t.Fatal("a refused demote wrote a line")
	}
	const cmd = `gragas rule demote go.errors.2 --reason 'its only source is private'`
	c, ref, err = coreapi.RuleDemote(ctx, w.Ports(), at("run-4", cmd), model.DemoteRule{ID: "go.errors.2", Reason: "its only source is private"})
	if out := applied(t, c, ref, err); out.Word != model.Done || out.Nothing {
		t.Fatalf("demote: %+v", out)
	}
	rules := read(t, w, root, "book/language/go/rules/errors.yaml")
	if strings.Contains(rules, "status: active") || !strings.Contains(rules, "id: go.errors.2") {
		t.Errorf("go.errors.2 is not proposed under its id:\n%s", rules)
	}
	lines := strings.Split(strings.TrimSuffix(read(t, w, root, "book/history.jsonl"), "\n"), "\n")
	if last := lines[len(lines)-1]; len(lines) != 2 || !strings.Contains(last, `"kind":"demote"`) || !strings.Contains(last, `"entity":"rule:go.errors.2"`) || !strings.Contains(last, "its only source is private") {
		t.Errorf("history:\n%s\nwant one demote line after the promote, holding the reason", strings.Join(lines, "\n"))
	}
	if got := findings(); got != before {
		t.Errorf("validate after demote:\n%s\nbefore:\n%s", got, before)
	}
	if e, err := coreapi.ExplainRule(ctx, w.Ports(), root, "go.errors.2", coreapi.ExplainAsk{Words: posixWords}); err != nil || len(e.Rules) != 1 || e.Rules[0].Demoted != "its only source is private" {
		t.Errorf("explain after demote: %+v, %v; want the reason in demoted", e, err)
	}
	c, ref, err = coreapi.RuleEdit(ctx, w.Ports(), at("run-5", "gragas rule edit go.errors.2 --uncite effective-go"), uncite)
	if out := applied(t, c, ref, err); out.Word != model.Done || out.Nothing {
		t.Fatalf("uncite the demoted rule's last source: %+v", out)
	}
	if got := findings(); got != before {
		t.Errorf("validate after the uncite:\n%s\nbefore:\n%s", got, before)
	}
	c, ref, err = coreapi.RuleDemote(ctx, w.Ports(), at("run-6", cmd), model.DemoteRule{ID: "go.errors.2", Reason: "again"})
	if out := applied(t, c, ref, err); out.Word != model.Done || !out.Nothing {
		t.Errorf("a second demote: %+v, want done with nothing to do", out)
	}
}

// posixWords splits a recorded command as the CLI's line splitter does.
func posixWords(line string) ([]string, error) { return shell.Split(shell.POSIX, line) }
