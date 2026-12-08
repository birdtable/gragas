package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestEveryTestOfTheTreeRunsInExactlyOneShard reads gate/test-shards.txt and every _test.go of
// the tree, and holds that each top-level test runs in exactly one shard of the ubuntu leg and
// in exactly one of the Windows leg, that every listed test is in the tree, and that no test of
// the mount namespace's rerun is in internal-a. Risk: a test a split leg never runs, or runs
// twice, or a list that names a test renamed away, so its shard runs less than it says.
func TestEveryTestOfTheTreeRunsInExactlyOneShard(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(shardList)))
	if err != nil {
		t.Fatal(err)
	}
	l, err := parseShards(string(data))
	if err != nil {
		t.Fatalf("%s: %v", shardList, err)
	}
	tests, err := treeTests(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range shardProblems(tests, l) {
		t.Error(p)
	}
	for _, d := range []string{shardInternal, shardJourneys, "cmd/gragas-dev"} {
		if len(tests[d]) == 0 {
			t.Errorf("the walk found no test in %s, which has many: it reads too little", d)
		}
	}
	if !slices.Contains(tests["cmd/gragas-dev"], "TestEveryTestOfTheTreeRunsInExactlyOneShard") {
		t.Errorf("the walk did not find this test")
	}
}

// TestTheShardsRunEachTestOnceAndNameWhatFallsOut plants a tree and a list. Every test runs in
// exactly one shard, a new test of the root internal in internal-b and a new journey in journeys.
// Planted failures, each named: a listed test the tree lacks; a journeys job that does not skip
// the crash and journeys-b lists, so those journeys run twice; a DiskIs test listed in internal-a; and a base
// that keeps the root internal, so its tests run twice. Risk: a test
// the ubuntu leg drops with every job green.
func TestTheShardsRunEachTestOnceAndNameWhatFallsOut(t *testing.T) {
	t.Parallel()
	file := func(pkg string, names ...string) *fstest.MapFile {
		var b strings.Builder
		b.WriteString("package " + pkg + "\n\nimport \"testing\"\n\n")
		for _, n := range names {
			switch {
			case strings.HasPrefix(n, "Example"):
				b.WriteString("func " + n + "() {}\n")
			case strings.HasPrefix(n, "Fuzz"):
				b.WriteString("func " + n + "(f *testing.F) {}\n")
			default:
				b.WriteString("func " + n + "(t *testing.T) {}\n")
			}
		}
		return &fstest.MapFile{Data: []byte(b.String())}
	}
	tree := fstest.MapFS{
		"go.mod":                          {Data: []byte("module example.com/m\n")},
		"internal/a_test.go":              file("internal", "TestSlow", "TestNew", "TestTheDiskIsBound", "FuzzRead", "ExampleRead"),
		"internal/journeys/crash_test.go": file("journeys", "TestCrash", "TestQuick", "TestHeavy"),
		"cmd/x/x_test.go":                 file("main", "TestFlags"),
		"internal/testdata/t_test.go":     file("t", "TestPlanted"),
		"tools/go.mod":                    {Data: []byte("module example.com/tools\n")},
		"tools/t_test.go":                 file("tools", "TestOther"),
		"explorer/node_modules/n_test.go": file("n", "TestModule"),
	}
	tests, err := treeTests(tree)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"internal":          {"TestSlow", "TestNew", "TestTheDiskIsBound", "FuzzRead", "ExampleRead"},
		"internal/journeys": {"TestCrash", "TestQuick", "TestHeavy"},
		"cmd/x":             {"TestFlags"},
	}
	if len(tests) != len(want) {
		t.Fatalf("the walk read %v, want %v", tests, want)
	}
	for d, names := range want {
		if !slices.Equal(tests[d], names) {
			t.Errorf("%s: the walk read %v, want %v", d, tests[d], names)
		}
	}
	l, err := parseShards("internal/journeys TestCrash\ninternal/journeys TestHeavy journeys-b # 30s\ninternal TestSlow # 100s\ninternal FuzzRead\n")
	if err != nil {
		t.Fatal(err)
	}
	if p := shardProblems(tests, l); len(p) != 0 {
		t.Errorf("a list that runs each test once: %v", p)
	}
	in := func(part, dir, name string) bool {
		s, err := l.of(part)
		if err != nil {
			t.Fatal(err)
		}
		return s.runs(dir, name)
	}
	for _, c := range []struct{ part, dir, name string }{
		{shardInternalB, "internal", "TestNew"},
		{shardInternalB, "internal", "TestTheDiskIsBound"},
		{shardInternalB, "internal", "ExampleRead"},
		{shardInternalA, "internal", "FuzzRead"},
		{shardJourneyJobs, "internal/journeys", "TestQuick"},
		{shardCrash, "internal/journeys", "TestCrash"},
		{shardJourneysB, "internal/journeys", "TestHeavy"},
		{shardBase, "cmd/x", "TestFlags"},
		{shardRest, "internal", "TestNew"},
		{shardRest, "internal", "TestSlow"},
		{shardRest, "internal/journeys", "TestQuick"},
		{shardRest, "internal/journeys", "TestHeavy"},
		{shardRest, "cmd/x", "TestFlags"},
	} {
		if !in(c.part, c.dir, c.name) {
			t.Errorf("%s %s does not run in %s", c.dir, c.name, c.part)
		}
	}
	if in(shardJourneyJobs, "internal/journeys", "TestHeavy") || in(shardJourneyJobs, "internal/journeys", "TestCrash") {
		t.Errorf("the journeys job runs a journey the crash or journeys-b job runs")
	}
	if in(shardRest, "internal/journeys", "TestCrash") {
		t.Errorf("rest runs the crash journey its Windows job beside it runs")
	}

	for _, c := range []struct {
		name  string
		tests map[string][]string
		list  shardTests
		want  string
	}{
		{"a listed test the tree lacks", tests, shardTests{crash: []string{"TestCrash", "TestGone"}, journeysB: l.journeysB, internalA: l.internalA}, "internal/journeys TestGone is listed but the tree has no such test"},
		{"a DiskIs test in internal-a", tests, shardTests{crash: l.crash, journeysB: l.journeysB, internalA: []string{"TestSlow", "TestTheDiskIsBound"}}, "internal TestTheDiskIsBound mounts a disk"},
	} {
		if got := strings.Join(shardProblems(c.tests, c.list), "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: problems %q, want one with %q", c.name, got, c.want)
		}
	}
	// A journeys job that skips nothing runs the crash and journeys-b journeys twice.
	jobs, err := l.of(shardJourneyJobs)
	if err != nil {
		t.Fatal(err)
	}
	jobs.skip = ""
	if c, _ := l.of(shardCrash); !jobs.runs("internal/journeys", "TestCrash") || !c.runs("internal/journeys", "TestCrash") {
		t.Errorf("the plant of a journeys job that skips nothing does not run TestCrash twice")
	}
	if c, _ := l.of(shardJourneysB); !jobs.runs("internal/journeys", "TestHeavy") || !c.runs("internal/journeys", "TestHeavy") {
		t.Errorf("the plant of a journeys job that skips nothing does not run TestHeavy twice")
	}
	// A base that keeps the root internal runs its tests twice.
	base, err := l.of(shardBase)
	if err != nil {
		t.Fatal(err)
	}
	base.not = nil
	b, err := l.of(shardInternalB)
	if err != nil {
		t.Fatal(err)
	}
	if !base.runs("internal", "TestNew") || !b.runs("internal", "TestNew") {
		t.Errorf("the plant of a base that keeps the root internal does not run TestNew twice")
	}
	// A Windows rest that keeps the crash journeys runs them twice, and the check names it.
	rest, err := l.of(shardRest)
	if err != nil {
		t.Fatal(err)
	}
	crash, err := l.of(shardCrash)
	if err != nil {
		t.Fatal(err)
	}
	rest.skip = ""
	if got := strings.Join(placementProblems(tests, windowsParts(), []shardSelection{rest, crash}), "\n"); !strings.Contains(got, "internal/journeys TestCrash runs in 2 shards, not one: [rest crash]") {
		t.Errorf("a rest that keeps the crash journeys: problems %q", got)
	}
}

// TestAGoTestFuncIsWhatGoTestRuns: the names and signatures go test runs at the top level, and
// what it does not: TestMain, a lower-case tail, a method, a helper with two parameters, a
// result. Risk: a helper counted as a test the shards must place, or a test the walk misses.
func TestAGoTestFuncIsWhatGoTestRuns(t *testing.T) {
	t.Parallel()
	src := `package p

import "testing"

func Test(t *testing.T)            {}
func TestA(t *testing.T)           {}
func Test_b(t *testing.T)          {}
func Testable(t *testing.T)        {}
func TestMain(m *testing.M)        {}
func TestTwo(t *testing.T, n int)  {}
func TestBack(t *testing.T) error  { return nil }
func (s) TestOn(t *testing.T)      {}
func ` + "FuzzX" + `(f *testing.F)           {}
func ExampleY()                    {}
func ExampleZ(t *testing.T)        {}
func helper(t *testing.T)          {}
`
	tests, err := treeTests(fstest.MapFS{"p/p_test.go": {Data: []byte(src)}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Test", "TestA", "Test_b", "FuzzX", "ExampleY"}; !slices.Equal(tests["p"], want) {
		t.Errorf("tests %v, want %v", tests["p"], want)
	}
}

// TestTheShardListRefusesWhatItCannotPlace: each line the list refuses, with its line number.
// Risk: a typo that drops a test from internal-a into internal-b unseen, or a list that names
// no test of a package, whose -run then runs nothing.
func TestTheShardListRefusesWhatItCannotPlace(t *testing.T) {
	t.Parallel()
	ok := "internal/journeys TestCrash\ninternal/journeys TestHeavy journeys-b\ninternal TestSlow\n"
	for _, c := range []struct{ name, list, want string }{
		{"four fields", ok + "internal TestA TestB TestC\n", "line 4: \"internal TestA TestB TestC\" is not a folder and a test's name"},
		{"a word that is not journeys-b", ok + "internal/journeys TestA crash\n", "line 4: \"crash\" after a test's name is not journeys-b"},
		{"journeys-b on a test of internal", ok + "internal TestA journeys-b\n", "line 4: \"journeys-b\" after a test's name is not journeys-b, or it follows a test of internal"},
		{"another package", ok + "internal/repo TestA\n", "line 4: internal/repo is not a folder the list splits"},
		{"a name go test does not run", ok + "internal helper\n", "line 4: helper is not a name go test runs"},
		{"a name with a pattern in it", ok + "internal Test.*\n", "line 4: Test.* is not a name go test runs"},
		{"twice", ok + "\n# a comment\ninternal TestSlow # again\n", "line 6: internal TestSlow is listed twice"},
		{"no crash journey", "internal/journeys TestHeavy journeys-b\ninternal TestSlow\n", "names 0 crash journeys"},
		{"no journeys-b journey", "internal/journeys TestCrash\ninternal TestSlow\n", "and 0 journeys-b journeys"},
		{"no test of internal", "internal/journeys TestCrash\ninternal/journeys TestHeavy journeys-b\n", "and 0 tests of internal"},
	} {
		if _, err := parseShards(c.list); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	if _, err := parseShards(ok); err != nil {
		t.Errorf("a good list: %v", err)
	}
}

// TestAShardsArgumentsAreFlagsThenPackages: each shard's go test arguments. base names every
// package but the root internal and the journeys, which journeys runs less the crash ones; rest,
// Windows' base job, names every package and skips the crash journeys; all is ./... alone, as each
// macOS leg runs it. Risk: a shard handed a pattern go test reads as a package, or a base that runs
// the root internal beside its two shards.
func TestAShardsArgumentsAreFlagsThenPackages(t *testing.T) {
	t.Parallel()
	l := shardTests{crash: []string{"TestC1", "TestC2"}, journeysB: []string{"TestB"}, internalA: []string{"TestA"}}
	dirs := []string{".", "cmd/x", "cmd/gragas-dev", "cmd/gragas-new", "internal", "internal/journeys"}
	for _, c := range []struct {
		part string
		want []string
	}{
		{shardAll, []string{"./..."}},
		{shardLightA, []string{"./.", "./cmd/x", "./cmd/gragas-dev", "./internal"}},
		{shardLightB, []string{"./internal/journeys", "./cmd/gragas-new", "./internal/repo/tools"}},
		{shardBase, []string{"./.", "./cmd/x", "./cmd/gragas-dev", "./cmd/gragas-new"}},
		{shardCrash, []string{"-run", "^(TestC1|TestC2)$", "./internal/journeys"}},
		{shardJourneyJobs, []string{"-skip", "^(TestC1|TestC2|TestB)$", "./internal/journeys"}},
		{shardJourneysB, []string{"-run", "^(TestB)$", "./internal/journeys"}},
		{shardInternalA, []string{"-run", "^(TestA)$", "./internal"}},
		{shardInternalB, []string{"-skip", "^(TestA)$", "./internal"}},
		{shardRest, []string{"-skip", "^(TestC1|TestC2)$", "./..."}},
	} {
		s, err := l.of(c.part)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.args(dirs); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.part, got, c.want)
		}
	}
	if _, err := l.of("internal-c"); err == nil || !strings.Contains(err.Error(), `"internal-c" is not a shard`) {
		t.Errorf("an unknown shard: %v", err)
	}
}

// TestTestShardOverTheTreePrintsItsArguments runs the command over this tree, as CI does, for
// each shard: arguments one a line, and on stderr how many tests the shard runs, which for the
// shards add up to the tree's, for the ubuntu leg's six that run a plain go test and for Windows' two. Risk: CI's go test handed no package, or a count that hides
// a shard running nothing.
func TestTestShardOverTheTreePrintsItsArguments(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	counts := map[string]int{}
	for _, part := range slices.Concat(shardParts(), lightParts(), []string{shardRest, shardAll}) {
		var out, errs bytes.Buffer
		if code := runTestShard(t.Context(), configtest.Inherited(), []string{"-C", root, part}, &out, &errs); code != exitDone {
			t.Fatalf("test-shard %s over the tree: exit %d\n%s", part, code, errs.String())
		}
		args := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		if len(args) == 0 || !strings.HasPrefix(args[len(args)-1], "./") {
			t.Errorf("%s: the last argument is no package: %q", part, args)
		}
		if part == shardBase && (slices.Contains(args, "./internal") || slices.Contains(args, "./internal/journeys")) {
			t.Errorf("base: the root internal or the journeys kept: %q", args)
		}
		rest, n := counted(t, errs.String(), "tests")
		if n <= 0 || !strings.HasPrefix(rest, reportMark+"shard "+part+" runs") {
			t.Errorf("%s runs no test, or says not which shard:\n%s", part, errs.String())
		}
		counts[part] = n
	}
	for _, parts := range [][]string{shardParts(), lightParts(), windowsParts()} {
		sum := 0
		for _, part := range parts {
			sum += counts[part]
		}
		if sum != counts[shardAll] {
			t.Errorf("the shards %q run %d tests and all runs %d: %v", parts, sum, counts[shardAll], counts)
		}
	}
}
