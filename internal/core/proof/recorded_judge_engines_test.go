package proof_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func portEngines(engines string) string { return `{"item":"port-engines","engines":[` + engines + `]}` }

func engineRun(engine string, version int, knownBad bool, tests, failed int) string {
	return fmt.Sprintf(`{"item":"engine-run","engine":%q,"version":%d,"floor":2,"known_bad":%t,"tests":%d,"failed":%d}`,
		engine, version, knownBad, tests, failed)
}

func blockedWait(waited int) string {
	return fmt.Sprintf(`{"item":"blocked-wait","waited_ms":%d}`, waited)
}

// goodEngines is one good side of each of the two judges.
func goodEngines() []side {
	return []side{
		{judge: "each-engine", facts: proof.RecordFacts{Floors: map[string]int64{"a": 2, "b": 2}}, good: []string{portEngines(`"a","b"`), engineRun("a", 2, false, 5, 0), engineRun("b", 3, false, 5, 0)}},
		{judge: "migration-timed", good: []string{
			`{"item":"session","lock_timeout":4000,"statement_timeout":60000}`,
			`{"item":"blocked","held":true,"outcome":"lock-timeout"}`,
			`{"item":"retried","outcome":"applied"}`,
			blockedWait(5000),
		}},
	}
}

// TestAJudgeOfAnEngineOrAMigrationIsHeldToEachRow changes a good side of each at one place each.
//
// Risk: a red engine or a late abort reads as a run that shows none.
func TestAJudgeOfAnEngineOrAMigrationIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const finding, unchecked, refused = proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	drop := func(at int) func([]string) []string {
		return func(l []string) []string { return slices.Delete(l, at, at+1) }
	}
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"under floor":  {"each-engine", set(2, engineRun("b", 1, false, 5, 0)), finding, "under the floor"},
		"known bad":    {"each-engine", set(2, engineRun("b", 3, true, 5, 0)), finding, "known-bad"},
		"red suite":    {"each-engine", set(2, engineRun("b", 3, false, 5, 1)), finding, "suite failed"},
		"no test":      {"each-engine", set(2, engineRun("b", 3, false, 0, 0)), refused, "ran no test"},
		"more failed":  {"each-engine", set(2, engineRun("b", 3, false, 1, 2)), refused, "more tests failed"},
		"unnamed":      {"each-engine", set(0, portEngines(`"a"`)), refused, "does not hold"},
		"engine unrun": {"each-engine", drop(2), unchecked, "a needed item is missing"},
		"none named":   {"each-engine", func([]string) []string { return []string{portEngines("")} }, unchecked, "the list is empty"},

		"late abort": {"migration-timed", set(3, blockedWait(5001)), finding, "longer than its lock timeout"},
		"never gave": {"migration-timed", set(1, `{"item":"blocked","held":true,"outcome":"waiting"}`), finding, "did not give up"},
		"no timeout": {"migration-timed", set(0, `{"item":"session","lock_timeout":0,"statement_timeout":1}`), finding, "no lock timeout"},
		"unmeasured": {"migration-timed", set(3, blockedWait(0)), refused, "no wait was measured"},
		"no wait":    {"migration-timed", drop(3), unchecked, "a needed item is missing"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodEngines()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			v := judge(t, j, "test", "pass", c.with(slices.Clone(j.good)))
			if v.Answer != c.answer || !said(v, c.answer, c.why) {
				t.Errorf("%s: got %+v", name, v)
			}
		})
	}
}
