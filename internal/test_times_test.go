package internal

import (
	"encoding/json"
	"go/ast"
	"slices"
	"strings"
	"testing"
)

// preparedTimesProblems is what is wrong with how gate/ci-prepare.sh gives go-lib's changes job the test times: inside
// that job's block, before it leaves, gate/test-times.json and gate/test-times-each.json are each copied to the file
// split reads.
func preparedTimesProblems(script string) []string {
	const from = `if [ "${GITHUB_JOB:-}" = changes ]; then`
	_, block, found := strings.Cut(script, from)
	block, _, left := strings.Cut(block, "exit 0")
	var problems []string
	for file, line := range preparedTimesCopies() {
		if !found || !left || !strings.Contains(block, line) {
			problems = append(problems, "the changes job does not get the times of "+file)
		}
	}
	return problems
}

// preparedTimesCopies is each file of times and the line that hands it to split.
func preparedTimesCopies() map[string]string {
	return map[string]string{
		"gate/test-times.json":      `cp gate/test-times.json "$RUNNER_TEMP/go-lib-times/times.json"`,
		"gate/test-times-each.json": `cp gate/test-times-each.json "$RUNNER_TEMP/go-lib-test-times/tests.json"`,
	}
}

// TestTheSplitHasTestTimesWithNoCache: the unit jobs are cut by package time, and a package with no time weighs its
// size, which leaves internal/journeys and cmd/gragas whole in one job each. Plants: the copy dropped, and the copy
// after the changes job has left.
func TestTheSplitHasTestTimesWithNoCache(t *testing.T) {
	t.Parallel()
	var times map[string]map[string]float64
	if err := json.Unmarshal([]byte(read(t, "gate/test-times.json")), &times); err != nil {
		t.Fatalf("gate/test-times.json is not an object of runner to folder to seconds: %v", err)
	}
	for _, pkg := range []string{"./internal/journeys", "./cmd/gragas"} {
		if times["ubuntu-latest"][pkg] <= 0 {
			t.Errorf("gate/test-times.json holds no time of %s on ubuntu-latest", pkg)
		}
	}
	prepare := read(t, "gate/ci-prepare.sh")
	for _, p := range preparedTimesProblems(prepare) {
		t.Errorf("gate/ci-prepare.sh: %s", p)
	}
	for file, cp := range preparedTimesCopies() {
		for _, planted := range []string{
			strings.Replace(prepare, cp, "true", 1),
			strings.Replace(prepare, cp, "true", 1) + "\n" + cp + "\n",
		} {
			if len(preparedTimesProblems(planted)) == 0 {
				t.Errorf("a plant with no copy of %s in the changes job is judged sound: the test reads nothing", file)
			}
		}
	}
}

// parallelSubtests are the tests of files, the test files of one folder, that start a parallel subtest, themselves or
// through a function of those files.
func parallelSubtests(files []source) []string {
	funcs := map[string]*ast.FuncDecl{}
	for _, f := range files {
		for _, d := range f.file.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil {
				funcs[fn.Name.Name] = fn
			}
		}
	}
	parallel, starts := map[string]bool{}, map[string]bool{}
	for changed := true; changed; {
		changed = false
		for name, fn := range funcs {
			if !parallel[name] && !strings.HasPrefix(name, "Test") && callsParallel(fn.Body, parallel) {
				parallel[name], changed = true, true
			}
			if !starts[name] && startsParallel(fn.Body, funcs, parallel, starts) {
				starts[name], changed = true, true
			}
		}
	}
	var out []string
	for name := range starts {
		if strings.HasPrefix(name, "Test") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// calledName is the name a call calls: a function's, or a method's without what it is called on.
func calledName(c *ast.CallExpr) (name string, method bool) {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name, false
	case *ast.SelectorExpr:
		return f.Sel.Name, true
	}
	return "", false
}

// callsParallel is whether n calls Parallel, or a function of parallel.
func callsParallel(n ast.Node, parallel map[string]bool) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			name, method := calledName(c)
			found = found || (method && name == "Parallel") || (!method && parallel[name])
		}
		return !found
	})
	return found
}

// startsParallel is whether n runs a subtest that is parallel, or calls a function of starts.
func startsParallel(n ast.Node, funcs map[string]*ast.FuncDecl, parallel, starts map[string]bool) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		name, method := calledName(c)
		if !method {
			found = found || starts[name]
			return !found
		}
		if name != "Run" || len(c.Args) != 2 {
			return !found
		}
		var body ast.Node = c.Args[1]
		if id, ok := c.Args[1].(*ast.Ident); ok && funcs[id.Name] != nil {
			body = funcs[id.Name].Body
		}
		found = found || callsParallel(body, parallel)
		return !found
	})
	return found
}

// unweighed are the tests of names that weights holds no time of.
func unweighed(names []string, weights map[string]float64) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return weights[n] > 0 })
}

// TestEveryTestWithParallelSubtestsHasAWeight: Go's time of a test leaves out its parallel subtests, so split deals
// such a test as if it were free unless gate/test-times-each.json holds a time of it, measured or reckoned. Asked of
// the folders split cuts into shares, each longer than one unit job. Plants: a parallel subtest, one through a helper
// and a sequential one.
func TestEveryTestWithParallelSubtestsHasAWeight(t *testing.T) {
	t.Parallel()
	var each map[string]map[string]struct {
		Tests map[string]float64 `json:"tests"`
	}
	if err := json.Unmarshal([]byte(read(t, "gate/test-times-each.json")), &each); err != nil {
		t.Fatalf("gate/test-times-each.json is not an object of runner to folder to tests: %v", err)
	}
	_, w := tree(t)
	all := sources(t, w)
	for _, folder := range []string{"cmd/gragas", "internal", "internal/journeys"} {
		found := parallelSubtests(slices.DeleteFunc(slices.Clone(all), func(s source) bool { return !s.test || s.pkg != folder }))
		if len(found) == 0 {
			t.Errorf("no test of %s is seen to start a parallel subtest: the test reads nothing", folder)
		}
		for _, name := range unweighed(found, each["ubuntu-latest"]["./"+folder].Tests) {
			t.Errorf("gate/test-times-each.json holds no time of %s of ./%s, whose parallel subtests Go's time of it leaves out: "+
				"add one, its own seconds and theirs", name, folder)
		}
	}
	planted := parallelSubtests([]source{parse(t, "internal", "planted_test.go", `package internal
func each(t *testing.T) { t.Run("a", func(t *testing.T) { t.Parallel() }) }
func held(t *testing.T) { t.Parallel() }
func TestDirect(t *testing.T) { t.Run("a", func(t *testing.T) { t.Parallel() }) }
func TestThroughAHelper(t *testing.T) { each(t) }
func TestByName(t *testing.T) { t.Run("a", held) }
func TestSequential(t *testing.T) { t.Parallel(); t.Run("a", func(t *testing.T) {}) }
`)})
	want := []string{"TestByName", "TestDirect", "TestThroughAHelper"}
	if got := unweighed(planted, map[string]float64{"TestSequential": 1}); !slices.Equal(got, want) {
		t.Errorf("the planted tests with no time are %v, want %v", got, want)
	}
}
