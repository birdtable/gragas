package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

// testTime is one top-level test that ended, pass or fail: its package's import path, its name and
// the seconds go test gave it.
type testTime struct {
	pkg, test string
	secs      float64
}

// testBudget is a row of kind test in gate/budgets.yaml: the test (its id), its package below the
// module (internal, cmd/gragas) and the seconds it may take.
type testBudget struct {
	id, pkg string
	limit   int
}

// testBudgetRow reads one row of kind test, its fields in this order. A row of kind test that it does
// not read is refused by testBudgets, so a row written another way is never quietly left out.
var testBudgetRow = regexp.MustCompile(`(?m)^  - id: (\S+)\n    kind: test\n    package: (\S+)\n    unit: seconds\n    limit: ([0-9]+)\n`)

// testBudgets are the rows of kind test in data, the text of gate/budgets.yaml. It is an error when a
// row of kind test does not read as id, kind, package, unit: seconds and limit, when a limit is not
// a positive whole number, and when two rows name one test of one package.
func testBudgets(data []byte) ([]testBudget, error) {
	rows := testBudgetRow.FindAllSubmatch(data, -1)
	if want := bytes.Count(data, []byte("\n    kind: test\n")); len(rows) != want {
		return nil, fmt.Errorf("%d rows are of kind test and %d of them read as id, kind, package, unit: seconds and limit, in that order", want, len(rows))
	}
	seen := map[string]bool{}
	out := make([]testBudget, 0, len(rows))
	for _, m := range rows {
		b := testBudget{id: string(m[1]), pkg: string(m[2])}
		n, err := strconv.Atoi(string(m[3]))
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("the limit of %s %s is no positive whole number", b.pkg, b.id)
		}
		b.limit = n
		if seen[b.pkg+" "+b.id] {
			return nil, fmt.Errorf("two rows of kind test are %s %s", b.pkg, b.id)
		}
		seen[b.pkg+" "+b.id] = true
		out = append(out, b)
	}
	return out, nil
}

// testTimes reads the events of go test -json from r and adds each top-level test that ended to
// into, keyed by package and test, keeping the longer of two runs of one test. A line that is not
// an event, such as a build error go test prints as text, is passed over, as jq's fromjson? does.
func testTimes(r io.Reader, into map[string]testTime) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var e struct {
			Action, Package, Test string
			Elapsed               float64
		}
		if json.Unmarshal(line, &e) != nil || e.Test == "" || strings.Contains(e.Test, "/") || (e.Action != "pass" && e.Action != "fail") {
			continue
		}
		k := e.Package + " " + e.Test
		if old, ok := into[k]; !ok || e.Elapsed > old.secs {
			into[k] = testTime{pkg: e.Package, test: e.Test, secs: e.Elapsed}
		}
	}
	return sc.Err()
}

// slowest is the times longest first; a tie is in package, then test order.
func slowest(times map[string]testTime) []testTime {
	out := make([]testTime, 0, len(times))
	for _, t := range times {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b testTime) int {
		if a.secs != b.secs {
			if a.secs > b.secs {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.pkg, b.pkg); c != 0 {
			return c
		}
		return strings.Compare(a.test, b.test)
	})
	return out
}

// shortPkg is an import path of the module below it: "internal", "cmd/gragas", or "." for the
// module itself. A path of another module is as given.
func shortPkg(p string) string {
	if p == module {
		return "."
	}
	return strings.TrimPrefix(p, module+"/")
}

// overBudget is each budgeted test of times that took longer than its limit, one line each in the
// budgets' order. A budgeted test that did not run here (another system's leg, a -short run) is
// no overrun.
func overBudget(times map[string]testTime, budgets []testBudget) []string {
	var out []string
	for _, b := range budgets {
		pkg := module + "/" + b.pkg
		if b.pkg == "." {
			pkg = module
		}
		if t, ok := times[pkg+" "+b.id]; ok && t.secs > float64(b.limit) {
			out = append(out, fmt.Sprintf("%s %s took %.1f s, over its %d s in gate/budgets.yaml", b.pkg, b.id, t.secs, b.limit))
		}
	}
	return out
}

// testTimesSummary is the markdown the job summary is given: the top slowest of all as a table and
// each overrun, said to warn and not to fail.
func testTimesSummary(all []testTime, top int, over []string) string {
	var s strings.Builder
	fmt.Fprintf(&s, "### The %d slowest of %d tests\n\n", min(top, len(all)), len(all))
	if len(all) == 0 {
		s.WriteString("No test ended.\n")
	} else {
		s.WriteString("| seconds | package | test |\n| ---: | --- | --- |\n")
		for _, t := range all[:min(top, len(all))] {
			fmt.Fprintf(&s, "| %.1f | %s | %s |\n", t.secs, shortPkg(t.pkg), t.test)
		}
	}
	for _, o := range over {
		s.WriteString("\nOver its budget (a warning, not a failure): " + o + "\n")
	}
	return s.String()
}

// runTestTimes is the test-times command: it reads the go test -json files named, prints the top
// slowest top-level tests and a ::warning annotation for each test over its row of kind test in
// --budgets, and with --summary adds the same as markdown to that file (the job summary). An
// overrun warns and never fails: hosted runners vary too much for a timing to be red. It is red when
// a file cannot be read or the budgets' rows of kind test cannot.
func runTestTimes(args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("test-times", flag.ContinueOnError)
	fl.SetOutput(stderr)
	budgetsPath := fl.String("budgets", "gate/budgets.yaml", "the budgets file whose rows of kind test are read")
	summary := fl.String("summary", "", "a file to add the markdown to, such as $GITHUB_STEP_SUMMARY")
	top := fl.Int("top", 20, "how many of the slowest tests to print")
	if err := fl.Parse(args); err != nil || fl.NArg() == 0 || *top <= 0 {
		talk.Text(usage)
		return exitUsage
	}
	data, err := os.ReadFile(*budgetsPath)
	if err != nil {
		talk.Text("gragas-dev test-times: " + err.Error() + "\n")
		return exitFailed
	}
	budgets, err := testBudgets(data)
	if err != nil {
		talk.Text("gragas-dev test-times: " + *budgetsPath + ": " + err.Error() + "\n")
		return exitFailed
	}
	times := map[string]testTime{}
	for _, name := range fl.Args() {
		events, err := os.ReadFile(name)
		if err != nil {
			talk.Text("gragas-dev test-times: " + err.Error() + "\n")
			return exitFailed
		}
		if err := testTimes(bytes.NewReader(events), times); err != nil {
			talk.Text("gragas-dev test-times: " + name + ": " + err.Error() + "\n")
			return exitFailed
		}
	}
	all := slowest(times)
	over := overBudget(times, budgets)
	var out strings.Builder
	fmt.Fprintf(&out, "the %d slowest of %d tests:\n", min(*top, len(all)), len(all))
	for _, t := range all[:min(*top, len(all))] {
		fmt.Fprintf(&out, "%8.1f s  %s %s\n", t.secs, shortPkg(t.pkg), t.test)
	}
	for _, o := range over {
		out.WriteString("::warning title=over its test budget::" + o + "\n")
	}
	(&say.Speaker{W: stdout}).Text(out.String())
	if *summary != "" {
		f, err := os.OpenFile(*summary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			_, err = io.WriteString(f, testTimesSummary(all, *top, over))
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			talk.Text("gragas-dev test-times: " + err.Error() + "\n")
			return exitFailed
		}
	}
	talk.Text(fmt.Sprintf("%s%d tests timed, %d over a budget of %d (warned, not failed)\n", reportMark, len(all), len(over), len(budgets)))
	return exitDone
}
