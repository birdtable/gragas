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
	has := func(context.Context, model.Binding, bool) ([]plugin.Entry, []string, error) {
		return []plugin.Entry{{Key: "errorlint", On: true}}, nil, nil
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
	has := func(context.Context, model.Binding, bool) ([]plugin.Entry, []string, error) {
		return []plugin.Entry{{Key: "errorlint", On: true}}, nil, nil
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

// TestABindOfAStandingPairSaysWhetherItsSidesAreFolders: a bind that makes no
// pair asks the tool with what the pair it names holds, so a plugin that takes
// no folders refuses one that stands there.
// Risk: a binding written that prove cannot run.
func TestABindOfAStandingPairSaysWhetherItsSidesAreFolders(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		good   string
		folder bool
	}{{"pairs/go.style.1/1/good.go", false}, {"pairs/go.style.1/1/good/a.go", true}} {
		files := stepBook(stepRule(model.Must, model.Trial))
		files[c.good] = "package good\n"
		_, p, root := stepWorld(t, files, nil)
		var folders []bool
		has := func(_ context.Context, _ model.Binding, folder bool) ([]plugin.Entry, []string, error) {
			folders = append(folders, folder)
			return []plugin.Entry{{Key: "errorlint", On: true}}, nil, nil
		}
		req := model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "golangci-lint", Key: "errorlint", Pair: 1}}
		_, err := coreapi.PlanRuleBind(context.Background(), p, coreapi.BindAsk{Root: root, Who: "me", Record: barred, Entries: has}, req)
		if err != nil || !slices.Equal(folders, []bool{c.folder}) {
			t.Errorf("%s: the tool was asked with folder %v, %v; want %t", c.good, folders, err, c.folder)
		}
	}
}
