package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheHistorySchemaTakesTheLineOfEveryGovernanceSetting: each field of the
// governance is changed by the command, and the line it writes holds the
// format's schema.
// Risk: the command writes a history line that validate then refuses.
func TestTheHistorySchemaTakesTheLineOfEveryGovernanceSetting(t *testing.T) {
	t.Parallel()
	values := map[string]string{
		"contribution": "proposals", "checker_publishers": "ada", "checker_second_reviewer": "true",
		"checker_proof": "sandboxed", "decision_required": "true", "trial_releases": "3", "review_days": "90",
	}
	dir := t.TempDir()
	identity := strings.Replace(realIdentity, `"reasoning_words":0}`, `"reasoning_words":0,"owners":[{"owner_id":"ada","checker_publishers":false}]}`, 1)
	for name, text := range map[string]string{"rulebook.json": identity, realFile: realRules, "history.jsonl": ""} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, full, []byte(text))
	}
	p := testWorld(t, nil, config.Config{StateDir: filepath.Join(t.TempDir(), "state")})
	root := opened(t, p, dir)
	say := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	applied := func(plan *model.RuleStorePlan, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err := coreapi.ApplyRuleStore(context.Background(), p, root, plan); err != nil {
			t.Fatal(err)
		}
	}
	decision := model.NewDecisionRecord{Slug: "longer", Title: "Longer", Text: "A release is a week.", Rejected: []string{"keep it"}}
	applied(coreapi.PlanDecisionNew(t.Context(), p, model.ChangeAsk{Root: root}, "me", say, decision))
	// The settings are the ones the command itself names when it refuses one it
	// does not know, so a setting added later is taken too.
	_, err := coreapi.PlanDecisionGovern(t.Context(), p, model.ChangeAsk{Root: root}, "me", say,
		model.GovernRulebook{Decision: "longer", Field: "none"})
	var refused *model.RuleRefused
	if !errors.As(err, &refused) {
		t.Fatalf("an unknown setting: %v", err)
	}
	names, ok := strings.CutPrefix(refused.Hint, "give --setting ")
	if !ok || len(strings.Split(names, ", ")) != len(values) {
		t.Fatalf("the settings the command names are %q; give each a value here", refused.Hint)
	}
	for name := range strings.SplitSeq(names, ", ") {
		value, ok := values[name]
		if !ok {
			t.Fatalf("no value to give %s: add one", name)
		}
		req := model.GovernRulebook{Decision: "longer", Field: name, Value: value}
		applied(coreapi.PlanDecisionGovern(t.Context(), p, model.ChangeAsk{Root: root}, "me", say, req))
		history, err := os.ReadFile(filepath.Join(dir, "history.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(history)), "\n")
		line := lines[len(lines)-1]
		if !strings.Contains(line, `"field":"`+name+`"`) {
			t.Fatalf("%s: the last line is of another change: %s", name, line)
		}
		problems, err := p.Schema.Check("v3/history.schema.json", []byte(line), func(s string) string { return s })
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != 0 {
			t.Errorf("%s: the schema refuses the line: %+v", name, problems)
		}
	}
}
