package proof_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// jobsTree is a book of three rules over two tools, its loaded pairs, and the
// tools found: lint at two versions, vet at one, and fmt, which no binding
// names.
func jobsTree() ([]model.Rule, []proof.Pair, []proof.Tool) {
	bind := func(tool, key string, rung model.Rung, pair int, at string) model.Binding {
		return model.Binding{Tool: tool, Target: "code", Key: key, Rung: rung, Pair: pair, PairPath: at}
	}
	rules := []model.Rule{
		{ID: "go.c.1", Bindings: []model.Binding{bind("lint", "c1", 3, 1, "src/c.go"), bind("vet", "c2", 3, 2, "src/c2.go")}},
		{ID: "go.a.1", Bindings: []model.Binding{bind("lint", "a1", 3, 1, "src/a.go"), bind("lint", "a2", model.MaxRung, 0, "")}},
		{ID: "go.b.1", Bindings: []model.Binding{bind("lint", "b1", 2, 0, "")}},
	}
	pair := func(rule model.RuleID, n int, d string) proof.Pair {
		return proof.Pair{Rule: rule, Number: n, Digest: model.Digest("sha256:" + d),
			Good: proof.Example{Name: "good.go", Data: []byte("ok")}, Bad: proof.Example{Name: "bad.go", Data: []byte(d)}}
	}
	pairs := []proof.Pair{pair("go.c.1", 1, "c1"), pair("go.c.1", 2, "c2"), pair("go.a.1", 1, "a1")}
	cfg := []model.File{{Path: "lint.yaml", Data: []byte("a: 1\n")}}
	tools := []proof.Tool{
		{Name: "vet", Version: "0.9.0", Adapter: "1.0.0"},
		{Name: "lint", Version: "2.0.0", Adapter: "1.1.0", Config: cfg, ConfigPath: "lint.yaml"},
		{Name: "fmt", Version: "1.0.0", Adapter: "1.0.0"},
		{Name: "lint", Version: "1.9.0", Adapter: "1.1.0", Config: cfg, ConfigPath: "lint.yaml"},
	}
	return rules, pairs, tools
}

// TestJobsHoldEveryBindingOfAToolWithItsPair is the builder at its plainest:
// one job per tool version a binding names, ordered by tool and version; each
// holds every binding of its tool in the order of the rule's id and the
// binding's place in the rule, with the pair the binding names, and the
// tool's config as given.
func TestJobsHoldEveryBindingOfAToolWithItsPair(t *testing.T) {
	t.Parallel()
	rules, pairs, tools := jobsTree()
	jobs, err := proof.Jobs(nil, rules, pairs, tools)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		rule model.RuleID
		key  string
		pair model.Digest
	}
	summary := func(j proof.Job) (string, []row) {
		var rows []row
		for _, c := range j.Cases {
			rows = append(rows, row{c.Rule, c.Binding.Key, c.Pair.Digest})
		}
		return j.Tool + " " + j.Version, rows
	}
	lint := []row{{"go.a.1", "a1", "sha256:a1"}, {"go.a.1", "a2", ""}, {"go.b.1", "b1", ""}, {"go.c.1", "c1", "sha256:c1"}}
	want := []struct {
		name string
		rows []row
	}{
		{"lint 1.9.0", lint},
		{"lint 2.0.0", lint},
		{"vet 0.9.0", []row{{"go.c.1", "c2", "sha256:c2"}}},
	}
	if len(jobs) != len(want) {
		t.Fatalf("got %d jobs, want %d (fmt binds nothing, so it makes none): %+v", len(jobs), len(want), jobs)
	}
	for i, w := range want {
		name, rows := summary(jobs[i])
		if name != w.name || !slices.Equal(rows, w.rows) {
			t.Errorf("job %d = %s %+v, want %s %+v", i, name, rows, w.name, w.rows)
		}
	}
	if j := jobs[0]; j.Adapter != "1.1.0" || j.ConfigPath != "lint.yaml" || len(j.Config) != 1 || j.Config[0].Path != "lint.yaml" {
		t.Errorf("the lint job's adapter and config = %q %q %+v, want the tool's", j.Adapter, j.ConfigPath, j.Config)
	}
}

// TestJobsAreTheSameWhateverOrderTheTreeIsReadIn holds the order to the tree:
// the rules, pairs and tools given in any order make the same jobs, so every
// case has the same Inputs and a second plan of an unchanged tree finds
// nothing stale.
func TestJobsAreTheSameWhateverOrderTheTreeIsReadIn(t *testing.T) {
	t.Parallel()
	rules, pairs, tools := jobsTree()
	want, err := proof.Jobs(nil, rules, pairs, tools)
	if err != nil {
		t.Fatal(err)
	}
	for seed := range uint64(64) {
		r := &draw{state: seed}
		rs, ps, ts := slices.Clone(rules), slices.Clone(pairs), slices.Clone(tools)
		shuffle(r, rs)
		shuffle(r, ps)
		shuffle(r, ts)
		got, err := proof.Jobs(nil, rs, ps, ts)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: the jobs of a reordered read = %+v, want %+v", seed, got, want)
		}
		for i, j := range got {
			for k, c := range j.Cases {
				if proof.Inputs(j, c) != proof.Inputs(want[i], want[i].Cases[k]) {
					t.Fatalf("seed %d: case %d of job %d has other Inputs", seed, k, i)
				}
			}
		}
	}
}

// shuffle puts xs in an order r draws, by Fisher and Yates.
func shuffle[T any](r *draw, xs []T) {
	for i := len(xs) - 1; i > 0; i-- {
		j := r.IntN(i + 1)
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// TestABindingWhosePairDidNotLoadIsInNoJob: a binding the run would place,
// naming a pair the load did not give, is left out, so one missing pair does
// not stop the whole run at Place; so is one with a pair path and no pair
// number, which Place would lay out as two empty files and judge. A review
// naming a missing pair, and a binding with no pair path, place nothing and
// keep their cases. A binding of a tool that was not found is in no job either.
func TestABindingWhosePairDidNotLoadIsInNoJob(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.a.1", Bindings: []model.Binding{
		{Tool: "lint", Key: "placed", Rung: 3, Pair: 4, PairPath: "src/a.go"},
		{Tool: "lint", Key: "review", Rung: model.MaxRung, Pair: 4, PairPath: "src/a.go"},
		{Tool: "gone", Key: "other", Rung: 3},
		{Tool: "lint", Key: "numberless", Rung: 3, PairPath: "src/b.go"},
		{Tool: "lint", Key: "pathless", Rung: 3},
	}}}
	keys := func(j proof.Job) []string {
		var out []string
		for _, c := range j.Cases {
			out = append(out, c.Binding.Key)
		}
		return out
	}
	jobs, err := proof.Jobs(nil, rules, nil, []proof.Tool{{Name: "lint", Version: "1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || !slices.Equal(keys(jobs[0]), []string{"review", "pathless"}) {
		t.Fatalf("jobs = %+v, want one lint job holding the review and the pathless binding", jobs)
	}
	// control: the pair loaded, the placed binding is held with it; the
	// numberless one still names no pair, so it stays out
	pair := proof.Pair{Rule: "go.a.1", Number: 4, Digest: "sha256:a4"}
	jobs, err = proof.Jobs(nil, rules, []proof.Pair{pair}, []proof.Tool{{Name: "lint", Version: "1.0.0"}})
	if err != nil || len(jobs) != 1 || !slices.Equal(keys(jobs[0]), []string{"placed", "review", "pathless"}) || jobs[0].Cases[0].Pair.Digest != pair.Digest {
		t.Fatalf("with the pair loaded, jobs = %+v, %v; want placed, review and pathless, the placed one with its pair", jobs, err)
	}
}

// TestAToolVersionGivenTwiceIsRefused: two jobs of one version would make two
// cells of one key; another version of the same tool is not a second one.
func TestAToolVersionGivenTwiceIsRefused(t *testing.T) {
	t.Parallel()
	rules, pairs, tools := jobsTree()
	if _, err := proof.Jobs(nil, rules, pairs, append(tools, proof.Tool{Name: "vet", Version: "0.9.0", Adapter: "2.0.0"})); !errors.Is(err, proof.ErrToolTwice) {
		t.Errorf("a second vet 0.9.0 = %v, want ErrToolTwice", err)
	}
	if _, err := proof.Jobs(nil, rules, pairs, append(tools, proof.Tool{Name: "vet", Version: "0.9.1"})); err != nil {
		t.Errorf("vet 0.9.1 beside 0.9.0 = %v, want none", err)
	}
}
