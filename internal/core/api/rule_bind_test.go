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

// bindRule runs a bind of go.style.1 or id over the rulebook of one rule, line,
// with a tool that has the entry errorlint alone.
func bindRule(t *testing.T, line string, id model.RuleID, b model.Binding) (*model.RuleStorePlan, error) {
	t.Helper()
	record := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	_, p, root := stepWorld(t, stepBook(line), nil)
	has := func(context.Context, model.Binding, bool) ([]plugin.Entry, []string, error) {
		return []plugin.Entry{{Key: "errorlint", On: true}, {Key: "asleep"}}, []string{"one option is left out"}, nil
	}
	return coreapi.PlanRuleBind(context.Background(), p, coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: has},
		model.BindStoredRule{ID: id, Binding: b})
}

func errorlint() model.Binding {
	return model.Binding{Tool: "golangci-lint", Target: model.TargetSource, Key: "errorlint", Value: true,
		Severity: model.SeverityError, Rung: 0, RunPoint: model.RunCommit, Pair: 1, PairPath: "a.go",
		Misses: "An error <compared> & dropped.", Options: map[string]any{"errorf": true}}
}

// TestABindIsAddedToTheRulesLine: the plan writes the rule's own file, the
// binding last on its line with its keys in their order.
// Risk: a binding lands somewhere no load reads, or changes the line beside it.
func TestABindIsAddedToTheRulesLine(t *testing.T) {
	t.Parallel()
	line := stepRule(model.Must, model.Trial)
	plan, err := bindRule(t, line, "go.style.1", errorlint())
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSuffix(line, "}\n") + `,"bindings":[{"tool":"golangci-lint","target":"source","entry":"errorlint","value":true,` +
		`"severity":"error","rung":0,"run_point":"commit","pair":1,"pair_path":"a.go","misses":"An error <compared> & dropped.","options":{"errorf":true}}]}` + "\n"
	if len(plan.Notes) != 1 || plan.Notes[0] != "golangci-lint says: one option is left out" {
		t.Errorf("notes %q", plan.Notes)
	}
	if len(plan.Writes) != 2 || !strings.HasSuffix(plan.Writes[0].Path, rulesAt) || string(plan.Writes[0].Data) != want {
		t.Fatalf("writes %+v, want %s", plan.Writes, want)
	}
}

// TestABindIsRefusedByName: an unknown rule, a retired rule, an entry the tool
// does not have, an entry bound already and a rule with no example pair.
// Risk: a binding that holds nothing is written.
func TestABindIsRefusedByName(t *testing.T) {
	t.Parallel()
	whole := stepRule(model.Must, model.Trial)
	held := `,"bindings":[{"tool":"golangci-lint","target":"source","entry":"errorlint","severity":"error","rung":0,"run_point":"commit"}]}` + "\n"
	for name, tc := range map[string]struct {
		line, want string
		id         model.RuleID
		change     func(*model.Binding)
	}{
		"unknown rule":      {id: "go.style.9", want: "there is no rule go.style.9"},
		"retired":           {line: stepRule(model.Must, model.Retired), want: "is retired"},
		"unknown entry":     {change: func(b *model.Binding) { b.Key = "nosuch" }, want: "has no entry nosuch"},
		"entry read as off": {change: func(b *model.Binding) { b.Key = "asleep" }, want: "reads its entry asleep as off"},
		"bound already":     {line: strings.TrimSuffix(whole, "}\n") + held, want: "already"},
		"no pair":           {line: strings.Replace(whole, stepPairs, "", 1), want: "no example pair"},
		"unknown pair":      {change: func(b *model.Binding) { b.Pair = 2 }, want: "has no example pair 2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			line, id, b := tc.line, tc.id, errorlint()
			if line == "" {
				line = whole
			}
			if id == "" {
				id = "go.style.1"
			}
			if tc.change != nil {
				tc.change(&b)
			}
			if _, err := bindRule(t, line, id, b); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

// TestAnEntryTheToolLeftOutIsRefusedWithItsWords: what the tool says of the
// preset it made is part of the refusal.
// Risk: a value the tool does not know reads as an entry it does not have.
func TestAnEntryTheToolLeftOutIsRefusedWithItsWords(t *testing.T) {
	t.Parallel()
	b := errorlint()
	b.Key = "nosuch"
	_, err := bindRule(t, stepRule(model.Must, model.Trial), "go.style.1", b)
	if want := "has no entry nosuch; golangci-lint says: one option is left out"; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want %q", err, want)
	}
}

// TestABindsLineKeepsItsValue: the history's command line says the value bound.
// Risk: the line typed again binds the entry without it.
func TestABindsLineKeepsItsValue(t *testing.T) {
	t.Parallel()
	b := errorlint()
	b.Value = map[string]any{"pattern": "a($X)"}
	plan, err := bindRule(t, stepRule(model.Must, model.Trial), "go.style.1", b)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(plan.Writes, func(w model.RuleWrite) bool { return strings.Contains(string(w.Data), `"value":{"pattern":"a($X)"}`) }) {
		t.Error("no file of the plan holds the value on the rule's line")
	}
	history := string(plan.Writes[len(plan.Writes)-1].Data)
	if want := `--value {\"pattern\":\"a($X)\"}`; !strings.Contains(history, want) {
		t.Fatalf("history %s, want %s", history, want)
	}
}
