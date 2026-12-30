package proof

import (
	"slices"
	"strconv"
	"strings"
)

// changedJudges is the judges of what a run says of its generators, of its changed tests and mutants, and of its
// flaky tests.
func changedJudges() []RecordedJudge {
	return []RecordedJudge{
		{"generator-accepted", []string{"generators", "generator-run"}, judgeGeneratorAccepted},
		{"admission-report", []string{"mutant-run", "admission-report"}, judgeAdmissionReport},
		{"flake-rate", []string{"test-outcome"}, judgeFlakeRate},
	}
}

// judgeGeneratorAccepted holds what each listed generator writes to pass the gate, with a hyphenated name among
// those each is asked for.
func judgeGeneratorAccepted(b *bench) {
	list, listed := b.one("generators")
	names, runs := list.Values.List("names"), b.each("generator-run")
	if listed && len(names) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list is empty", Item: list.Name, Line: list.Line})
	}
	ran, hyphened := map[string]bool{}, map[string]bool{}
	for _, it := range runs {
		generator, name := it.Values.Text("generator"), it.Values.Text("name")
		labels := []RecordLabel{{"generator", generator}, {"name", name}}
		b.ran(!listed || slices.Contains(names, generator), it, labels, "a generator the list does not name")
		b.ran(whole(it, "written") > 0, it, labels, "a generator wrote no file")
		b.finds(whole(it, "exit") != 0, it, labels, "a generator fails", whole(it, "exit"))
		b.finds(whole(it, "gate") != 0, it, labels, "the gate does not accept what a generator wrote", whole(it, "gate"))
		ran[generator] = true
		hyphened[generator] = hyphened[generator] || strings.Contains(name, "-")
	}
	for _, generator := range names {
		switch {
		case !ran[generator]:
			b.missing("generator-run", labelled("generator", generator), "")
		case !hyphened[generator]:
			b.missing("generator-run", labelled("generator", generator), "with a hyphen in its name")
		}
	}
	b.judged(runs)
}

// judgeAdmissionReport holds the run's report to list each changed test of a commit marked refactor or move, and
// each surviving mutant on a changed line. Neither is a fault of itself.
func judgeAdmissionReport(b *bench) {
	mutants, mutated := b.one("mutant-run")
	report, reported := b.one("admission-report")
	if mutated {
		made, survivors := whole(mutants, "mutants"), mutants.Values.List("survivors")
		b.ran(made > 0 || whole(mutants, "changed_lines") == 0, mutants, nil, "changed lines and no mutant")
		b.ran(int64(len(survivors)) <= made, mutants, nil, "more survivors than mutants")
		if reported {
			for _, survivor := range beyond(survivors, report.Values.List("survivors")) {
				b.finds(true, mutants, labelled("survivor", survivor), "a surviving mutant is not in the report", 0)
			}
		}
	}
	commits := b.each("refactor-commit")
	for _, it := range commits {
		commit := it.Values.Text("commit")
		for _, test := range it.Values.List("tests") {
			b.finds(reported && !slices.Contains(report.Values.List("tests"), commit+" "+test), it,
				[]RecordLabel{{"commit", commit}, {"test", test}}, "a changed test is not in the report", 0)
		}
	}
	b.judged(commits)
}

// flaked is what the outcomes give of one test: its runs, and the load of each failure on a tree that passed later.
type flaked struct {
	runs  int64
	loads []string
}

// flaky is each outcome that failed and passed later on the same tree.
func flaky(outcomes []RecordItem) []bool {
	passedLater, out := map[[2]string]bool{}, make([]bool, len(outcomes))
	for i, it := range slices.Backward(outcomes) {
		at := [2]string{it.Values.Text("test"), it.Values.Text("tree")}
		if it.Values.Text("result") == "pass" {
			passedLater[at] = true
		} else {
			out[i] = passedLater[at]
		}
	}
	return out
}

// judgeFlakeRate holds the run's report to say, of each test that failed on a tree it later passed, how often it
// ran, how often it so failed, and the load at each such failure.
func judgeFlakeRate(b *bench) {
	outcomes := b.all("test-outcome")
	if len(outcomes) == 0 {
		return
	}
	failedThenPassed := flaky(outcomes)
	var tests []string
	of := map[string]*flaked{}
	for i, it := range outcomes {
		test := it.Values.Text("test")
		if of[test] == nil {
			of[test], tests = &flaked{}, append(tests, test)
		}
		of[test].runs++
		if failedThenPassed[i] {
			of[test].loads = append(of[test].loads, strconv.FormatInt(whole(it, "load"), 10))
		}
	}
	rows := map[string]bool{}
	for _, it := range b.each("flake-row") {
		test := it.Values.Text("test")
		rows[test] = true
		got := of[test]
		if got == nil {
			b.ran(false, it, labelled("test", test), "a row of a test that did not run")
			continue
		}
		same := whole(it, "runs") == got.runs && whole(it, "flakes") == int64(len(got.loads)) &&
			slices.Equal(it.Values.List("loads"), got.loads)
		b.finds(!same, it, labelled("test", test), "the report's row is not what the outcomes give", 0)
	}
	for _, test := range tests {
		if n := len(of[test].loads); n > 0 && !rows[test] {
			b.say(RecordPart{
				Answer: RecordFinding, Why: "a flaky test is not in the report", Item: "test-outcome", Count: int64(n),
				Labels: labelled("test", test),
			})
		}
	}
	b.judged(outcomes)
}
