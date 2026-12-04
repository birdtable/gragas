package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// testEvent is one line of go test -json: a top-level or sub test that ended with action after secs.
func testEvent(pkg, test, action string, secs float64) string {
	return fmt.Sprintf(`{"Action":%q,"Package":%q,"Test":%q,"Elapsed":%g}`+"\n", action, module+"/"+pkg, test, secs)
}

// testRow is a row of kind test of gate/budgets.yaml, written as the file writes it.
func testRow(id, pkg string, limit int) string {
	return fmt.Sprintf("  - id: %s\n    kind: test\n    package: %s\n    unit: seconds\n    limit: %d\n", id, pkg, limit)
}

// TestTestTimesPrintsTheSlowestAndWarnsOverABudget: the slowest top-level tests come longest first,
// subtests, skips and lines that are no event are passed over, a test run in two files counts its
// longer run, --top cuts the list, and the summary file gets the same as a table. A test over its
// row of kind test is a ::warning line and a line of the summary, and the run is still green; one
// under its row, and a row whose test did not run, say nothing. Planted failure: the same test
// over its limit, which must warn and not fail. Risk: a hosted runner's slow minute that drops a
// drain head, or a slow test no one sees.
func TestTestTimesPrintsTheSlowestAndWarnsOverABudget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	plain := write("go-test.json", "# a build error go test printed as text\n"+
		testEvent("internal", "TestSlow", "pass", 90)+
		testEvent("internal", "TestSlow/one", "pass", 400)+
		testEvent("cmd/gragas", "TestMiddle", "fail", 30)+
		testEvent("internal/core/api", "TestQuick", "pass", 0.4)+
		testEvent("internal/core/api", "TestSkipped", "skip", 500)+
		`{"Action":"pass","Package":"`+module+`/internal","Elapsed":700}`+"\n")
	mounts := write("go-test-mounts.json", testEvent("cmd/gragas", "TestMiddle", "pass", 45)+testEvent("cmd/gragas", "TestMiddle", "pass", 2))
	rows := "budgets:\n" + testRow("TestSlow", "internal", 100) + testRow("TestMiddle", "cmd/gragas", 60) + testRow("TestGone", "internal", 1)
	for _, c := range []struct {
		name, limit string
		warned      bool
	}{{"under", "100", false}, {"over", "80", true}} {
		budgets := write("budgets-"+c.name+".yaml", strings.Replace(rows, "limit: 100", "limit: "+c.limit, 1))
		summary := write("summary-"+c.name+".md", "earlier lines\n")
		var out, errs bytes.Buffer
		if code := runTestTimes([]string{"--budgets", budgets, "--summary", summary, "--top", "2", plain, mounts}, &out, &errs); code != exitDone {
			t.Fatalf("%s: exit %d, want done; stderr %s", c.name, code, errs.String())
		}
		got := out.String()
		if want := "the 2 slowest of 3 tests:\n    90.0 s  internal TestSlow\n    45.0 s  cmd/gragas TestMiddle\n"; !strings.HasPrefix(got, want) {
			t.Errorf("%s: stdout\n%s\nwant it to begin\n%s", c.name, got, want)
		}
		warn := "::warning title=over its test budget::internal TestSlow took 90.0 s, over its " + c.limit + " s in gate/budgets.yaml\n"
		if strings.Contains(got, warn) != c.warned || strings.Count(got, "::warning") != map[bool]int{false: 0, true: 1}[c.warned] {
			t.Errorf("%s: stdout\n%s\nwant the warning %q: %v, and no other", c.name, got, warn, c.warned)
		}
		if strings.Contains(got, "TestQuick") || strings.Contains(got, "TestSkipped") || strings.Contains(got, "/one") {
			t.Errorf("%s: --top 2 printed a third test, a skip or a subtest:\n%s", c.name, got)
		}
		md, err := os.ReadFile(summary)
		if err != nil {
			t.Fatal(err)
		}
		wantMD := "### The 2 slowest of 3 tests\n\n| seconds | package | test |\n| ---: | --- | --- |\n| 90.0 | internal | TestSlow |\n| 45.0 | cmd/gragas | TestMiddle |\n"
		if c.warned {
			wantMD += "\nOver its budget (a warning, not a failure): internal TestSlow took 90.0 s, over its 80 s in gate/budgets.yaml\n"
		}
		if string(md) != wantMD {
			t.Errorf("%s: the summary is\n%s\nwant\n%s", c.name, md, wantMD)
		}
	}
	var out, errs bytes.Buffer
	if code := runTestTimes([]string{"--budgets", write("b.yaml", rows), filepath.Join(dir, "gone.json")}, &out, &errs); code != exitFailed {
		t.Errorf("a file that is not there: exit %d, want failed", code)
	}
	if code := runTestTimes([]string{"--budgets", write("b.yaml", rows)}, &out, &errs); code != exitUsage {
		t.Errorf("no file named: exit %d, want usage", code)
	}
}

// TestTestBudgetsRefuseARowTheyCannotRead: rows of kind test read in the file's order, and a row of
// kind test written in another order, with a limit that is no positive whole number, or naming a
// test of a package that another row names already, is refused and never left out. Planted failure:
// each of the three. Risk: a budget the file holds that no run reads.
func TestTestBudgetsRefuseARowTheyCannotRead(t *testing.T) {
	t.Parallel()
	good := "budgets:\n  - id: tier-x\n    kind: tier\n    limit: 9\n" + testRow("TestA", "internal", 30) + testRow("TestA", "cmd/gragas", 40)
	b, err := testBudgets([]byte(good))
	if err != nil || len(b) != 2 || b[0] != (testBudget{"TestA", "internal", 30}) || b[1] != (testBudget{"TestA", "cmd/gragas", 40}) {
		t.Errorf("two rows of kind test read as %+v, %v", b, err)
	}
	for name, bad := range map[string]string{
		"out of order": good + "  - id: TestB\n    kind: test\n    unit: seconds\n    package: internal\n    limit: 5\n",
		"a zero limit": good + testRow("TestB", "internal", 0),
		"twice":        good + testRow("TestA", "internal", 50),
	} {
		if _, err := testBudgets([]byte(bad)); err == nil {
			t.Errorf("%s: the row was read with no error", name)
		}
	}
}

// TestEveryTestBudgetNamesATestOfItsPackage: each row of kind test in gate/budgets.yaml names a
// top-level test that a _test.go file of its package declares, and there is at least one row.
// Planted failure: a row naming a test its package does not declare. Risk: a budget left on a test
// that was renamed or moved, which no run then measures.
func TestEveryTestBudgetNamesATestOfItsPackage(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, "gate", "budgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	budgets, err := testBudgets(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) == 0 {
		t.Fatal("gate/budgets.yaml has no row of kind test")
	}
	for _, p := range testBudgetProblems(t, root, budgets) {
		t.Error(p)
	}
	if p := testBudgetProblems(t, root, []testBudget{{"TestNoSuchTestAnywhere", "internal", 10}}); len(p) != 1 {
		t.Errorf("a row naming a test its package does not declare gave %q, want one problem", p)
	}
}

// testBudgetProblems is a line for each budget whose package folder below root declares no
// func <id>(t *testing.T) in a _test.go file.
func testBudgetProblems(t *testing.T, root string, budgets []testBudget) []string {
	t.Helper()
	var out []string
	for _, b := range budgets {
		files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(b.pkg), "*_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		decl := regexp.MustCompile(`(?m)^func ` + regexp.QuoteMeta(b.id) + `\(t \*testing\.T\) \{`)
		found := false
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			found = found || decl.Match(src)
		}
		if !found {
			out = append(out, "gate/budgets.yaml: no _test.go file of "+b.pkg+" declares "+b.id+": take the row out or name the test it became")
		}
	}
	return out
}

// FuzzTestTimes holds testTimes to any input: it never panics, and each time it keeps is a top-level
// test that passed or failed, keyed by its package and name, the longest of its runs.
func FuzzTestTimes(f *testing.F) {
	for _, seed := range []string{
		testEvent("internal", "TestSlow", "pass", 90) + testEvent("internal", "TestSlow", "fail", 12),
		testEvent("internal", "TestSlow/one", "pass", 3) + testEvent("cmd/gragas", "TestSkipped", "skip", 0),
		"# build failed\n{\n" + `{"Action":"pass","Test":"","Elapsed":1}` + "\n",
		`{"Action":"pass","Package":"p","Test":"T","Elapsed":-1}`, `{"Elapsed":"x"}`, "{}", "", "\n\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		into := map[string]testTime{}
		if err := testTimes(bytes.NewReader(data), into); err != nil {
			return
		}
		for k, tt := range into {
			if k != tt.pkg+" "+tt.test || tt.test == "" || strings.Contains(tt.test, "/") {
				t.Fatalf("testTimes(%q) kept %q as %+v: want a top-level test keyed by its package and name", data, k, tt)
			}
		}
	})
}
