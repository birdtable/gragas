package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func tierLine(chosen, all, ran string) string {
	return fmt.Sprintf(`{"item":"tier-run","tier":"fast","chosen":[%s],"all":[%s],"ran":[%s]}`, chosen, all, ran)
}

func plannerLine(condition string, full bool, why string) string {
	return fmt.Sprintf(`{"item":"planner-case","condition":%q,"full":%t,"why":%q}`, condition, full, why)
}

// runLine is a run of a unit on the tree a held run is made on; more is any key after it.
func runLine(unit, system, more string) string {
	return fmt.Sprintf(`{"item":"run","unit":%q,"tree":%q,"system":%q%s}`, unit, madeOf(), system, more)
}

// skipLine is a skipped unit; why is the whole key with its comma, or empty.
func skipLine(unit, inputs, tree, why string) string {
	return fmt.Sprintf(`{"item":"skip","unit":%q,"inputs":[%s],"tree":%q%s}`, unit, inputs, tree, why)
}

// oracleLine is a judging of a selector; the digests are named by the letter a test's record puts them in for.
func oracleLine(selector, judged string, corpus, misses int) string {
	return fmt.Sprintf(`{"item":"oracle","selector":@%s,"judged":@%s,"corpus":%d,"misses":%d}`, selector, judged, corpus, misses)
}

func releaseRunLine(tag string, full bool) string {
	return fmt.Sprintf(`{"item":"release-run","tag":%q,"full":%t}`, tag, full)
}

// releaseLine is a release of the tree a held run is made on; more is any key after it.
func releaseLine(tag string, full bool, more string) string {
	return fmt.Sprintf(`{"item":"release","tag":%q,"full":%t,"tree":%q%s}`, tag, full, madeOf(), more)
}

// verdictOf is the three keys of an earlier verdict, its tree and whether it ran everything.
func verdictOf(tree string, full bool) string {
	return fmt.Sprintf(`,"plan":@a,"verdict_tree":%q,"verdict_full":%t`, tree, full)
}

// unseenLine and changeLine take each list as the inside of a JSON list.
func unseenLine(unseen, files, changed, ran string) string {
	return fmt.Sprintf(`{"item":"unseen-inputs","unseen":[%s],"files":[%s],"changed":[%s],"ran":[%s]}`, unseen, files, changed, ran)
}

func changeLine(part, changed, chosen, all string) string {
	return fmt.Sprintf(`{"item":"selector-change","part":%q,"changed":[%s],"chosen":[%s],"all":[%s]}`, part, changed, chosen, all)
}

// unitLine, plantedLine and receiptLine name each digest by the letter a test's record puts it in for.
func unitLine(reused bool, unseen int, key, recomputed string) string {
	return aUnit(reused, false, unseen, key, recomputed)
}

// plantedLine is a unit with a change planted where the cache cannot see.
func plantedLine(reused bool, unseen int) string { return aUnit(reused, true, unseen, "b", "c") }

func aUnit(reused, planted bool, unseen int, key, recomputed string) string {
	return fmt.Sprintf(`{"item":"unit","unit":"pkg/a","reused":%t,"planted":%t,"unseen_inputs":%d,"key":@%s,"recomputed":@%s}`,
		reused, planted, unseen, key, recomputed)
}

func receiptLine(reused bool, closure, now, result string) string {
	return fmt.Sprintf(`{"item":"receipt","page":"/a","check":"contrast","closure":@%s,"now":@%s,"reused":%t,"result":%q}`,
		closure, now, reused, result)
}

func sharedLine(pages, chosen string) string {
	return fmt.Sprintf(`{"item":"shared","name":"header","pages":[%s],"chosen":[%s]}`, pages, chosen)
}

func attemptLine(passed, failed, exit int) string {
	return fmt.Sprintf(`{"item":"attempt","passed":%d,"failed":%d,"exit":%d}`, passed, failed, exit)
}

func classedLine(class string) string { return fmt.Sprintf(`{"item":"classed","class":%q}`, class) }

const rerunLine = `{"item":"rerun"}`

// goodSelect is one good side of each judge of how tests are chosen.
func goodSelect() []side {
	planner := side{judge: "planner-cases"}
	for _, condition := range []string{"dirty", "range", "graph", "global", "unplaced"} {
		planner.good = append(planner.good, plannerLine(condition, true, condition))
	}
	return []side{
		{judge: "tier-run", good: []string{tierLine(`"a"`, `"a","b"`, `"a"`), tierLine(`"a"`, `"a","b"`, `"b","a"`)}},
		planner,
		{judge: "run-once", good: []string{
			runLine("pkg/a", "linux", ""), runLine("pkg/b", "linux", ""), runLine("pkg/a", "windows", ""),
			runLine("pkg/a", "linux", `,"admission":true`),
		}},
		{judge: "skips", good: []string{
			skipLine("pkg/a", `"a.go"`, madeOf(), `,"why":"unchanged"`), skipLine("pkg/b", "", madeOf(), `,"why":"tier"`),
		}},
		{judge: "oracle", good: []string{oracleLine("c", "c", 20, 0)}},
		{judge: "release-full", good: []string{
			releaseRunLine("v1", true), releaseRunLine("v2", false), releaseRunLine("v3", false), releaseRunLine("v4", true),
		}},
		{judge: "release-verdict", good: []string{releaseLine("v1", false, verdictOf(madeOf(), true))}},
		{judge: "unseen-inputs", good: []string{unseenLine(`"u1"`, `"u1.go"`, `"b.go"`, `"u1","u2"`)}},
		{judge: "cache-units", good: []string{unitLine(true, 0, "a", "a"), plantedLine(false, 2)}},
		{judge: "page-receipts", good: []string{
			receiptLine(true, "a", "a", "pass"), receiptLine(false, "a", "b", "pass"), sharedLine(`"/a"`, `"/a"`),
		}},
		{judge: "exit-class", good: []string{
			attemptLine(12, 0, 1), classedLine("infrastructure"), rerunLine, attemptLine(11, 1, 1), classedLine("test"), rerunLine,
		}},
		{judge: "selector-change", good: []string{
			changeLine("selector", `"select.sh"`, `"t1","t2"`, `"t2","t1"`), changeLine("map", `"map.json"`, `"t1"`, `"t1"`),
			changeLine("rules", `"rules.json"`, `"t1"`, `"t1"`), changeLine("hooks", `"pre-push"`, `"t1"`, `"t1"`),
		}},
	}
}

func goodSelectOf(t *testing.T, judge string) side {
	t.Helper()
	all := goodSelect()
	at := slices.IndexFunc(all, func(s side) bool { return s.judge == judge })
	if at < 0 {
		t.Fatalf("no good side of %s", judge)
	}
	return all[at]
}

// TestAJudgeOfSelectionIsHeldToEachRow changes a good side at one place each.
//
// Risk: a run that left tests out, ran one twice or says no reason reads as a selection that holds.
func TestAJudgeOfSelectionIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	line := func(at int, with string) func([]string) []string {
		return func(lines []string) []string { lines[at] = with; return lines }
	}
	add := func(with string) func([]string) []string {
		return func(lines []string) []string { return append(lines, with) }
	}
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"nothing to choose from": {"tier-run", line(0, tierLine("", "", "")), refused, "no test to choose from"},
		"chosen from outside":    {"tier-run", line(0, tierLine(`"c"`, `"a","b"`, `"a"`)), refused, "a chosen test is not among all"},
		"ran from outside":       {"tier-run", line(0, tierLine(`"a"`, `"a","b"`, `"c"`)), refused, "a test that ran is not among all"},
		"nothing ran":            {"tier-run", line(0, tierLine(`"a"`, `"a","b"`, "")), unchecked, "no test ran"},
		"nothing chosen or ran":  {"tier-run", line(0, tierLine("", `"a","b"`, "")), unchecked, "no test ran"},
		"ran something else":     {"tier-run", line(0, tierLine(`"a"`, `"a","b","c"`, `"b"`)), finding, "neither what was chosen"},
		"ran more than chosen":   {"tier-run", line(0, tierLine(`"a"`, `"a","b","c"`, `"a","b"`)), finding, "neither what was chosen"},

		"not in full":           {"planner-cases", line(0, plannerLine("dirty", false, "dirty")), finding, "not everything ran"},
		"no reason given":       {"planner-cases", line(1, plannerLine("range", true, "")), finding, "it does not say why"},
		"a condition not there": {"planner-cases", func(l []string) []string { return l[1:] }, unchecked, "condition dirty"},
		"a bad case among four": {"planner-cases", func(l []string) []string { l[1] = plannerLine("range", false, "x"); return l[1:] }, finding, "not everything ran"},
		"a second bad case":     {"planner-cases", add(plannerLine("dirty", false, "dirty")), finding, "not everything ran"},
		"twice":                 {"run-once", add(runLine("pkg/b", "linux", "")), finding, "ran twice"},
		"twice, admission no":   {"run-once", add(runLine("pkg/b", "linux", `,"admission":false`)), finding, "ran twice"},
		"again for admission":   {"run-once", add(runLine("pkg/b", "linux", `,"admission":true`)), fine, ""},
		"only admission runs": {"run-once", func([]string) []string {
			return []string{runLine("pkg/a", "linux", `,"admission":true`)}
		}, unchecked, "for admission"},
		"a run of no tree":       {"run-once", add(`{"item":"run","unit":"pkg/c","tree":"","system":"linux"}`), refused, "names no tree"},
		"skipped of no tree":     {"skips", line(0, skipLine("pkg/a", `"a.go"`, "", `,"why":"unchanged"`)), refused, "names no tree"},
		"an empty reason":        {"skips", line(0, skipLine("pkg/a", `"a.go"`, madeOf(), `,"why":""`)), finding, "no reason"},
		"no reason":              {"skips", line(0, skipLine("pkg/a", `"a.go"`, madeOf(), "")), finding, "no reason"},
		"unchanged, no compared": {"skips", line(0, skipLine("pkg/a", "", madeOf(), `,"why":"unchanged"`)), finding, "no inputs compared"},

		"unseen, did not run":        {"unseen-inputs", line(0, unseenLine(`"u1"`, `"u1.go"`, `"b.go"`, `"u2"`)), finding, "did not run"},
		"nothing unseen":             {"unseen-inputs", line(0, unseenLine("", "", `"b.go"`, `"u2"`)), unchecked, "no unit with an unseen input"},
		"no change elsewhere":        {"unseen-inputs", line(0, unseenLine(`"u1"`, `"u1.go"`, `"u1.go"`, `"u1"`)), refused, "a file of an unseen unit changed"},
		"no file of the unit":        {"unseen-inputs", line(0, unseenLine(`"u1"`, "", `"b.go"`, `"u1"`)), refused, "names no file"},
		"unseen, nothing changed":    {"unseen-inputs", line(0, unseenLine(`"u1"`, `"u1.go"`, "", `"u1"`)), refused, "nothing changed"},
		"changed, nothing to choose": {"selector-change", line(0, changeLine("selector", `"a"`, "", "")), refused, "no test to choose from"},
		"nothing changed":            {"selector-change", line(0, changeLine("selector", "", `"t1"`, `"t1"`)), refused, "nothing changed"},
		"a test from outside":        {"selector-change", line(0, changeLine("selector", `"a"`, `"t1","t9"`, `"t1"`)), refused, "not among all"},
		"not everything chosen":      {"selector-change", line(3, changeLine("hooks", `"a"`, `"t1"`, `"t1","t2"`)), finding, "did not choose everything"},
		"a part not changed":         {"selector-change", func(l []string) []string { return l[1:] }, unchecked, "part selector"},
		"reused, unseen":             {"cache-units", line(0, unitLine(true, 1, "a", "a")), finding, "does not see"},
		"reused, another key":        {"cache-units", line(0, unitLine(true, 0, "a", "b")), finding, "does not compute again"},
		"nothing reused":             {"cache-units", line(0, unitLine(false, 0, "a", "a")), unchecked, "no unit was reused"},
		"planted and reused":         {"cache-units", line(1, plantedLine(true, 2)), finding, "planted change was reused"},
		"planted, nothing unseen":    {"cache-units", line(1, plantedLine(false, 0)), refused, "no input is unseen"},
		"nothing planted":            {"cache-units", line(1, unitLine(false, 2, "b", "c")), unchecked, "no unit has a planted change"},
		"reused after a move":        {"page-receipts", line(0, receiptLine(true, "a", "b", "pass")), finding, "covers moved"},
		"a failed check":             {"page-receipts", line(1, receiptLine(false, "a", "a", "fail")), finding, "check failed"},
		"a reused failure":           {"page-receipts", line(0, receiptLine(true, "a", "a", "fail")), finding, "check failed"},
		"not every page selected":    {"page-receipts", line(2, sharedLine(`"/a"`, "")), finding, "did not select every page"},
		"a page with no receipt":     {"page-receipts", line(2, sharedLine(`"/a","/b"`, `"/a","/b"`)), finding, "no receipt of a check"},
		"a shared item of no page":   {"page-receipts", line(2, sharedLine("", "")), refused, "names no page"},
		"another class":              {"exit-class", line(1, classedLine("flake")), finding, "not classed infrastructure"},
		"no class, no rerun":         {"exit-class", func(l []string) []string { return l[:1] }, finding, "not classed infrastructure"},
		"classed after the rerun":    {"exit-class", func(l []string) []string { l[1], l[2] = l[2], l[1]; return l }, finding, "run again before"},
		"a second attempt before the class": {"exit-class", func([]string) []string {
			return []string{attemptLine(12, 0, 1), attemptLine(12, 0, 1), classedLine("infrastructure")}
		}, finding, "not classed infrastructure"},
		"classed, no rerun": {"exit-class", func(l []string) []string { return l[:2] }, fine, ""},
		"no test passed":    {"exit-class", func([]string) []string { return []string{attemptLine(0, 0, 1)} }, unchecked, "every test passing"},
		"a test failed":     {"exit-class", func([]string) []string { return []string{attemptLine(12, 1, 1), rerunLine} }, unchecked, "every test passing"},
		"it did not fail":   {"exit-class", func([]string) []string { return []string{attemptLine(12, 0, 0)} }, unchecked, "every test passing"},
		"nothing deleted":   {"oracle", line(0, oracleLine("c", "c", 0, 0)), refused, "nothing was deleted"},
		"another selector":  {"oracle", line(0, oracleLine("c", "d", 20, 0)), finding, "was not judged"},
		"a miss":            {"oracle", line(0, oracleLine("c", "c", 20, 1)), finding, "counted a miss"},
		"three without":     {"release-full", line(3, releaseRunLine("v4", false)), finding, "three releases in a row"},
		"three without, then one": {"release-full", func(l []string) []string {
			return append(l, releaseRunLine("v5", false), releaseRunLine("v6", false), releaseRunLine("v7", false), releaseRunLine("v8", true))
		}, finding, "three releases in a row"},
		"two and none full":    {"release-full", func(l []string) []string { return l[1:3] }, unchecked, "fewer than three"},
		"two, one full":        {"release-full", func(l []string) []string { return l[:2] }, fine, ""},
		"one tag twice":        {"release-full", add(releaseRunLine("v4", true)), refused, "stands twice"},
		"no tag of a run":      {"release-full", line(1, releaseRunLine("", false)), refused, "names no tag"},
		"a full release":       {"release-verdict", line(0, releaseLine("v1", true, "")), fine, ""},
		"no verdict":           {"release-verdict", line(0, releaseLine("v1", false, `,"verdict_full":true`)), finding, "no verdict of the released tree"},
		"of another tree":      {"release-verdict", line(0, releaseLine("v1", false, verdictOf(strings.Repeat("c", 40), true))), finding, "no verdict of the released tree"},
		"a selected verdict":   {"release-verdict", line(0, releaseLine("v1", false, verdictOf(madeOf(), false))), finding, "not of a full run"},
		"which run, not said":  {"release-verdict", line(0, releaseLine("v1", false, fmt.Sprintf(`,"verdict_tree":%q`, madeOf()))), finding, "not of a full run"},
		"no tag":               {"release-verdict", line(0, releaseLine("", true, "")), refused, "names no tag"},
		"a release of no tree": {"release-verdict", line(0, `{"item":"release","tag":"v1","full":true,"tree":""}`), refused, "names no tree"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := goodSelectOf(t, c.judge)
			j.good = c.with(j.good)
			v := judge(t, j, "test", "pass", j.good)
			if c.answer == fine {
				if v.Answer != fine || len(v.Parts) > 0 {
					t.Errorf("got %+v, want nothing found", v)
				}
				return
			}
			if !said(v, c.answer, c.why) {
				t.Errorf("got %+v, want %d: %s", v, c.answer, c.why)
			}
		})
	}
}

// TestAJudgeOfSelectionSaysHowManyItJudged: the count stands beside the answer.
//
// Risk: a record with one item reads as the record of a whole run.
func TestAJudgeOfSelectionSaysHowManyItJudged(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]int64{"run-once": 3, "skips": 2, "page-receipts": 2, "cache-units": 1} {
		j := goodSelectOf(t, name)
		v := judge(t, j, "test", "pass", j.good)
		if len(v.Uncompared) != 1 || v.Uncompared[0].Count != want || v.Uncompared[0].Why != "items judged" {
			t.Errorf("%s: got %+v, want %d items said", name, v.Uncompared, want)
		}
	}
}

// TestAnItemOfAnotherTreeRefusesTheRun holds a run, a skip or a release to the tree of run.json.
//
// Risk: what was run, skipped or released on another tree counts for this one.
func TestAnItemOfAnotherTreeRefusesTheRun(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"run-once", "skips", "release-verdict"} {
		j := goodSelectOf(t, name)
		j.good[0] = strings.Replace(j.good[0], madeOf(), strings.Repeat("c", 40), 1)
		run, ask := heldRun(t, j)
		if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordRefused, "names another tree") {
			t.Errorf("%s: got %+v, want it refused", name, v)
		}
		// An example's release holds its verdict to the tree it names, so only the other two read the same there.
		if name == "release-verdict" {
			continue
		}
		ask.Example, ask.Tree, run.Run.Tree = true, "", ""
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
			t.Errorf("%s of an example: got %+v", name, v)
		}
	}
}

// TestAWordOfSelectionThatIsNotOfTheFormIsRefused reads an item with a word outside its closed list.
//
// Risk: a tier, a condition or a reason nobody defined passes for one of the form's.
func TestAWordOfSelectionThatIsNotOfTheFormIsRefused(t *testing.T) {
	t.Parallel()
	for _, item := range []string{
		`{"item":"tier-run","tier":"nightly","chosen":[],"all":["a"],"ran":["a"]}`,
		plannerLine("weather", true, "x"),
		skipLine("pkg/a", "", madeOf(), `,"why":"flaky"`),
		runLine("pkg/a", "Linux", ""),
		runLine("pkg/a", "", ""),
	} {
		text := recordText(side{good: []string{item}})
		if _, err := proof.ReadRecord("acme", []byte(text)); err == nil || !strings.Contains(err.Error(), "not one of") {
			t.Errorf("%s: got %v, want it refused", item, err)
		}
	}
}
