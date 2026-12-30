package proof_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

const (
	quarantineList = `{"quarantine":[{"test":"a","since":"2026-12-01"}]}`
	budgetList     = `{"budgets":[{"id":"unit","unit":"seconds","limit":18}]}`
	quarantineAt   = "tests/quarantine.json"
	budgetsAt      = "gate/budgets.json"
)

func committedItem(item, path, content, output string) string {
	return fmt.Sprintf(`{"item":%q,"path":%q,"digest":%q,"output":%q}`, item, path, digest.Prefixed([]byte(content)), output)
}

func committedSide(judge, path, content, output string, more map[string]string) side {
	written := map[string]string{output: content}
	maps.Copy(written, more)
	return side{
		judge: judge, written: written,
		facts: proof.RecordFacts{Files: []proof.RecordedFile{{Path: path, Digest: digest.Prefixed([]byte(content))}}},
	}
}

func fakeList(fakes string) string { return `{"item":"fake-list","fakes":[` + fakes + `]}` }

func fakeSeeded(fake, served string) string {
	return fmt.Sprintf(`{"item":"fake-seeded","fake":%q,"want":@1,"served":%s}`, fake, served)
}

func fakeUnseeded(fake string, threw bool) string {
	return fmt.Sprintf(`{"item":"fake-unseeded","fake":%q,"threw":%t}`, fake, threw)
}

func fakeCase(name string, failure bool, onFake, onAdapter string) string {
	return fmt.Sprintf(`{"item":"fake-case","fake":"a","case":%q,"failure":%t,"on_fake":%q,"on_adapter":%q}`,
		name, failure, onFake, onAdapter)
}

func goodFake() []string {
	return []string{fakeList(`"a"`), fakeSeeded("a", "@1"), fakeUnseeded("a", true), fakeCase("full", true, "pass", "pass")}
}

func quarantineReport(count, age int) string {
	return fmt.Sprintf(`{"item":"quarantine-report","today":"2026-12-30","count":%d,"oldest_days":%d,"printed":"out.txt"}`, count, age)
}

func goodQuarantine(content, printed string) (side, []string) {
	s := committedSide("flake-quarantined", quarantineAt, content, "list.json", map[string]string{"out.txt": printed})
	return s, []string{
		testOutcome("a", "t", "fail", 1), testOutcome("a", "t", "pass", 1),
		committedItem("quarantine-file", quarantineAt, content, "list.json"), quarantineReport(1, 29),
	}
}

func budgetRun(budget string, took int, result string, flagged bool) string {
	return fmt.Sprintf(`{"item":"budget-run","budget":%q,"took_ms":%d,"result":%q,"flagged":%t}`, budget, took, result, flagged)
}

func budgetPlant(kind, result string, flagged bool) string {
	return fmt.Sprintf(`{"item":"budget-plant","kind":%q,"result":%q,"flagged":%t}`, kind, result, flagged)
}

func treeTimes(took ...int) []string {
	var out []string
	for i, ms := range took {
		out = append(out, fmt.Sprintf(`{"item":"tree-time","budget":"unit","tree":"t%d","took_ms":%d}`, i, ms))
	}
	return out
}

func goodBudget(content string, run string, times ...int) (side, []string) {
	s := committedSide("budget-held", budgetsAt, content, "budgets.json", nil)
	return s, append([]string{
		committedItem("budget-file", budgetsAt, content, "budgets.json"), run,
		budgetPlant("over", "fail", false), budgetPlant("rising", "pass", true),
	}, treeTimes(times...)...)
}

func goodOwn() []side {
	quarantine, quarantined := goodQuarantine(quarantineList, "1 quarantined, the oldest 29 days")
	quarantine.good = quarantined
	budget, held := goodBudget(budgetList, budgetRun("unit", 18000, "pass", false), 9, 11, 10)
	budget.good = held
	return []side{{judge: "fake-strict", good: goodFake()}, quarantine, budget}
}

type ownCase struct {
	name   string
	side   side
	items  []string
	answer proof.RecordAnswer
	why    string
}

func judgeOwn(t *testing.T, cases []ownCase) {
	t.Helper()
	for _, c := range cases {
		if v := judge(t, c.side, "test", "pass", c.items); !said(v, c.answer, c.why) {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
}

// TestAFakeThatIsNotStrict holds each fake to its seeded rows, to a throw and to the adapter's cases.
//
// Risk: a fake that answers any call, or that no case holds to the real adapter, passes.
func TestAFakeThatIsNotStrict(t *testing.T) {
	t.Parallel()
	const finding, unchecked, refused = proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	fake := side{judge: "fake-strict"}
	with := func(at int, line string) []string {
		out := goodFake()
		out[at] = line
		return out
	}
	judgeOwn(t, []ownCase{
		{"no fake listed", fake, []string{fakeList("")}, unchecked, "the list is empty"},
		{"a fake the list leaves out", fake, append(goodFake(), fakeSeeded("b", "@1")), refused, "a fake the list does not name"},
		{"a listed fake with no run", fake, with(0, fakeList(`"a","b"`)), unchecked, "a needed item is missing"},
		{"other rows", fake, with(1, fakeSeeded("a", "@2")), finding, "does not give the seeded rows"},
		{"no throw", fake, with(2, fakeUnseeded("a", false)), finding, "does not throw"},
		{"fails on the adapter", fake, with(3, fakeCase("full", true, "pass", "fail")), finding, "a case of the contract fails"},
		{"fails on the fake", fake, with(3, fakeCase("full", true, "fail", "pass")), finding, "a case of the contract fails"},
		{"not run on the adapter", fake, with(3, fakeCase("full", true, "pass", "none")), refused, "did not run on both"},
		{"no case of the failure", fake, with(3, fakeCase("rows", false, "pass", "pass")), finding, "no case pins the failure"},
	})
}

// TestAFlakyTestThatIsNotQuarantined holds the committed list and the printed report to the outcomes.
//
// Risk: a flaky test stays outside the list, or the list grows old with nobody told.
func TestAFlakyTestThatIsNotQuarantined(t *testing.T) {
	t.Parallel()
	const finding, refused = proof.RecordFinding, proof.RecordRefused
	const printed = "1 quarantined, the oldest 29 days"
	one := func(name, content, out string, change func([]string) []string, answer proof.RecordAnswer, why string) ownCase {
		s, items := goodQuarantine(content, out)
		if change != nil {
			items = change(items)
		}
		return ownCase{name, s, items, answer, why}
	}
	report := func(count, age int) func([]string) []string {
		return func(l []string) []string { l[3] = quarantineReport(count, age); return l }
	}
	other := `{"quarantine":[{"test":"b","since":"2026-12-01"}]}`
	stale, staleItems := goodQuarantine(quarantineList, printed)
	stale.facts.Files[0].Digest = digestOf("1")
	changed, changedItems := goodQuarantine(quarantineList, printed)
	changed.written["list.json"] = other
	judgeOwn(t, []ownCase{
		one("not listed", other, printed, nil, finding, "a flaky test is not quarantined"),
		one("an empty list", `{"quarantine":[]}`, printed, nil, finding, "a flaky test is not quarantined"),
		one("no list", `{}`, printed, nil, refused, "no list quarantine"),
		one("no day", `{"quarantine":[{"test":"a"}]}`, printed, nil, refused, "no day it was quarantined"),
		one("a day to come", `{"quarantine":[{"test":"a","since":"2027-01-01"}]}`, printed, nil, refused, "no day it was quarantined"),
		one("another count", quarantineList, printed, report(2, 29), finding, "count is not the number"),
		one("another age", quarantineList, printed, report(1, 3), finding, "oldest age is not"),
		one("the age not printed", quarantineList, "1 quarantined", nil, finding, "leaves out a number"),
		{"another file at head", stale, staleItems, refused, "the digest is not the file's"},
		{"another output than the file", changed, changedItems, refused, "the output is not the committed file"},
	})
}

// TestABudgetThatDoesNotHold holds a run to its ceiling and to the trees before it.
//
// Risk: a run over its ceiling, or slower tree after tree, stays green and quiet.
func TestABudgetThatDoesNotHold(t *testing.T) {
	t.Parallel()
	const finding, unchecked, refused = proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	one := func(name, content, run string, change func([]string) []string, times []int, answer proof.RecordAnswer, why string) ownCase {
		s, items := goodBudget(content, run, times...)
		if change != nil {
			items = change(items)
		}
		return ownCase{name, s, items, answer, why}
	}
	flat := []int{9, 11, 10}
	fine := budgetRun("unit", 100, "pass", false)
	plant := func(at int, line string) func([]string) []string {
		return func(l []string) []string { l[at] = line; return l }
	}
	two := `{"budgets":[{"id":"unit","unit":"seconds","limit":18},{"id":"land","unit":"seconds","limit":60}]}`
	judgeOwn(t, []ownCase{
		one("over", budgetList, budgetRun("unit", 18001, "pass", false), nil, flat, finding, "over its ceiling"),
		one("rising", budgetList, fine, nil, []int{20, 9, 10, 11}, finding, "a rising time"),
		one("two trees", budgetList, fine, nil, []int{9, 10}, unchecked, "too few trees"),
		one("no time", budgetList, budgetRun("unit", 0, "pass", false), nil, flat, refused, "took no time"),
		one("a tree of no time", budgetList, fine, nil, []int{9, 0, 10}, refused, "a time of nothing"),
		one("a silent planted run", budgetList, fine, plant(2, budgetPlant("over", "pass", false)), flat, finding, "the planted case"),
		one("no planted rise", budgetList, fine, func(l []string) []string {
			return slices.Delete(l, 3, 4)
		}, flat, unchecked, "a needed item is missing"),
		one("a budget with no run", two, fine, nil, flat, unchecked, "a needed item is missing"),
		one("a run of no budget", budgetList, fine, func(l []string) []string {
			return append(l, budgetRun("other", 1, "pass", false))
		}, flat, refused, "does not name the budget"),
		one("a time of no run", budgetList, fine, func(l []string) []string {
			return append(l, `{"item":"tree-time","budget":"other","tree":"t","took_ms":1}`)
		}, flat, refused, "did not run"),
		one("no limit", `{"budgets":[{"id":"unit","unit":"bytes","limit":18}]}`, fine, nil, flat, unchecked, "no limit in seconds or ms"),
		one("no budgets", `{}`, fine, nil, flat, refused, "no list budgets"),
	})
	for name, c := range map[string]struct {
		run   string
		times []int
	}{
		"over its ceiling and flagged": {budgetRun("unit", 18001, "pass", true), flat},
		"rising and flagged":           {budgetRun("unit", 100, "pass", true), []int{9, 10, 11}},
	} {
		s, items := goodBudget(budgetList, c.run, c.times...)
		if v := judge(t, s, "test", "pass", items); v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
			t.Errorf("%s: %+v", name, v)
		}
	}
}
