package proof

import (
	"slices"
	"strconv"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
)

// The judges of a fake of a store, of a quarantined test and of a budget of time.

const (
	fakeListItem    = "fake-list"
	fakeSeededItem  = "fake-seeded"
	fakeUnseeded    = "fake-unseeded"
	fakeCaseItem    = "fake-case"
	quarantineFile  = "quarantine-file"
	quarantineSaid  = "quarantine-report"
	budgetFile      = "budget-file"
	budgetRunItem   = "budget-run"
	budgetPlantItem = "budget-plant"
	treeTimeItem    = "tree-time"
)

// risingTrees is how many trees in a row, each slower than the one before it, are a time that rises.
const risingTrees = 3

// committedKeys is what a run says of a committed file whose bytes it also wrote as an output.
func committedKeys() map[string]recordKey {
	return map[string]recordKey{"path": textKey(), "digest": digestKey(), "output": textKey()}
}

func ownItems() []itemRow {
	result := func() recordKey { return wordKey("pass", "fail", "none") }
	return []itemRow{
		{fakeListItem, true, "", "test", map[string]recordKey{"fakes": setKey()}},
		{fakeSeededItem, true, "fake", "test", map[string]recordKey{"fake": textKey(), "want": digestKey(), "served": digestKey()}},
		{fakeUnseeded, true, "fake", "test", map[string]recordKey{"fake": textKey(), "threw": flagKey()}},
		{fakeCaseItem, true, "fake case", "test", map[string]recordKey{
			"fake": textKey(), "case": textKey(), "failure": flagKey(), "on_fake": result(), "on_adapter": result(),
		}},
		{quarantineFile, true, "", "test", committedKeys()},
		{quarantineSaid, true, "", "test", map[string]recordKey{
			"today": dateKey(), "count": wholeKey(), "oldest_days": wholeKey(), "printed": textKey(),
		}},
		{budgetFile, true, "", "test", committedKeys()},
		{budgetRunItem, true, "budget", "test", map[string]recordKey{
			"budget": textKey(), "took_ms": wholeKey(), "result": wordKey("pass", "fail"), "flagged": flagKey(),
		}},
		{budgetPlantItem, true, "kind", "test", map[string]recordKey{
			"kind": wordKey("over", "rising"), "result": wordKey("pass", "fail"), "flagged": flagKey(),
		}},
		{treeTimeItem, true, "budget tree", "test", map[string]recordKey{
			"budget": textKey(), "tree": textKey(), "took_ms": wholeKey(),
		}},
	}
}

func ownJudges() []RecordedJudge {
	return []RecordedJudge{
		{"fake-strict", []string{fakeListItem, fakeSeededItem, fakeUnseeded, fakeCaseItem}, judgeFakeStrict},
		{"flake-quarantined", []string{"test-outcome", quarantineFile, quarantineSaid}, judgeFlakeQuarantined},
		{"budget-held", []string{budgetFile, budgetRunItem, budgetPlantItem, treeTimeItem}, judgeBudgetHeld},
	}
}

// committed is the bytes of the file an item names, where the run wrote them as an output and they are the committed
// file's own.
func (b *bench) committed(it RecordItem) ([]byte, bool) {
	before := len(b.verdict.Parts)
	b.cited(it)
	if len(b.verdict.Parts) > before {
		return nil, false
	}
	content, ok := b.record.outputs[it.Values.Text("output")]
	if !ok {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "an output of the command was not read", Item: it.Name, Line: it.Line})
		return nil, false
	}
	same := digest.Prefixed(content) == it.Values.Text("digest")
	b.ran(same, it, nil, "the output is not the committed file")
	return content, same
}

// judgeFakeStrict: each listed fake serves the row it was seeded with and throws on a call it was not seeded for, and
// one suite of cases passes on it and on the real adapter, the failure the fake injects among them.
func judgeFakeStrict(b *bench) {
	list, listed := b.one(fakeListItem)
	if !listed {
		return
	}
	fakes := list.Values.List("fakes")
	if len(fakes) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list is empty", Item: list.Name, Line: list.Line})
		return
	}
	for _, it := range b.record.Items {
		if it.Name == fakeSeededItem || it.Name == fakeUnseeded || it.Name == fakeCaseItem {
			fake := it.Values.Text("fake")
			b.ran(slices.Contains(fakes, fake), it, labelled("fake", fake), "a fake the list does not name")
		}
	}
	seeded, unseeded, cases := b.each(fakeSeededItem), b.each(fakeUnseeded), b.each(fakeCaseItem)
	for _, fake := range fakes {
		judgeOneFake(b, fake, seeded, unseeded, cases)
	}
	b.judged(seeded)
}

// judgeOneFake holds one listed fake to its seeded rows, to its throw and to the cases of the contract.
func judgeOneFake(b *bench, fake string, seeded, unseeded, cases []RecordItem) {
	labels := labelled("fake", fake)
	of := func(name string, items []RecordItem) []RecordItem {
		kept := slices.DeleteFunc(slices.Clone(items), func(it RecordItem) bool { return it.Values.Text("fake") != fake })
		if len(kept) == 0 {
			b.missing(name, labels, "")
		}
		return kept
	}
	for _, it := range of(fakeSeededItem, seeded) {
		b.finds(it.Values.Text("served") != it.Values.Text("want"), it, labels, "a seeded call does not give the seeded rows", 0)
	}
	for _, it := range of(fakeUnseeded, unseeded) {
		b.finds(!yes(it, "threw"), it, labels, "a call nobody seeded does not throw", 0)
	}
	suite := of(fakeCaseItem, cases)
	for _, it := range suite {
		both := []RecordLabel{labels[0], {"case", it.Values.Text("case")}}
		onFake, onAdapter := it.Values.Text("on_fake"), it.Values.Text("on_adapter")
		b.ran(onFake != "none" && onAdapter != "none", it, both, "a case did not run on both the fake and the adapter")
		b.finds(onFake == "fail" || onAdapter == "fail", it, both, "a case of the contract fails", 0)
	}
	if len(suite) > 0 && !slices.ContainsFunc(suite, func(it RecordItem) bool { return yes(it, "failure") }) {
		b.finds(true, suite[0], labels, "no case pins the failure the fake injects", 0)
	}
}

// listedRows is the rows of the list key of a committed JSON file, or false where the file holds no such list of
// objects.
func listedRows(content []byte, key string) ([]canon.Object, bool) {
	v, err := canon.Decode(content)
	whole, object := v.(canon.Object)
	list, listed := whole[key].(canon.Array)
	if err != nil || !object || !listed {
		return nil, false
	}
	rows := make([]canon.Object, 0, len(list))
	for _, v := range list {
		row, ok := v.(canon.Object)
		if !ok {
			return nil, false
		}
		rows = append(rows, row)
	}
	return rows, true
}

func rowText(row canon.Object, key string) string {
	if s, ok := row[key].(canon.String); ok {
		return string(s)
	}
	return ""
}

// judgeFlakeQuarantined: each test that failed on a tree it later passed stands in the committed quarantine list, and
// the run prints how many are there and how old the oldest is.
func judgeFlakeQuarantined(b *bench) {
	outcomes := b.all("test-outcome")
	file, filed := b.one(quarantineFile)
	report, reported := b.one(quarantineSaid)
	if len(outcomes) == 0 || !filed || !reported {
		return
	}
	content, ok := b.committed(file)
	if !ok {
		return
	}
	rows, ok := listedRows(content, "quarantine")
	if !ok {
		b.ran(false, file, nil, "the file holds no list quarantine")
		return
	}
	today, dated := dayOf(report, "today")
	listed := map[string]bool{}
	var oldest int64
	for _, row := range rows {
		test := rowText(row, "test")
		since, err := time.Parse(time.DateOnly, rowText(row, "since"))
		if test == "" || err != nil || !dated || daysFrom(since, today) < 0 {
			b.ran(false, file, labelled("test", test), "a row with no test, or no day it was quarantined on or before today")
			return
		}
		listed[test] = true
		oldest = max(oldest, daysFrom(since, today))
	}
	said := map[string]bool{}
	for i, is := range flaky(outcomes) {
		test := outcomes[i].Values.Text("test")
		if is && !said[test] {
			said[test] = true
			b.finds(!listed[test], outcomes[i], labelled("test", test), "a flaky test is not quarantined", 0)
		}
	}
	count, age := whole(report, "count"), whole(report, "oldest_days")
	b.finds(count != int64(len(rows)), report, nil, "the report's count is not the number of quarantined tests", count)
	b.finds(age != oldest, report, nil, "the report's oldest age is not the oldest of the list", age)
	printed := b.record.outputs[report.Values.Text("printed")]
	for _, n := range []int64{count, age} {
		b.finds(!says(string(printed), strconv.FormatInt(n, 10)), report, nil, "the printed report leaves out a number it must give", n)
	}
	b.judged(outcomes)
}

// judgeBudgetHeld: a run over its written ceiling, and a time that rises tree after tree, fail or are flagged. A
// planted case of each shows that the run can do either.
func judgeBudgetHeld(b *bench) {
	file, filed := b.one(budgetFile)
	runs := b.all(budgetRunItem)
	times := b.all(treeTimeItem)
	judgeBudgetPlants(b)
	if !filed || len(runs) == 0 {
		return
	}
	content, ok := b.committed(file)
	if !ok {
		return
	}
	rows, ok := listedRows(content, "budgets")
	if !ok || len(rows) == 0 {
		b.ran(false, file, nil, "the file holds no list budgets")
		return
	}
	ran := map[string]RecordItem{}
	for _, it := range runs {
		ran[it.Values.Text("budget")] = it
	}
	written := judgeCeilings(b, rows, ran)
	for _, it := range runs {
		budget := it.Values.Text("budget")
		b.ran(written[budget], it, labelled("budget", budget), "the committed file does not name the budget")
	}
	judgeRisingTimes(b, times, ran)
	b.judged(runs)
}

func judgeBudgetPlants(b *bench) {
	plants := b.each(budgetPlantItem)
	for _, kind := range []string{"over", "rising"} {
		at := slices.IndexFunc(plants, func(it RecordItem) bool { return it.Values.Text("kind") == kind })
		if at < 0 {
			b.missing(budgetPlantItem, labelled("kind", kind), "")
			continue
		}
		b.finds(silent(plants[at]), plants[at], labelled("kind", kind), "the planted case is neither failed nor flagged", 0)
	}
}

// judgeCeilings holds the run of each committed row to its limit, and is the budgets the rows name.
func judgeCeilings(b *bench, rows []canon.Object, ran map[string]RecordItem) map[string]bool {
	written := map[string]bool{}
	for _, row := range rows {
		id := rowText(row, "id")
		written[id] = true
		labels := labelled("budget", id)
		it, did := ran[id]
		if !did {
			b.missing(budgetRunItem, labels, "")
			continue
		}
		per := map[string]float64{"seconds": 1000, "ms": 1}[rowText(row, "unit")]
		var limit float64
		switch n := row["limit"].(type) {
		case canon.Int:
			limit = float64(n) * per
		case canon.Float:
			limit = float64(n) * per
		}
		if limit <= 0 {
			b.say(RecordPart{Answer: RecordNotChecked, Why: "its row holds no limit in seconds or ms", Item: it.Name, Line: it.Line, Labels: labels})
			continue
		}
		took := whole(it, "took_ms")
		b.ran(took > 0, it, labels, "a run that took no time")
		b.finds(float64(took) > limit && silent(it), it, labels, "a run over its ceiling is neither failed nor flagged", took)
	}
	return written
}

// judgeRisingTimes holds the last trees of each budget that ran to not rise unsaid.
func judgeRisingTimes(b *bench, times []RecordItem, ran map[string]RecordItem) {
	history := map[string][]int64{}
	for _, it := range times {
		budget := it.Values.Text("budget")
		_, did := ran[budget]
		b.ran(did, it, labelled("budget", budget), "a time of a budget that did not run")
		b.ran(whole(it, "took_ms") > 0, it, labelled("budget", budget), "a time of nothing")
		history[budget] = append(history[budget], whole(it, "took_ms"))
	}
	for _, budget := range canon.SortedKeys(ran) {
		last, it := history[budget], ran[budget]
		labels := labelled("budget", budget)
		if len(last) < risingTrees {
			b.say(RecordPart{Answer: RecordNotChecked, Why: "too few trees to tell a rising time", Item: it.Name, Line: it.Line, Labels: labels})
			continue
		}
		b.finds(rising(last[len(last)-risingTrees:]) && silent(it), it, labels, "a rising time is neither failed nor flagged", 0)
	}
}

// rising is each time above the one before it.
func rising(times []int64) bool {
	for i := 1; i < len(times); i++ {
		if times[i] <= times[i-1] {
			return false
		}
	}
	return true
}

// silent is a run that passed and raised nothing.
func silent(it RecordItem) bool { return it.Values.Text("result") == "pass" && !yes(it, "flagged") }
