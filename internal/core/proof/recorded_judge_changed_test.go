package proof_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func generatorList(names string) string { return `{"item":"generators","names":[` + names + `]}` }

func generatorRun(generator, name string, written, exit, gate int) string {
	return fmt.Sprintf(`{"item":"generator-run","generator":%q,"name":%q,"written":%d,"exit":%d,"gate":%d}`,
		generator, name, written, exit, gate)
}

func refactorCommit(tests string) string {
	return `{"item":"refactor-commit","commit":"c1","marked":"move","tests":[` + tests + `]}`
}

func mutantRun(lines, mutants int, survivors string) string {
	return fmt.Sprintf(`{"item":"mutant-run","changed_lines":%d,"mutants":%d,"survivors":[%s]}`, lines, mutants, survivors)
}

func admissionReport(tests, survivors string) string {
	return `{"item":"admission-report","tests":[` + tests + `],"survivors":[` + survivors + `]}`
}

func testOutcome(test, tree, result string, load int) string {
	return fmt.Sprintf(`{"item":"test-outcome","test":%q,"tree":%q,"result":%q,"load":%d}`, test, tree, result, load)
}

func flakeRow(test string, runs, flakes int, loads string) string {
	return fmt.Sprintf(`{"item":"flake-row","test":%q,"runs":%d,"flakes":%d,"loads":[%s]}`, test, runs, flakes, loads)
}

// goodChanged is one good side of each judge of a change. A test that fails on a tree and never passes on it is no
// flake, nor is one that fails after it passed.
func goodChanged() []side {
	return []side{
		{judge: "generator-accepted", good: []string{generatorList(`"page"`), generatorRun("page", "my-page", 3, 0, 0)}},
		{judge: "admission-report", good: []string{
			refactorCommit(`"a_test.go"`), mutantRun(4, 2, `"a.go:3"`), admissionReport(`"c1 a_test.go"`, `"a.go:3"`),
		}},
		{judge: "flake-rate", good: []string{
			testOutcome("a", "t1", "fail", 250), testOutcome("a", "t1", "pass", 90), testOutcome("a", "t2", "fail", 10),
			testOutcome("b", "t1", "pass", 10), testOutcome("b", "t1", "fail", 10), flakeRow("a", 3, 1, `"250"`),
		}},
	}
}

// TestAJudgeOfAChangeIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a generator whose output the gate refuses, or a report that leaves out a weak test, passes.
func TestAJudgeOfAChangeIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const (
		fine, finding = proof.RecordNothingFound, proof.RecordFinding
		unchecked     = proof.RecordNotChecked
		refused       = proof.RecordRefused
		gone          = "a needed item is missing"
	)
	set := func(at int, line string) func([]string) []string {
		return func(good []string) []string { good[at] = line; return good }
	}
	add := func(line string) func([]string) []string {
		return func(good []string) []string { return append(good, line) }
	}
	drop := func(at int) func([]string) []string {
		return func(good []string) []string { return slices.Delete(good, at, at+1) }
	}
	only := func(with ...string) func([]string) []string { return func([]string) []string { return with } }
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"generator fails": {"generator-accepted", set(1, generatorRun("page", "my-page", 3, 1, 0)), finding, "a generator fails"},
		"gate refuses":    {"generator-accepted", set(1, generatorRun("page", "my-page", 3, 0, 1)), finding, "does not accept"},
		"nothing written": {"generator-accepted", set(1, generatorRun("page", "my-page", 0, 0, 0)), refused, "wrote no file"},
		"not listed":      {"generator-accepted", add(generatorRun("cmd", "a-b", 1, 0, 0)), refused, "does not name"},
		"never run":       {"generator-accepted", set(0, generatorList(`"page","cmd"`)), unchecked, gone},
		"no hyphen":       {"generator-accepted", set(1, generatorRun("page", "home", 3, 0, 0)), unchecked, "with a hyphen"},
		"no generator":    {"generator-accepted", only(generatorList("")), unchecked, "the list is empty"},

		"test unlisted":     {"admission-report", set(2, admissionReport("", `"a.go:3"`)), finding, "changed test"},
		"other commit":      {"admission-report", set(2, admissionReport(`"c2 a_test.go"`, `"a.go:3"`)), finding, "changed test"},
		"survivor unlisted": {"admission-report", set(2, admissionReport(`"c1 a_test.go"`, "")), finding, "surviving mutant"},
		"no mutant":         {"admission-report", set(1, mutantRun(4, 0, "")), refused, "no mutant"},
		"survivors over":    {"admission-report", set(1, mutantRun(4, 0, `"a.go:3"`)), refused, "more survivors"},
		"nothing to mutate": {"admission-report", set(1, mutantRun(0, 0, "")), fine, ""},
		"no marked commit":  {"admission-report", drop(0), fine, ""},

		"row left out":  {"flake-rate", drop(5), finding, "not in the report"},
		"wrong runs":    {"flake-rate", set(5, flakeRow("a", 2, 1, `"250"`)), finding, "not what the outcomes give"},
		"wrong flakes":  {"flake-rate", set(5, flakeRow("a", 3, 2, `"250"`)), finding, "not what the outcomes give"},
		"wrong load":    {"flake-rate", set(5, flakeRow("a", 3, 1, `"90"`)), finding, "not what the outcomes give"},
		"row of no run": {"flake-rate", add(flakeRow("z", 1, 0, "")), refused, "did not run"},
		"no flake":      {"flake-rate", only(testOutcome("a", "t1", "pass", 1)), fine, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodChanged()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			v := judge(t, j, "test", "pass", c.with(j.good))
			if v.Answer != c.answer || c.answer != fine && !said(v, c.answer, c.why) {
				t.Errorf("%s: got %+v", name, v)
			}
		})
	}
}
