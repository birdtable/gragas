package proof_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func linkedRun(linked bool, tests, exit int) string {
	return fmt.Sprintf(`{"item":"linked-run","linked":%t,"tests":%d,"exit":%d}`, linked, tests, exit)
}

func timeLimits(limits string) string {
	return fmt.Sprintf(`{"item":"time-limits","limits":[%s]}`, limits)
}

func timeLimit(limit, kind, of string, value int, verdict string) string {
	return fmt.Sprintf(`{"item":"time-limit","limit":%q,"kind":%q,"of":%q,"value":%d,"verdict":%q}`,
		limit, kind, of, value, verdict)
}

func timedRun(side string, ms int, machine, window string) string {
	return fmt.Sprintf(`{"item":"timed-run","limit":"suite","side":%q,"ms":%d,"machine":%q,"window":%q}`,
		side, ms, machine, window)
}

func sizedTests(tests int) string {
	return fmt.Sprintf(`{"item":"sized-tests","tests":%d,"tracer":"strace"}`, tests)
}

func sizedTest(test, class string, network, disk, clock int) string {
	return fmt.Sprintf(`{"item":"sized-test","test":%q,"class":%q,"network":%d,"disk":%d,"clock":%d}`,
		test, class, network, disk, clock)
}

func sizePlant(network, disk, clock int) string {
	return fmt.Sprintf(`{"item":"size-plant","network":%d,"disk":%d,"clock":%d}`, network, disk, clock)
}

// timedRuns is one limit on the head's increase, with the runs of the base and then of the head.
func timedRuns(kind string, value int, verdict string) []string {
	out := []string{timeLimits(`"suite"`), timeLimit("suite", kind, "increase", value, verdict)}
	for _, ms := range []int{1000, 900, 5000} {
		out = append(out, timedRun("base", ms, "m1", "w1"))
	}
	for _, ms := range []int{1100, 9000, 1050} {
		out = append(out, timedRun("head", ms, "m1", "w1"))
	}
	return out
}

func goodMeasured() []side {
	return []side{
		{judge: "linked-temp", good: []string{linkedRun(true, 4, 0)}},
		// The medians are 1000 and 1100, so an increase of 10 percent is at the limit.
		{judge: "median-limit", good: timedRuns("percent", 10, "within")},
		{judge: "test-size", good: []string{
			sizedTests(2), sizedTest("a", "small", 0, 0, 0), sizedTest("b", "large", 1, 1, 1), sizePlant(1, 1, 1),
		}},
	}
}

func TestMeasuredRecords(t *testing.T) {
	t.Parallel()
	const fine, unchecked, refused = proof.RecordNothingFound, proof.RecordNotChecked, proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	drop := func(from, to int) func([]string) []string {
		return func(l []string) []string { return slices.Delete(l, from, to) }
	}
	add := func(with ...string) func([]string) []string {
		return func(l []string) []string { return append(l, with...) }
	}
	limit := func(kind, of string, value int, verdict string) func([]string) []string {
		return set(1, timeLimit("suite", kind, of, value, verdict))
	}
	// With a fourth run a side the medians are 1100 and 1600, each the mean of the middle two.
	fourth := []string{timedRun("base", 1200, "m1", "w1"), timedRun("head", 2100, "m1", "w1")}
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"the suite fails":        {"linked-temp", set(0, linkedRun(true, 4, 1)), finding, "fails behind a linked"},
		"no link":                {"linked-temp", set(0, linkedRun(false, 4, 0)), refused, "not reached through a link"},
		"no test ran":            {"linked-temp", set(0, linkedRun(true, 0, 0)), refused, "ran no test"},
		"nothing run":            {"linked-temp", set(0, filler), unchecked, "a needed item is missing"},
		"over, and said within":  {"median-limit", limit("percent", "increase", 9, "within"), finding, "does not follow"},
		"over, and said over":    {"median-limit", limit("percent", "increase", 9, "over"), fine, ""},
		"within, and said over":  {"median-limit", limit("percent", "increase", 10, "over"), finding, "does not follow"},
		"the head as a percent":  {"median-limit", limit("percent", "head", 110, "within"), fine, ""},
		"an increase in seconds": {"median-limit", limit("seconds", "increase", 99, "over"), fine, ""},
		"a head in seconds":      {"median-limit", limit("seconds", "head", 1100, "within"), fine, ""},
		"four runs a side, at the limit": {"median-limit", func(l []string) []string {
			return add(fourth...)(limit("seconds", "increase", 500, "within")(l))
		}, fine, ""},
		"four runs a side, over it": {"median-limit", func(l []string) []string {
			return add(fourth...)(limit("seconds", "increase", 499, "over")(l))
		}, fine, ""},
		"two runs of the base":      {"median-limit", drop(2, 3), finding, "under 3 runs"},
		"two runs of the head":      {"median-limit", drop(5, 6), finding, "under 3 runs"},
		"two machines":              {"median-limit", set(2, timedRun("base", 1000, "m2", "w1")), finding, "two of: machine"},
		"two windows":               {"median-limit", set(7, timedRun("head", 1050, "m1", "w2")), finding, "two of: window"},
		"a run of no time":          {"median-limit", set(2, timedRun("base", 0, "m1", "w1")), refused, "took no time"},
		"a limit not listed":        {"median-limit", set(0, timeLimits(`"other"`)), refused, "does not name"},
		"a listed limit not held":   {"median-limit", set(0, timeLimits(`"suite","tier"`)), unchecked, "a needed item is missing"},
		"a limit with no run":       {"median-limit", drop(2, 8), unchecked, "a needed item is missing"},
		"no limit listed":           {"median-limit", func([]string) []string { return []string{timeLimits("")} }, unchecked, "names no limit"},
		"a test with no class":      {"test-size", set(1, sizedTest("a", "none", 0, 0, 0)), finding, "no size class"},
		"a small test on the net":   {"test-size", set(1, sizedTest("a", "small", 1, 0, 0)), finding, "the network"},
		"a small test on the disk":  {"test-size", set(1, sizedTest("a", "small", 0, 1, 0)), finding, "the disk"},
		"a small test on the clock": {"test-size", set(1, sizedTest("a", "small", 0, 0, 1)), finding, "the clock"},
		"a blind tracer":            {"test-size", set(3, sizePlant(1, 0, 1)), unchecked, "cannot see"},
		"no plant":                  {"test-size", drop(3, 4), unchecked, "a needed item is missing"},
		"a test not written":        {"test-size", drop(2, 3), unchecked, "a needed item is missing"},
		"more tests than counted":   {"test-size", add(sizedTest("c", "large", 0, 0, 0)), refused, "more tests are written"},
		"no test counted":           {"test-size", func([]string) []string { return []string{sizedTests(0), sizePlant(1, 1, 1)} }, refused, "names no test"},
	} {
		all := goodMeasured()
		j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
		j.good = c.with(j.good)
		v := judge(t, j, "test", "pass", j.good)
		if v.Answer != c.answer || c.why != "" && !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
}
