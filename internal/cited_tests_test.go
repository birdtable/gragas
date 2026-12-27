package internal

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// citedTestProblems is what is wrong with the tests the comments of doc cite by name: a name that neither doc nor
// holder declares as a test, or no name of a test of holder at all, so there is nothing left to hold.
func citedTestProblems(doc, holder string) (out []string) {
	declared := regexp.MustCompile(`(?m)^func (Test\w+)\(t \*testing\.T\)`)
	names := func(source string) (got []string) {
		for _, m := range declared.FindAllStringSubmatch(source, -1) {
			got = append(got, m[1])
		}
		return got
	}
	own, held := names(doc), names(holder)
	cited := regexp.MustCompile(`\bTest[A-Z]\w*`)
	fromHolder := 0
	for line := range strings.SplitSeq(doc, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		for _, name := range cited.FindAllString(line, -1) {
			switch {
			case slices.Contains(held, name):
				fromHolder++
			case !slices.Contains(own, name):
				out = append(out, "a comment cites "+name+", which is no test")
			}
		}
	}
	if fromHolder == 0 {
		out = append(out, "no comment cites a test of the file that holds the rest")
	}
	return out
}

// TestTheTestTheRacePlacementCitesExists holds the name by which race_placement_test.go hands the rest of the job scan
// to a test of long_runs_test.go. Planted failures: the test renamed, and the citation gone. Risk: the test is renamed or
// removed, and the comment still says that something holds what nothing does.
func TestTheTestTheRacePlacementCitesExists(t *testing.T) {
	doc, holder := read(t, "internal/race_placement_test.go"), read(t, "internal/long_runs_test.go")
	if got := citedTestProblems(doc, holder); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	const name = "TestAScanDispatchRunsTheScanAndNothingElseRunsLess"
	for plant, tc := range map[string]struct{ doc, holder, want string }{
		"the test renamed":  {doc, strings.ReplaceAll(holder, "func "+name+"(", "func TestAScanDispatch("), "cites " + name},
		"the citation gone": {strings.ReplaceAll(doc, name, "another test"), holder, "no comment cites"},
	} {
		if got := strings.Join(citedTestProblems(tc.doc, tc.holder), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", plant, got, tc.want)
		}
	}
}
