package coreapi_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// pairWorld is a rulebook of one rule with no pair, and the examples of files
// below /examples.
func pairWorld(t *testing.T, rule string, files map[string]string) (*porttesting.World, port.Ports, model.Root, model.Root) {
	t.Helper()
	w, p, root := stepWorld(t, stepBook(rule), nil)
	return w, p, root, w.Seed("/examples", files)
}

// bindPair plans the bind of go.style.1 with the two examples typed.
func bindPair(p port.Ports, root model.Root, bad, good, at string) (*model.RuleStorePlan, error) {
	has := func(context.Context, model.Binding) (coreapi.BindRead, error) {
		return coreapi.BindRead{Entries: []plugin.Entry{{Key: "errorlint", On: true}}}, nil
	}
	ask := coreapi.BindAsk{Root: root, Who: "me", Record: barred, Entries: has}
	req := model.BindStoredRule{ID: "go.style.1", Binding: model.Binding{Tool: "golangci-lint", Key: "errorlint", PairPath: at}, Bad: bad, Good: good}
	return coreapi.PlanRuleBind(context.Background(), p, ask, req)
}

// TestABindRefusesExamplesThatMakeNoPair: each example that cannot be copied
// whole, plain and below its pair's folder is refused, and the refusal does
// not repeat a login that was typed.
// Risk: a link or a second name carries a file from elsewhere into the
// rulebook, or a pair is written that no proof can read.
func TestABindRefusesExamplesThatMakeNoPair(t *testing.T) {
	t.Parallel()
	free := strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1)
	many := map[string]string{"right.go": "package a\n"}
	for i := range 65 {
		many["wrong/"+strconv.Itoa(i)+".go"] = "package a\n"
	}
	files := map[string]string{"wrong.go": "package a\n", "right.go": "package a // right\n"}
	for name, c := range map[string]struct {
		rule      string
		files     map[string]string
		setup     func(w *porttesting.World, ex model.Root)
		bad, good string
		at, want  string
	}{
		"a link as the example": {setup: func(w *porttesting.World, ex model.Root) { w.Link(ex, "link.go", "wrong.go") }, bad: "/examples/link.go", want: "bad example"},
		"a link to a folder": {files: map[string]string{"dir/a.go": "package a\n", "right.go": "package a\n"},
			setup: func(w *porttesting.World, ex model.Root) { w.Link(ex, "link", "dir") }, bad: "/examples/link", want: "bad example"},
		"a link inside the folder": {files: map[string]string{"wrong/a.go": "package a\n", "right.go": "package a\n"},
			setup: func(w *porttesting.World, ex model.Root) { w.Link(ex, "wrong/b.go", "a.go") }, bad: "/examples/wrong", want: "bad example"},
		"a second name":  {setup: func(w *porttesting.World, ex model.Root) { w.Name(ex, "wrong.go", "other.go") }, want: "bad example"},
		"no extension":   {files: map[string]string{"wrong": "package a\n", "right.go": "package a\n"}, bad: "/examples/wrong", want: "has no extension"},
		"over the size":  {files: map[string]string{"wrong.go": strings.Repeat("a", 1<<20+1), "right.go": "package a\n"}, want: "bad example"},
		"too many files": {files: many, bad: "/examples/wrong", want: "holds more than 64 files"},
		"a file and a folder": {files: map[string]string{"wrong.go": "package a\n", "right/a.go": "package a\n"},
			good: "/examples/right", want: "make no pair"},
		"a path that climbs":  {at: "../a.go", want: "not a path a pair can stand at"},
		"a rule that has one": {rule: stepRule(model.Must, model.Trial), want: "pair"},
		"a login in what is typed": {setup: func(w *porttesting.World, _ model.Root) { w.Seed("https:/someone:hunter2@example.com", nil) },
			bad: "https://someone:hunter2@example.com/wrong.go", want: "not shown"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rule, seeded, bad, good := c.rule, c.files, c.bad, c.good
			if rule == "" {
				rule = free
			}
			if seeded == nil {
				seeded = files
			}
			if bad == "" {
				bad = "/examples/wrong.go"
			}
			if good == "" {
				good = "/examples/right.go"
			}
			w, p, root, ex := pairWorld(t, rule, seeded)
			if c.setup != nil {
				c.setup(w, ex)
			}
			plan, err := bindPair(p, root, bad, good, c.at)
			if err == nil {
				t.Fatalf("planned %q, want a refusal", plan.Shown)
			}
			if !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "hunter2") {
				t.Errorf("refused with %v, want %q", err, c.want)
			}
		})
	}
}

// emptied is a tree that lists nothing in any folder: a stand-in holds no
// folder without a file.
type emptied struct{ port.Tree }

func (emptied) List(model.Root, string, model.Scope) ([]model.Entry, error) { return nil, nil }

// TestABindRefusesAFolderWithNoFile: an example folder that lists no file is
// refused. Risk: a pair with one side empty, which proves nothing.
func TestABindRefusesAFolderWithNoFile(t *testing.T) {
	t.Parallel()
	free := strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1)
	_, p, _, _ := pairWorld(t, free, map[string]string{"wrong/a.go": "package a\n"})
	p.Tree = emptied{p.Tree}
	if files, err := coreapi.ReadExample(p, "bad", "/examples/wrong"); err == nil || !strings.Contains(err.Error(), "holds no file") {
		t.Errorf("gave %d files and %v", len(files), err)
	}
}

// TestABindNeverWritesOverAPairsPlace: a file put at the pair's place between
// the plan and the yes refuses the whole plan, and stays as it was.
// Risk: a file somebody just wrote is lost under a copied example.
func TestABindNeverWritesOverAPairsPlace(t *testing.T) {
	t.Parallel()
	free := strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1)
	w, p, root, _ := pairWorld(t, free, map[string]string{"wrong.go": "package a\n", "right.go": "package a // right\n"})
	plan, err := bindPair(p, root, "/examples/wrong.go", "/examples/right.go", "")
	if err != nil {
		t.Fatal(err)
	}
	at := plan.Writes[0].Path
	mine := &model.RuleStorePlan{Command: "mine", Writes: []model.RuleWrite{{Path: at, Data: []byte("mine\n"), Before: plan.Writes[0].Before}}}
	if err := coreapi.ApplyRuleStore(context.Background(), p, root, mine); err != nil {
		t.Fatal(err)
	}
	if err := coreapi.ApplyRuleStore(context.Background(), p, root, plan); err == nil {
		t.Fatal("the plan was applied over a file")
	}
	got, _ := w.File(root, at)
	rules, _ := w.File(root, rulesAt)
	history, _ := w.File(root, "history.jsonl")
	if got != "mine\n" || rules != free || history != "" {
		t.Errorf("left %q, the rules %q and the history %q", got, rules, history)
	}
}

// TestABindsDigestTellsItsFilesApart: two binds whose files join to the same
// bytes give two digests, and a copied file that holds a login is named.
// Risk: one digest for two plans in a history that stays, or a login copied
// into the rulebook unseen.
func TestABindsDigestTellsItsFilesApart(t *testing.T) {
	t.Parallel()
	free := strings.Replace(stepRule(model.Must, model.Trial), stepPairs, "", 1)
	plan := func(bad, good string) *model.RuleStorePlan {
		_, p, root, _ := pairWorld(t, free, map[string]string{"wrong.go": bad, "right.go": good})
		got, err := bindPair(p, root, "/examples/wrong.go", "/examples/right.go", "")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	one, other := plan("ab", "c"), plan("a", "bc")
	if one.Digest == other.Digest {
		t.Errorf("both plans are %s", one.Digest)
	}
	login := plan("// https://someone:hunter2@example.com/x\n", "package a\n")
	notes := strings.Join(login.Notes, "\n")
	if !strings.Contains(notes, "1/bad.go holds a login or a listed name") || strings.Contains(notes, "hunter2") || strings.Contains(notes, "good.go") {
		t.Errorf("notes %q", login.Notes)
	}
}
