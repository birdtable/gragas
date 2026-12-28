package coreapi_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestABindOfTwoExamplesWritesTheRulesPair: a rule with no pair gets one from
// two files, numbered 1, named on its line in the same plan, and the history
// keeps no path that was typed.
// Risk: a rule that cannot be bound without an edit by hand, or a path of one
// machine kept in the rulebook.
func TestABindOfTwoExamplesWritesTheRulesPair(t *testing.T) {
	t.Parallel()
	rule := strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1)
	var line string
	record := func(argv []string) (string, error) {
		line = strings.Join(argv, " ")
		return line, nil
	}
	w, p, root := stepWorld(t, stepBook(rule), nil)
	w.Seed("/examples", map[string]string{"wrong.go": "package a\n", "right.go": "package a // right\n"})
	has := func(context.Context, model.Binding) (coreapi.BindRead, error) {
		return coreapi.BindRead{Entries: []plugin.Entry{{Key: "errorlint", On: true}}}, nil
	}
	ask := coreapi.BindAsk{Root: root, Who: "me", Record: record, Entries: has}
	req := model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "golangci-lint", Key: "errorlint"}, Bad: "/examples/wrong.go", Good: "/examples/right.go"}
	plan, err := coreapi.PlanRuleBind(context.Background(), p, ask, req)
	if err != nil {
		t.Fatal(err)
	}
	var wrote []string
	for _, wr := range plan.Writes {
		wrote = append(wrote, wr.Path)
	}
	for _, want := range []string{"pairs/go.style.1/1/bad.go", "pairs/go.style.1/1/good.go"} {
		if !slices.ContainsFunc(wrote, func(at string) bool { return strings.HasSuffix(at, want) }) {
			t.Errorf("the plan writes %q, want %s among them", wrote, want)
		}
	}
	if strings.Contains(line, "/examples") || !strings.Contains(line, "--pair 1 --pair-path example.go") {
		t.Errorf("the history keeps %s", line)
	}
	if got := strings.Join(plan.Argv, " "); !strings.HasSuffix(got, "--bad /examples/wrong.go --good /examples/right.go") || strings.Contains(got, "--pair ") {
		t.Errorf("the line to type again is %s", got)
	}
}

// TestABindOfTwoFoldersStandsAtTheFileTheyDifferIn: a folder pair is copied as
// two trees, numbered after the pair folder that is there, and stands at the
// one file of the bad side that the good side holds otherwise.
// Risk: a pair written over another, or one that stands at a file no entry
// reports.
func TestABindOfTwoFoldersStandsAtTheFileTheyDifferIn(t *testing.T) {
	t.Parallel()
	files := stepBook(strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1))
	files["pairs/go.style.1/4/bad.go"] = "package old\n"
	w, p, root := stepWorld(t, files, nil)
	w.Seed("/examples", map[string]string{
		"wrong/go.mod": "module m\n", "wrong/a/a.go": "package a\n",
		"right/go.mod": "module m\n", "right/a/a.go": "package a // right\n",
	})
	has := func(context.Context, model.Binding) (coreapi.BindRead, error) {
		return coreapi.BindRead{Entries: []plugin.Entry{{Key: "errorlint", On: true}}}, nil
	}
	ask := coreapi.BindAsk{Root: root, Who: "me", Record: barred, Entries: has}
	req := model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "golangci-lint", Key: "errorlint"}, Bad: "/examples/wrong/", Good: "/examples/right"}
	plan, err := coreapi.PlanRuleBind(context.Background(), p, ask, req)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan.Argv, " "); !strings.Contains(got, "--bad /examples/wrong/") {
		t.Errorf("the line to type again is %s", got)
	}
	shown := strings.Join(plan.Shown, "\n")
	for _, want := range []string{"pairs/go.style.1/5/bad/a/a.go: new file, 10 bytes", "pairs/go.style.1/5/good/go.mod: new file, 9 bytes", `"pair_path":"a/a.go"`} {
		if !strings.Contains(shown, want) {
			t.Errorf("shown:\n%s\nwant %s", shown, want)
		}
	}
}

// TestABindRefusesAPairOfSeveralFilesThatItsPluginDoesNotRun: a plugin that
// takes a pair of one file alone is not bound to one of two folders, made by
// the bind or standing there already; a plugin that takes them is, and so is a
// pair of one file.
// Risk: a binding written that prove refuses minutes later.
func TestABindRefusesAPairOfSeveralFilesThatItsPluginDoesNotRun(t *testing.T) {
	t.Parallel()
	examples := map[string]string{
		"wrong/go.mod": "module m\n", "wrong/a/a.go": "package a\n",
		"right/go.mod": "module m\n", "right/a/a.go": "package a // right\n",
		"wrong.go": "package a\n", "right.go": "package a // right\n",
	}
	standing := map[string]string{"pairs/go.style.1/1/bad/a.go": "package a\n", "pairs/go.style.1/1/good/a.go": "package a // right\n"}
	for name, c := range map[string]struct {
		bad, good string
		oneFile   bool
		refused   bool
	}{
		"two folders, one file taken":     {bad: "/examples/wrong", good: "/examples/right", oneFile: true, refused: true},
		"two folders, trees taken":        {bad: "/examples/wrong", good: "/examples/right"},
		"two files, one file taken":       {bad: "/examples/wrong.go", good: "/examples/right.go", oneFile: true},
		"a tree standing, one file taken": {oneFile: true, refused: true},
		"a tree standing, trees taken":    {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rule := stepRule(model.Must, model.Trial)
			b, files := errorlint(), map[string]string{}
			if c.bad != "" {
				rule = strings.Replace(rule, stepPairs, "", 1)
				b.Pair, b.PairPath = 0, ""
			}
			maps.Copy(files, stepBook(rule))
			if c.bad == "" {
				maps.Copy(files, standing)
			}
			w, p, root := stepWorld(t, files, nil)
			w.Seed("/examples", examples)
			has := func(context.Context, model.Binding) (coreapi.BindRead, error) {
				return coreapi.BindRead{Entries: []plugin.Entry{{Key: "errorlint", On: true}}, OneFile: c.oneFile}, nil
			}
			_, err := coreapi.PlanRuleBind(context.Background(), p, coreapi.BindAsk{Root: root, Who: "me", Record: barred, Entries: has},
				model.BindStoredRule{ID: "go.style.1", Binding: b, Bad: c.bad, Good: c.good})
			switch {
			case c.refused && (err == nil || !strings.Contains(err.Error(), "takes no pair of several files")):
				t.Errorf("err = %v, want the pair of several files refused", err)
			case !c.refused && err != nil:
				t.Errorf("refused: %v", err)
			}
		})
	}
}
